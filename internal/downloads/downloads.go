// Package downloads accounts for HTTP byte ranges separately from bytes written.
// Each request owns a short renewable lease. A lease is never a credential.
package downloads

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"
)

var ErrBusy = errors.New("download slot unavailable")
var ErrChanged = errors.New("file changed since the previous request")

const ttl = 30 * time.Second

type Policy struct {
	Global int            `json:"global_mib"`
	Slots  int            `json:"slots"`
	Limits map[string]int `json:"limits,omitempty"`
}

func (p Policy) Limit(user string) int {
	if n := p.Limits[user]; n > 0 {
		return min(n, p.Global)
	}
	return p.Global
}

type Span struct{ Start, End int64 }
type Item struct {
	ID           string    `json:"id"`
	Game         string    `json:"game_id"`
	Distribution string    `json:"distribution_id"`
	Title        string    `json:"title"`
	Filename     string    `json:"filename"`
	Size         int64     `json:"size"`
	Served       int64     `json:"served"`
	Covered      int64     `json:"covered"`
	State        string    `json:"state"`
	Updated      time.Time `json:"updated_at"`
}
type Record struct {
	CompletedMonth string `json:"completed_month,omitempty"`
	Item
	Ranges                          []Span
	owner, resource, version, lease string
	expires                         time.Time
}

func (r *Record) Add(start, n int64) {
	if n <= 0 {
		return
	}
	r.Served += n
	end := start + n
	i := 0
	for i < len(r.Ranges) && r.Ranges[i].End < start {
		i++
	}
	j := i
	for j < len(r.Ranges) && r.Ranges[j].Start <= end {
		s := r.Ranges[j]
		start = min(start, s.Start)
		end = max(end, s.End)
		r.Covered -= s.End - s.Start
		j++
	}
	r.Ranges = slices.Replace(r.Ranges, i, j, Span{start, end})
	r.Covered += end - start
}

type Manager struct {
	db      *sql.DB
	mu      sync.Mutex
	records map[string]Record
	policy  Policy
	next    time.Time
}

