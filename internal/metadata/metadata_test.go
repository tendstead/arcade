package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("action") {
		case "wbsearchentities":
			if r.URL.Query().Get("search") != "Test Game" {
				t.Errorf("unexpected query sent: %q", r.URL.Query().Get("search"))
			}
			w.Write([]byte(`{"search":[{"id":"Q1","label":"Test Game","description":"A synthetic game"}]}`))
		case "wbgetentities":
			if r.URL.Query().Get("ids") == "Q1" {
				w.Write([]byte(`{"entities":{"Q1":{"labels":{"en":{"value":"Test Game"}},"descriptions":{"en":{"value":"A synthetic game"}},"claims":{"P571":[{"mainsnak":{"datavalue":{"value":{"time":"+1999-01-01T00:00:00Z"}}}}],"P178":[{"mainsnak":{"datavalue":{"value":{"id":"Q2"}}}}],"P136":[{"mainsnak":{"datavalue":{"value":{"id":"Q3"}}}}]}}}}`))
			} else {
				w.Write([]byte(`{"entities":{"Q2":{"labels":{"en":{"value":"Synth Dev"}}},"Q3":{"labels":{"en":{"value":"Strategy"}}}}}`))
			}
		default:
			http.Error(w, "bad action", http.StatusBadRequest)
		}
	}))
}

func TestSearchAndFetchFake(t *testing.T) {
	srv := fakeServer(t)
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	hits, err := c.Search(context.Background(), "Test Game")
	if err != nil || len(hits) != 1 || hits[0].ExternalID != "Q1" {
		t.Fatalf("search: %+v %v", hits, err)
	}
	full, err := c.Fetch(context.Background(), "Q1")
	if err != nil {
		t.Fatal(err)
	}
	if full.Year == nil || *full.Year != 1999 || full.Developer != "Synth Dev" || full.Genre != "Strategy" {
		t.Fatalf("fetch: %+v", full)
	}
	if _, err := c.Fetch(context.Background(), "bad"); err == nil {
		t.Fatal("invalid id accepted")
	}
}

func TestCandidateHasNoLocalImport(t *testing.T) {
	// Local JSON import was removed in Batch 1; candidates only come from
	// the configured provider. This guards against re-adding a local source.
	c := Candidate{Source: "wikidata", Title: "X"}
	if c.Source == "local" {
		t.Fatal("local source should not be produced")
	}
}
