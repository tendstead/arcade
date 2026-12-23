package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"arcade/internal/domain"
	"arcade/internal/sources"
)

// POST requests hold Server.writes. At most one active walk per source.
type scanSession struct {
	walk         *sources.Walk
	topLevel     bool
	token, owner string
	expires      time.Time
	pending      map[string]time.Time
}

func (s *Server) location(w http.ResponseWriter, r *http.Request) (domain.Source, *sources.Location, bool) {
	src, err := s.Store.GetSource(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return src, nil, false
	}
	if !src.Enabled {
		problem(w, 409, "Source disabled")
		return src, nil, false
	}
	loc, err := s.Sources.Location(r.Context(), src)
	if err != nil {
		problem(w, 502, storageMessage(err))
		return src, nil, false
	}
	return src, loc, true
}

func (s *Server) unavailable(ctx context.Context, id string) error {
	rows, err := s.Store.Inventory(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.SourceID == id && row.Availability != "unavailable" {
			row.Availability = "unavailable"
			if _, err = s.Store.UpdateDistribution(ctx, row.Distribution); err != nil {
				return err
			}
		}
	}
	return nil
}

func observe(d *domain.Distribution, c sources.Candidate, sig string) {
	d.RelPath = c.RelPath
	d.Availability = "available"
	d.SizeBytes, d.PartialBytes = c.SizeBytes, c.PartialBytes
	d.Sample, d.ObservedMtime = sig, c.Mtime
}
func equalSize(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// Only re-sample a catalogued file when its change indicators differ.
// Retain old evidence on unexpected replacement until an admin reviews it.
func (s *Server) reconcile(ctx context.Context, loc *sources.Location, d domain.Distribution, c sources.Candidate) error {
	old := d
	sig := d.Sample
	if (d.Kind == domain.KindDirectory) != c.IsDir {
		d.Availability = "changed"
	} else {
		if !c.IsDir && (d.Availability != "available" || d.ObservedMtime != c.Mtime || !equalSize(d.SizeBytes, c.SizeBytes) || sig == "" && *c.SizeBytes > 0) {
			var err error
			c, sig, err = loc.Inspect(c.RelPath)
			if err != nil {
				return err
			}
		}
		if d.Sample != "" && sig != d.Sample {
			d.Availability = "changed"
		} else {
			observe(&d, c, sig)
		}
	}
	if d.Availability == old.Availability && equalSize(d.SizeBytes, old.SizeBytes) && equalSize(d.PartialBytes, old.PartialBytes) && d.ObservedMtime == old.ObservedMtime && d.Sample == old.Sample {
		return nil
	}
	_, err := s.Store.UpdateDistribution(ctx, d)
	return err
}
func (s *Server) reviewSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cursor   string `json:"cursor"`
		TopLevel bool   `json:"top_level"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sources.OpTimeout)
	defer cancel()
	id := r.PathValue("id")
	if s.reviews == nil {
		s.reviews = make(map[string]*scanSession)
	}
	for k, session := range s.reviews {
		if time.Now().After(session.expires) {
			delete(s.reviews, k)
		}
	}
	session := s.reviews[id]
	if req.Cursor != "" && (session == nil || session.token != req.Cursor || session.owner != user(r).ID || session.topLevel != req.TopLevel) {
		problem(w, 409, "Scan expired. Start a new scan.")
		return
	}
	delete(s.reviews, id)
	src, loc, ok := s.location(w, r.WithContext(ctx))
	if !ok {
		if !req.TopLevel && src.ID != "" {
			_ = s.unavailable(r.Context(), id)
		}
		return
	}
	defer loc.Close()
	rows, err := s.Store.Inventory(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	if req.Cursor == "" {
		session = &scanSession{owner: user(r).ID, topLevel: req.TopLevel}
		if req.TopLevel {
			session.walk = sources.NewTopLevelWalk()
		} else {
			session.walk = sources.NewWalk("")
			session.pending = map[string]time.Time{}
			for _, row := range rows {
				if row.SourceID == id {
					session.pending[row.ID] = row.UpdatedAt
				}
			}
		}
	}
	items, done, err := session.walk.Page(loc, 200)
	if err != nil {
		if !req.TopLevel {
			_ = s.unavailable(r.Context(), id)
		}
		problem(w, 502, storageMessage(err))
		return
	}
	paths := map[string][]domain.Distribution{}
	for _, row := range rows {
		if row.SourceID == id {
			paths[row.RelPath] = append(paths[row.RelPath], row.Distribution)
		}
	}
	for i, c := range items {
		for _, d := range paths[c.RelPath] {
			delete(session.pending, d.ID)
			items[i].AlreadyAssociated = true
			if req.TopLevel {
				continue
			}
			if err = s.reconcile(ctx, loc, d, c); err != nil {
				if errors.Is(err, os.ErrNotExist) || errors.Is(err, sources.ErrChanged) {
					problem(w, 409, "Source changed during scan. Scan again.")
					return
				}
				problem(w, 502, storageMessage(err))
				return
			}
		}
	}
	result := struct {
		Items  []sources.Candidate `json:"items"`
		Cursor string              `json:"cursor,omitempty"`
	}{Items: items}
	if !done {
		session.token = rand.Text()
		session.expires = time.Now().Add(15 * time.Minute)
		s.reviews[id] = session
		result.Cursor = session.token
	} else if !req.TopLevel {
		// Confirm absence directly. A skipped subtree or interrupted scan cannot
		// turn an unavailable source into a list of missing games.
		for _, row := range rows {
			stamp, pending := session.pending[row.ID]
			if !pending || !stamp.Equal(row.UpdatedAt) {
				continue
			}
			state, err := loc.Absence(row.RelPath)
			if err != nil {
				_ = s.unavailable(r.Context(), id)
				problem(w, 502, storageMessage(err))
				return
			}
			if state != row.Availability {
				row.Availability = state
				if _, err := s.Store.UpdateDistribution(ctx, row.Distribution); err != nil {
					writeErr(w, err)
					return
				}
			}
		}
	}
	writeJSON(w, 200, result)
}

func (s *Server) compareSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rel     string    `json:"rel_path"`
		ID      string    `json:"distribution_id"`
		Updated time.Time `json:"updated_at"`
	}
	if !decode(w, r, &req) {
		return
	}
	if domain.ValidateRelPath(req.Rel) != nil {
		writeErr(w, domain.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sources.OpTimeout)
	defer cancel()
	src, loc, ok := s.location(w, r.WithContext(ctx))
	if !ok {
		return
	}
	defer loc.Close()
	c, sig, err := loc.Inspect(req.Rel)
	if err != nil {
		problem(w, 502, storageMessage(err))
		return
	}
	rows, err := s.Store.Inventory(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	matches := []domain.InventoryRow{}
	for _, row := range rows {
		if row.SourceID == src.ID && row.RelPath == req.Rel {
			problem(w, 409, "Location already linked")
			return
		}
		if sig != "" && sig == row.Sample && equalSize(c.SizeBytes, row.SizeBytes) && row.SourceID != "" && row.Kind != domain.KindDirectory {
			matches = append(matches, row)
		}
	}
	if strings.HasSuffix(r.URL.Path, "/compare") {
		if err := s.sourceNames(ctx, matches); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, matches)
		return
	}
	for _, row := range matches {
		if row.ID != req.ID || !row.UpdatedAt.Equal(req.Updated) {
			continue
		}
		previous, err := s.Store.GetSource(ctx, row.SourceID)
		if err != nil || !previous.Enabled {
			problem(w, 409, "Original source is unavailable or disabled")
			return
		}
		d := row.Distribution
		observe(&d, c, sig)
		d.SourceID = src.ID
		updated, err := s.Store.UpdateDistribution(ctx, d)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, updated)
		return
	}
	problem(w, 409, "Match or catalog entry changed. Compare again.")
}

func (s *Server) sourceNames(ctx context.Context, rows []domain.InventoryRow) error {
	list, err := s.Store.ListSources(ctx)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for _, src := range list {
		names[src.ID] = src.Name
	}
	for i := range rows {
		rows[i].SourceName = names[rows[i].SourceID]
	}
	return nil
}
