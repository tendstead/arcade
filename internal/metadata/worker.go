package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"arcade/internal/domain"
)

// Only the queue worker uses the provider cache. Cache keys contain no
// credentials or local identifiers. The initial locale is fixed to English.
func (q *Queue) remember(ctx context.Context, key string, e cacheEntry) error {
	q.cache[key] = e
	if q.db == nil {
		return nil
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx, "INSERT INTO metadata_cache(key,expires,payload) VALUES($1,$2,$3) ON CONFLICT(key) DO UPDATE SET expires=$2,payload=$3", key, e.Until, payload)
	return err
}

type task struct {
	q     *Queue
	ctx   context.Context
	lease *sql.Conn
	r     *record
}

func (t task) allowed() error {
	q := t.q
	q.mu.Lock()
	current := q.jobs[t.r.GameID].Revision
	q.mu.Unlock()
	if current != t.r.Revision {
		return ErrConflict
	}
	st, err := q.catalog.GetSettings(t.ctx)
	if err != nil {
		return err
	}
	if !st.MetadataEnabled || st.MetadataProvider != t.r.Mode {
		return ErrDisabled
	}
	if t.lease != nil {
		return t.lease.PingContext(t.ctx)
	}
	return t.ctx.Err()
}
func (t task) request(provider, op, value string) ([]Candidate, error) {
	q := t.q
	p := q.providers[provider]
	if p == nil {
		return nil, failure{permanent: true}
	}
	key := provider + ":en:" + op + ":" + value
	if op == "search" {
		key = strings.ToLower(key)
	}
	now := time.Now()
	if e, ok := q.cache[key]; ok && now.Before(e.Until) {
		q.hits.Add(1)
		return e.Results, nil
	}
	gateKeyName := "gate:" + provider
	gate := func() error {
		prev := q.cache[gateKeyName]
		if prev.Permanent {
			return failure{permanent: true}
		}
		if delay := time.Until(prev.Until); delay > 0 {
			if prev.Blocked {
				return failure{until: prev.Until}
			}
			select {
			case <-t.ctx.Done():
				return t.ctx.Err()
			case <-time.After(delay):
			}
		}
		if err := t.allowed(); err != nil {
			return err
		}
		t.r.Cached = false
		if err := q.remember(t.ctx, gateKeyName, cacheEntry{Until: time.Now().Add(q.spacing)}); err != nil {
			return err
		}
		q.calls.Add(1)
		q.cache[gateKeyName] = cacheEntry{Until: time.Now().Add(q.spacing)}
		return nil
	}
	ctx := context.WithValue(t.ctx, gateKey{}, gate)
	var results []Candidate
	var err error
	if op == "search" {
		results, err = p.Search(ctx, value)
	} else {
		var detail Candidate
		detail, err = p.Fetch(ctx, value)
		results = []Candidate{detail}
	}
	if err != nil {
		if errors.Is(err, ErrDisabled) || errors.Is(err, ErrConflict) || t.ctx.Err() != nil {
			return nil, err
		}
		var f failure
		errors.As(err, &f)
		if f.permanent {
			// Pause this installation's provider until credentials are repaired
			// and the service restarted. Never serialize secret-bearing errors.
			q.cache[gateKeyName] = cacheEntry{Permanent: true}
			return nil, f
		}
		if !q.cache[gateKeyName].Blocked || time.Now().After(q.cache[gateKeyName].Until) {
			next := time.Now().Add(retryDelay(t.r.Attempts))
			if next.After(f.until) {
				f.until = next
			}
			if err = q.remember(t.ctx, gateKeyName, cacheEntry{Blocked: true, Until: f.until}); err != nil {
				return nil, err
			}
		}
		return nil, f
	}
	for _, c := range results {
		if c.Title == "" || c.ExternalID == "" || c.Source != provider {
			return nil, failure{permanent: true}
		}
	}
	if err = q.remember(t.ctx, key, cacheEntry{Until: time.Now().Add(7 * 24 * time.Hour), Results: results}); err != nil {
		return nil, err
	}
	return results, nil
}
func (t task) search() error {
	r := t.r
	name := r.Mode
	if name == "combined" {
		name = "igdb"
	}
	hits, err := t.request(name, "search", r.Query)
	var bad failure
	if errors.As(err, &bad) && bad.permanent {
		return err
	}
	if r.Mode == "combined" && len(hits) == 0 && !errors.Is(err, ErrConflict) && !errors.Is(err, ErrDisabled) {
		alt, other := t.request("wikidata", "search", r.Query)
		if other != nil {
			return other
		}
		if len(alt) > 0 {
			hits = alt
			err = nil
		}
	}
	if err != nil {
		return err
	}
	r.Candidates = hits
	r.State = "review"
	if len(hits) == 0 {
		r.State = "no_match"
		r.Message = "No match. Try another title."
	}
	return nil
}
func sameTitle(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}
func sameYear(a, b *int) bool { return a != nil && b != nil && *a == *b }

