package metadata

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"arcade/internal/domain"
	"arcade/internal/store"
)

func setup(t *testing.T, mode string) (*Queue, *store.MemoryStore, domain.Game) {
	t.Helper()
	st := store.NewMemory()
	_, err := st.UpdateSettings(t.Context(), domain.Settings{MetadataEnabled: true, MetadataProvider: mode, PreferredPlatforms: []string{"linux"}})
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateGame(t.Context(), domain.Game{Title: "Sample", Developer: "My studio"})
	if err != nil {
		t.Fatal(err)
	}
	q := NewQueue(st, Providers(true))
	q.spacing = 0
	return q, st, g
}
func advance(t *testing.T, q *Queue) Job {
	t.Helper()
	r, _ := q.next(time.Now())
	if r.GameID == "" {
		t.Fatal("no runnable job")
	}
	if err := q.process(t.Context(), nil, r); err != nil {
		t.Fatal(err)
	}
	return q.jobs[r.GameID].Job
}

func TestWorkflow(t *testing.T) {
	ctx := t.Context()
	q, st, g := setup(t, "combined")
	first, _ := q.Lookup(ctx, g, "combined", g.Title)
	duplicate, _ := q.Lookup(ctx, g, "combined", "  sample ")
	if first.Revision != duplicate.Revision {
		t.Fatal("duplicate queued")
	}
	hits := advance(t, q)
	if len(hits.Candidates) != 5 || len(q.cache) != 2 {
		t.Fatal("search should only touch one provider")
	}
	other, _ := st.CreateGame(ctx, domain.Game{Title: "Other"})
	q.Lookup(ctx, other, "combined", g.Title)
	if !advance(t, q).Cached {
		t.Fatal("equivalent title not cached")
	}
	if _, err := q.Select(ctx, g.ID, hits.Revision, 1); err != nil {
		t.Fatal(err)
	}
	preview := advance(t, q)
	if preview.Preview == nil || preview.Preview.Developer != g.Developer || preview.Preview.Publisher != "Example publisher" || preview.Preview.Genre != "Adventure" {
		t.Fatalf("merge %+v", preview)
	}
	if _, err := q.Apply(ctx, g, hits.Revision, "combined"); !errors.Is(err, ErrConflict) {
		t.Fatal("stale confirmation")
	}
	edited := g
	edited.Developer = ""
	edited.Description = "Mine"
	Protect(g, &edited)
	edited, err := st.UpdateGame(ctx, edited)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := q.Apply(ctx, edited, preview.Revision, "combined")
	if err != nil || saved.Description != "Mine" || saved.Developer != "" || saved.Publisher == "" {
		t.Fatalf("edit lost %v %+v", err, saved)
	}
	if job, _ := q.Lookup(ctx, saved, "combined", g.Title); job.State != "matched" {
		t.Fatal("unnecessary refresh")
	}
	if next, _ := q.next(time.Now().Add(365 * 24 * time.Hour)); next.GameID != "" {
		t.Fatal("scheduled unsolicited refresh")
	}
}

type broken struct {
	Fixture
	err error
}