func New(db *sql.DB) *Manager {
	return &Manager{db: db, records: map[string]Record{}, policy: Policy{Global: 50, Slots: 8, Limits: map[string]int{}}}
}
func (m *Manager) Policy(ctx context.Context) (Policy, error) {
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.policy, nil
	}
	var raw []byte
	var p Policy
	if err := m.db.QueryRowContext(ctx, "SELECT config FROM download_policy").Scan(&raw); err != nil {
		return p, err
	}
	err := json.Unmarshal(raw, &p)
	return p, err
}
func (m *Manager) Configure(ctx context.Context, p Policy) error {
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.policy = p
		return nil
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = m.db.ExecContext(ctx, "UPDATE download_policy SET config=$1", raw)
	return err
}
func (m *Manager) History(ctx context.Context, owner string) ([]Item, error) {
	var out []Item
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, r := range m.records {
			if r.owner == owner {
				if r.State == "active" && time.Now().After(r.expires) {
					r.State = "interrupted"
				}
				out = append(out, r.Item)
			}
		}
		slices.SortFunc(out, func(a, b Item) int { return b.Updated.Compare(a.Updated) })
		return out, nil
	}
	rows, err := m.db.QueryContext(ctx, "SELECT payload,coalesce(expires>now(),false) FROM downloads WHERE owner_id=$1 ORDER BY updated_at DESC LIMIT 200", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var active bool
		var it Item
		if err = rows.Scan(&raw, &active); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &it); err != nil {
			return nil, err
		}
		if !active && it.State == "active" {
			it.State = "interrupted"
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

type Transfer struct {
	Record
	manager *Manager
	policy  Policy
	next    time.Time
}

func (m *Manager) Start(ctx context.Context, owner, resource, version string, item Item, partial bool) (*Transfer, error) {
	var prev Record
	var tx *sql.Tx
	var p Policy
	now := time.Now().UTC()
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		p = m.policy
		active := 0
		for _, r := range m.records {
			if r.lease != "" && now.Before(r.expires) {
				active++
				if r.owner == owner {
					return nil, ErrBusy
				}
			}
			if r.owner == owner && r.resource == resource && r.Updated.After(prev.Updated) {
				prev = r
			}
		}
		if active >= p.Slots {
			return nil, ErrBusy
		}
	} else {
		var err error
		tx, err = m.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		// Serialize slot checks across workers, without holding a connection during I/O.
		var raw []byte
		if err = tx.QueryRowContext(ctx, "SELECT config FROM download_policy FOR UPDATE").Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE downloads SET lease=NULL,expires=NULL WHERE expires<=now()"); err != nil {
			return nil, err
		}
		var busy bool
		if err = tx.QueryRowContext(ctx, "SELECT count(*) >= $1 OR count(*) FILTER(WHERE owner_id=$2)>0 FROM downloads WHERE lease IS NOT NULL", p.Slots, owner).Scan(&busy); err != nil {
			return nil, err
		}
		if busy {
			return nil, ErrBusy
		}
		err = tx.QueryRowContext(ctx, "SELECT version,payload FROM downloads WHERE owner_id=$1 AND resource=$2 ORDER BY updated_at DESC LIMIT 1", owner, resource).Scan(&prev.version, &raw)
		if err == nil {
			if err = json.Unmarshal(raw, &prev); err != nil {
				return nil, err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	r := Record{Item: item}
	r.ID = rand.Text()
	if partial && prev.ID != "" {
		if prev.version != version {
			return nil, ErrChanged
		}
		r.ID = prev.ID
		r.CompletedMonth = prev.CompletedMonth
		r.Ranges = slices.Clone(prev.Ranges)
		r.Served = prev.Served
		r.Covered = prev.Covered
	}
	r.owner = owner
	r.resource = resource
	r.version = version
	r.lease = rand.Text()
	r.Updated = now
	r.expires = now.Add(ttl)
	r.State = "active"
	if tx == nil {
		m.records[r.ID] = r
	} else {
		raw, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO downloads(id,owner_id,distribution_id,resource,version,payload,updated_at,lease,expires)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,now()+interval '30 seconds')
 ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,updated_at=excluded.updated_at,lease=excluded.lease,expires=excluded.expires`, r.ID, owner, r.Distribution, resource, version, raw, now, r.lease)
		if err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
	}
	return &Transfer{Record: r, manager: m, policy: p}, nil
}

func duration(n int64, rate int) time.Duration {
	return time.Duration(n * int64(time.Second) / (int64(rate) << 20))
}
func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Reserve a short slice of the aggregate budget. No locks are held while waiting.
func (t *Transfer) Wait(ctx context.Context, n int64) error {
	m := t.manager
	now := time.Now()
	cost := duration(n, t.policy.Global)
	t.next = later(now, t.next).Add(duration(n, t.policy.Limit(t.owner)))
	var due time.Time
	if m.db == nil {
		m.mu.Lock()
		r := m.records[t.ID]
		if r.lease != t.lease || !now.Before(r.expires) {
			m.mu.Unlock()
			return ErrBusy
		}
		m.next = later(m.next, now).Add(cost)
		due = m.next
		m.mu.Unlock()
	} else {
		var micros int64
		err := m.db.QueryRowContext(ctx, `UPDATE download_policy SET next_write=greatest(next_write,clock_timestamp())+$1 * interval '1 microsecond'
 WHERE EXISTS(SELECT FROM downloads WHERE id=$2 AND lease=$3 AND expires>clock_timestamp())
 RETURNING (extract(epoch from next_write-clock_timestamp())*1000000)::bigint`, max(1, cost.Microseconds()), t.ID, t.lease).Scan(&micros)
		if err != nil {
			return err
		}
		due = time.Now().Add(time.Duration(micros) * time.Microsecond)
	}
	timer := time.NewTimer(time.Until(later(t.next, due)))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Save checkpoints progress and renews the lease, or closes it on every exit.
func (t *Transfer) Save(final bool) error {
	m := t.manager
	t.Updated = time.Now().UTC()
	t.expires = t.Updated.Add(ttl)
	if final {
		t.State = "interrupted"
		if t.Covered == t.Size {
			t.State = "completed"
			if t.CompletedMonth == "" {
				t.CompletedMonth = t.Updated.Format("2006-01")
			}
		}
	}
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.records[t.ID].lease != t.lease {
			return ErrBusy
		}
		r := t.Record
		r.Ranges = slices.Clone(t.Ranges)
		if final {
			r.lease = ""
		}
		m.records[t.ID] = r
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := json.Marshal(t.Record)
	if err != nil {
		return err
	}
	res, err := m.db.ExecContext(ctx, `UPDATE downloads SET payload=$1,updated_at=$2,
 lease=CASE WHEN $3 THEN NULL ELSE lease END,expires=CASE WHEN $3 THEN NULL ELSE now()+interval '30 seconds' END
 WHERE id=$4 AND lease=$5`, raw, t.Updated, final, t.ID, t.lease)
	if err != nil {
		return err
	}
	if count, err := res.RowsAffected(); err != nil || count != 1 {
		return ErrBusy
	}
	return nil
}
