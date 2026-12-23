package metadata

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	randv2 "math/rand/v2"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"arcade/internal/domain"
)

type Catalog interface {
	GetGame(context.Context, string) (domain.GameDetail, error)
	GetSettings(context.Context) (domain.Settings, error)
	UpdateGame(context.Context, domain.Game) (domain.Game, error)
}
type Job struct {
	GameID     string       `json:"game_id"`
	Query      string       `json:"query"`
	Revision   string       `json:"revision"`
	State      string       `json:"state"`
	Candidates []Candidate  `json:"candidates,omitempty"`
	Selected   *Candidate   `json:"selected,omitempty"`
	Preview    *domain.Game `json:"preview,omitempty"`
	Message    string       `json:"message,omitempty"`
	RetryAt    *time.Time   `json:"retry_at,omitempty"`
	Cached     bool         `json:"cached,omitempty"`
}
type record struct {
	Job
	Mode     string
	Attempts int
	Detail   *Candidate
	Created  time.Time
}
type cacheEntry struct {
	Results   []Candidate
	Until     time.Time
	Blocked   bool
	Permanent bool
}
type Queue struct {
	calls, hits atomic.Int64
	mu          sync.Mutex
	catalog     Catalog
	db          *sql.DB
	providers   map[string]Provider
	jobs        map[string]record
	cache       map[string]cacheEntry
	wake        chan struct{}
	spacing     time.Duration
}

var ErrConflict = errors.New("metadata job changed")
var ErrDisabled = errors.New("provider disabled")

func NewQueue(c Catalog, providers map[string]Provider) *Queue {
	q := &Queue{catalog: c, providers: providers, jobs: map[string]record{}, cache: map[string]cacheEntry{}, wake: make(chan struct{}, 1), spacing: 2 * time.Second}
	if p, ok := c.(interface{ MetadataDB() *sql.DB }); ok {
		q.db = p.MetadataDB()
	}
	return q
}
func (q *Queue) HasIGDB() bool { return q.providers["igdb"] != nil }

// Arcade runs a single catalog process. Hold an installation-wide lease
// for the worker and check it before every external operation.
func (q *Queue) Start(ctx context.Context) error {
	var lease *sql.Conn
	if q.db != nil {
		conn, err := q.db.Conn(ctx)
		if err != nil {
			return err
		}
		var ok bool
		if err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(705008)").Scan(&ok); err != nil || !ok {
			conn.Close()
			return errors.New("metadata worker unavailable")
		}
		lease = conn
		if err = q.restore(ctx); err != nil {
			release(conn)
			return err
		}
	}
	go func() {
		if lease != nil {
			defer release(lease)
		}
		q.run(ctx, lease)
	}()
	return nil
}
func release(conn *sql.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock(705008)")
	conn.Close()
}
func (q *Queue) restore(ctx context.Context) error {
	rows, err := q.db.QueryContext(ctx, "SELECT payload FROM metadata_jobs")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		var r record
		if err = rows.Scan(&b); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &r); err != nil {
			return err
		}
		if r.State == "searching" {
			r.State = "queued"
		}
		q.jobs[r.GameID] = r
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if _, err = q.db.ExecContext(ctx, "DELETE FROM metadata_cache WHERE expires<=now()"); err != nil {
		return err
	}
	cached, err := q.db.QueryContext(ctx, "SELECT key,payload FROM metadata_cache WHERE expires>now()")
	if err != nil {
		return err
	}
	defer cached.Close()
	for cached.Next() {
		var key string
		var b []byte
		var e cacheEntry
		if err = cached.Scan(&key, &b); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &e); err != nil {
			return err
		}
		q.cache[key] = e
	}
	return cached.Err()
}