var errIdentity = errors.New("identity uncertain")

func (t task) details(g domain.Game) error {
	r := t.r
	selected := r.Selected
	data, err := t.request(selected.Source, "detail", selected.ExternalID)
	if err != nil {
		return err
	}
	c := data[0]
	if c.ExternalID != selected.ExternalID || !sameTitle(c.Title, selected.Title) || selected.Year != nil && !sameYear(c.Year, selected.Year) || g.Year != nil && c.Year != nil && !sameYear(g.Year, c.Year) {
		return errIdentity
	}
	if r.Mode == "combined" && c.Source == "igdb" && c.Year != nil && !complete(project(g, c)) {
		// Only enrich one unambiguous exact title. Require independent year
		// agreement before combining data. Never match different editions by fuzz.
		hits, err := t.request("wikidata", "search", c.Title)
		if err != nil {
			return err
		}
		var exact []Candidate
		for _, h := range hits {
			if sameTitle(c.Title, h.Title) && (h.Year == nil || sameYear(c.Year, h.Year)) {
				exact = append(exact, h)
			}
		}
		if len(exact) == 1 {
			extra, err := t.request("wikidata", "detail", exact[0].ExternalID)
			if err != nil {
				return err
			}
			other := extra[0]
			if sameTitle(c.Title, other.Title) && sameYear(c.Year, other.Year) && other.ExternalID == exact[0].ExternalID {
				combined := project(project(domain.Game{}, c), other)
				c.Developer, c.Publisher, c.Genre, c.Description = combined.Developer, combined.Publisher, combined.Genre, combined.Description
				r.Message = "IGDB with matching Wikidata details."
			}
		}
	}
	preview := project(g, c)
	if err := domain.ValidateGame(&preview); err != nil {
		return errIdentity
	}
	r.State = "review"
	r.Detail = &c
	r.Preview = &preview
	return nil
}
func (q *Queue) process(ctx context.Context, lease *sql.Conn, r record) error {
	q.mu.Lock()
	if q.jobs[r.GameID].Revision != r.Revision {
		q.mu.Unlock()
		return nil
	}
	r.State = "searching"
	r.RetryAt = nil
	r.Message = ""
	r.Cached = true
	j, err := q.save(ctx, r)
	q.mu.Unlock()
	if err != nil {
		return err
	}
	r.Job = j
	t := task{q, ctx, lease, &r}
	err = t.allowed()
	if err == nil {
		var game domain.GameDetail
		game, err = q.catalog.GetGame(ctx, r.GameID)
		if err == nil {
			if r.Selected == nil {
				err = t.search()
			} else {
				err = t.details(game.Game)
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.jobs[r.GameID].Revision != r.Revision {
		return nil
	}
	if err != nil {
		var f failure
		errors.As(err, &f)
		r.State = "attention"
		r.Cached = false
		switch {
		case errors.Is(err, ErrDisabled):
			r.Message = "Provider settings changed. Start another search when enabled."
		case errors.Is(err, errIdentity):
			r.Message = "The title or release year conflicts. Review the edition before continuing."
		case f.permanent:
			r.Message = "Provider rejected the request. Check configuration and credentials before restarting Arcade."
		case r.Attempts >= 4:
			r.Message = "Retries paused. Check the provider before searching again."
		default:
			next := f.until
			if !next.After(time.Now()) {
				next = time.Now().Add(retryDelay(r.Attempts))
			}
			r.Attempts++
			r.State = "retry"
			r.RetryAt = &next
			r.Message = "Temporarily unavailable. Arcade will retry automatically."
		}
	}
	_, err = q.save(ctx, r)
	return err
}
