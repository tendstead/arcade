package downloads

import (
	"context"
	"time"
)

type Totals struct {
	Game, Month                    string
	Completed, Interrupted, Active int
	Served, Covered                int64
}

// Totals includes all records, independent of the recent history page limit.
// A retry cannot move a completion into a new month.
func (m *Manager) Totals(ctx context.Context, owner string) ([]Totals, error) {
	var out []Totals
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, r := range m.records {
			if owner != "" && r.owner != owner {
				continue
			}
			v := Totals{Game: r.Game, Month: r.CompletedMonth, Served: r.Served, Covered: r.Covered}
			if r.CompletedMonth != "" {
				v.Completed = 1
			}
			if r.State == "active" && r.expires.After(time.Now()) {
				v.Active = 1
			} else if v.Completed == 0 {
				v.Interrupted = 1
			}
			out = append(out, v)
		}
		return out, nil
	}
	rows, err := m.db.QueryContext(ctx, `WITH records AS (
 SELECT payload->>'game_id' AS game,COALESCE(payload->>'completed_month',
 CASE WHEN payload->>'state'='completed' THEN to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM') ELSE '' END) AS month,
 coalesce(expires>now(),false) AS active,(payload->>'served')::bigint AS served,(payload->>'covered')::bigint AS covered
 FROM downloads WHERE $1='' OR owner_id=$1)
 SELECT game,month,count(*) FILTER(WHERE month<>''),count(*) FILTER(WHERE month='' AND NOT active),
 count(*) FILTER(WHERE active),sum(served),sum(covered) FROM records GROUP BY game,month`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Totals
		if err = rows.Scan(&v.Game, &v.Month, &v.Completed, &v.Interrupted, &v.Active, &v.Served, &v.Covered); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