// Call under mu. A revision invalidates stale confirmations and in-flight work.
func (q *Queue) save(ctx context.Context, r record) (Job, error) {
	r.Revision = rand.Text()
	if q.db != nil {
		b, err := json.Marshal(r)
		if err != nil {
			return Job{}, err
		}
		if _, err = q.db.ExecContext(ctx, "INSERT INTO metadata_jobs(game_id,payload) VALUES($1,$2) ON CONFLICT(game_id) DO UPDATE SET payload=EXCLUDED.payload", r.GameID, b); err != nil {
			return Job{}, err
		}
	}
	q.jobs[r.GameID] = r
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return r.Job, nil
}
func (q *Queue) Forget(id string) { q.mu.Lock(); defer q.mu.Unlock(); delete(q.jobs, id) }
func (q *Queue) List() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	jobs := []Job{}
	for _, r := range q.jobs {
		if r.State != "ignored" && r.State != "matched" {
			j := r.Job
			j.Candidates = nil
			j.Preview = nil
			jobs = append(jobs, j)
		}
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].Query < jobs[j].Query })
	return jobs
}
func (q *Queue) Status(g domain.Game) Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	r, ok := q.jobs[g.ID]
	if !ok {
		return Job{GameID: g.ID, State: "idle"}
	}
	j := r.Job
	if r.Detail != nil && j.State == "review" {
		p := project(g, *r.Detail)
		j.Preview = &p
	}
	return j
}
func (q *Queue) Lookup(ctx context.Context, g domain.Game, mode, query string) (Job, error) {
	query = strings.Join(strings.Fields(query), " ")
	if query == "" || len(query) > 200 || strings.ContainsAny(query, "/\\\x00") || len(query) > 1 && query[1] == ':' {
		return Job{}, domain.ErrInvalid
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	old := q.jobs[g.ID]
	if old.Mode == mode && strings.EqualFold(old.Query, query) {
		switch old.State {
		case "queued", "searching", "retry", "matched":
			return old.Job, nil
		case "review":
			if old.Selected == nil {
				return old.Job, nil
			}
		case "no_match":
			if time.Since(old.Created) < 7*24*time.Hour {
				return old.Job, nil
			}
		}
	}
	r := record{Job: Job{GameID: g.ID, Query: query, State: "queued"}, Mode: mode, Created: time.Now()}
	if complete(g) && (mode == "wikidata" || g.Rating != nil || g.MetadataCleared&ratingMask != 0) {
		r.State = "matched"
		r.Message = "All supported fields are already filled or protected."
	}
	return q.save(ctx, r)
}
func (q *Queue) Select(ctx context.Context, id, rev string, index int) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r := q.jobs[id]
	if rev == "" || r.Revision != rev || r.State != "review" || index < 0 || index >= len(r.Candidates) {
		return Job{}, ErrConflict
	}
	r.Selected = &r.Candidates[index]
	r.Detail = nil
	r.Preview = nil
	r.State = "queued"
	r.Attempts = 0
	r.Message = ""
	r.Created = time.Now()
	return q.save(ctx, r)
}
func (q *Queue) Ignore(ctx context.Context, id, rev string) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r := q.jobs[id]
	if rev == "" || r.Revision != rev {
		return Job{}, ErrConflict
	}
	r.State = "ignored"
	r.RetryAt = nil
	r.Message = ""
	r.Preview = nil
	r.Detail = nil
	r.Candidates = nil
	r.Selected = nil
	return q.save(ctx, r)
}
func (q *Queue) Apply(ctx context.Context, g domain.Game, rev, mode string) (domain.Game, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r := q.jobs[g.ID]
	if r.Mode != mode || r.Revision != rev || r.State != "review" || r.Detail == nil || g.Year != nil && r.Detail.Year != nil && !sameYear(g.Year, r.Detail.Year) {
		return g, ErrConflict
	}
	updated, err := q.catalog.UpdateGame(ctx, project(g, *r.Detail))
	if err != nil {
		return g, err
	}
	r.State = "matched"
	r.Message = ""
	r.Cached = false
	r.Preview = nil
	r.Detail = nil
	r.Candidates = nil
	_, err = q.save(ctx, r)
	return updated, err
}

func (q *Queue) next(now time.Time) (record, time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	wait := time.Duration(-1)
	var next record
	for _, r := range q.jobs {
		if r.State != "queued" && r.State != "retry" && r.State != "searching" {
			continue
		}
		if r.RetryAt != nil && r.RetryAt.After(now) {
			d := r.RetryAt.Sub(now)
			if wait < 0 || d < wait {
				wait = d
			}
			continue
		}
		if next.GameID == "" || r.Created.Before(next.Created) {
			next = r
		}
	}
	return next, wait
}
func (q *Queue) run(ctx context.Context, lease *sql.Conn) {
	for ctx.Err() == nil {
		r, delay := q.next(time.Now())
		if r.GameID != "" {
			if err := q.process(ctx, lease, r); err != nil && ctx.Err() == nil {
				log.Print("Metadata queue persistence unavailable. Retrying locally.")
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Minute):
				}
			}
			continue
		}
		var timer <-chan time.Time
		if delay >= 0 {
			timer = time.After(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer:
		case <-q.wake:
		}
	}
}
func retryDelay(attempt int) time.Duration {
	base := []time.Duration{15 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour}
	return base[min(attempt, 3)] + randv2.N(base[min(attempt, 3)]/10)
}

// Usage is deliberately process-local and never triggers a provider request.
func (q *Queue) Usage() (int64, int64) { return q.calls.Load(), q.hits.Load() }