func (b broken) Search(ctx context.Context, _ string) ([]Candidate, error) {
	if err := beforeCall(ctx); err != nil {
		return nil, err
	}
	return nil, b.err
}
func TestFailurePolicy(t *testing.T) {
	for _, code := range []int{401, 403, 429, 503, 408} {
		q, _, g := setup(t, "wikidata")
		err := httpFailure(&http.Response{StatusCode: code, Header: http.Header{"Retry-After": []string{"7200"}}})
		q.providers["wikidata"] = broken{err: err}
		q.Lookup(t.Context(), g, "wikidata", g.Title)
		j := advance(t, q)
		if code == 401 || code == 403 {
			if j.State != "attention" || j.RetryAt != nil {
				t.Fatal("credentials retried")
			}
		} else if j.State != "retry" || time.Until(*j.RetryAt) < 119*time.Minute {
			t.Fatal("Retry-After ignored")
		}
	}
	q, _, g := setup(t, "wikidata")
	q.providers["wikidata"] = broken{err: context.DeadlineExceeded}
	q.Lookup(t.Context(), g, "wikidata", g.Title)
	for _, delay := range []time.Duration{15 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour} {
		job := advance(t, q)
		if job.State != "retry" || job.RetryAt == nil || time.Until(*job.RetryAt) < delay-time.Second || time.Until(*job.RetryAt) > delay+delay/10 {
			t.Fatal("retry schedule")
		}
		r := q.jobs[g.ID]
		r.RetryAt = nil
		q.jobs[g.ID] = r
		delete(q.cache, "gate:wikidata")
	}
	if advance(t, q).State != "attention" {
		t.Fatal("unbounded retries")
	}
}
func TestNoMatchAndComplete(t *testing.T) {
	q, _, g := setup(t, "wikidata")
	q.Lookup(t.Context(), g, "wikidata", "No match")
	j := advance(t, q)
	if j.State != "no_match" {
		t.Fatal(j.State)
	}
	if again, _ := q.Lookup(t.Context(), g, "wikidata", "no match"); again.Revision != j.Revision {
		t.Fatal("miss not cached")
	}
	year := 1998
	g.Year = &year
	g.Description = "Manual"
	g.Genre = "Action"
	g.Publisher = "Publisher"
	if j, _ := q.Lookup(t.Context(), g, "wikidata", "new"); j.State != "matched" {
		t.Fatal("complete game requested")
	}
}

// Invoked by the Docker browser entry point before the server starts.
func TestPostgresResume(t *testing.T) {
	dsn := os.Getenv("ARCADE_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("disposable PostgreSQL only")
	}
	ctx := t.Context()
	st, err := store.OpenPostgres(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	orig, err := st.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer st.UpdateSettings(ctx, orig)
	settings := orig
	settings.MetadataEnabled = true
	settings.MetadataProvider = "wikidata"
	if _, err = st.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	game, err := st.CreateGame(ctx, domain.Game{Title: "Restart fixture"})
	if err != nil {
		t.Fatal(err)
	}
	defer st.DeleteGame(ctx, game.ID)
	q := NewQueue(st, Providers(true))
	if _, err = q.Lookup(ctx, game, "wikidata", game.Title); err != nil {
		t.Fatal(err)
	}
	resumed := NewQueue(st, Providers(true))
	if err = resumed.restore(ctx); err != nil {
		t.Fatal(err)
	}
	j := advance(t, resumed)
	if j.State != "review" {
		t.Fatal(j.State)
	}
	again := NewQueue(st, Providers(true))
	if err = again.restore(ctx); err != nil {
		t.Fatal(err)
	}
	if len(again.Status(game).Candidates) != 5 || len(again.cache) == 0 {
		t.Fatal("candidate set or cache lost")
	}
}

type ambiguous struct{ Fixture }

func (a ambiguous) Search(ctx context.Context, s string) ([]Candidate, error) {
	hits, err := a.Fixture.Search(ctx, s)
	return append(hits, hits[0]), err
}
func TestAmbiguityAndCancellation(t *testing.T) {
	q, _, g := setup(t, "combined")
	q.providers["wikidata"] = ambiguous{Fixture("wikidata")}
	ctx := t.Context()
	q.Lookup(ctx, g, "combined", g.Title)
	hits := advance(t, q)
	q.Select(ctx, g.ID, hits.Revision, 0)
	preview := advance(t, q)
	if preview.Preview == nil || preview.Preview.Publisher != "" {
		t.Fatal("merged ambiguous fallback")
	}
	edited := g
	year := 1999
	edited.Year = &year
	if _, err := q.Apply(ctx, edited, preview.Revision, "combined"); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted conflicting year")
	}
	next, _ := q.Lookup(ctx, g, "combined", "Another title")
	if _, err := q.Ignore(ctx, g.ID, next.Revision); err != nil {
		t.Fatal(err)
	}
	if r, _ := q.next(time.Now()); r.GameID != "" {
		t.Fatal("ignored job still queued")
	}
}
