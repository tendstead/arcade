package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"arcade/internal/domain"
	"arcade/internal/metadata"
	"arcade/internal/store"
)

func TestMetadataGateApplyFillMissingOnlyAndImportGone(t *testing.T) {
	st := store.NewMemory()
	srv := New(st)
	srv.Metadata = &metadata.Client{BaseURL: "http://127.0.0.1:1/unused", HTTP: http.DefaultClient}
	ts := httptest.NewServer(asAdmin(t, srv))
	defer ts.Close()
	post := func(path, body string) (int, map[string]any) {
		resp, err := http.Post(ts.URL+path, "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return resp.StatusCode, v
	}
	g, err := st.CreateGame(t.Context(), domain.Game{Title: "Manual Title", Developer: "Manual Dev", Genre: "Manual Genre"})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := post("/api/games/"+g.ID+"/metadata/lookup", `{"query":"x"}`); code != http.StatusForbidden {
		t.Fatalf("disabled lookup -> %d", code)
	}
	// Local provider is no longer accepted.
	if _, err := st.UpdateSettings(t.Context(), domain.Settings{PreferredPlatforms: []string{"linux"}, MetadataEnabled: true, MetadataProvider: "local"}); err == nil {
		t.Fatal("local provider accepted")
	}
	if _, err := st.UpdateSettings(t.Context(), domain.Settings{PreferredPlatforms: []string{"linux"}, MetadataEnabled: true, MetadataProvider: "wikidata"}); err != nil {
		t.Fatal(err)
	}
	// Import endpoint removed: 404 (no route), not a successful import.
	if code, _ := post("/api/games/"+g.ID+"/metadata/import", `{"title":"Imported"}`); code != http.StatusNotFound {
		t.Fatalf("import endpoint -> %d, want 404", code)
	}
	// Apply fills only missing values: genre/developer/title preserved,
	// year/publisher/description filled.
	code, v := post("/api/games/"+g.ID+"/metadata/apply", `{"candidate":{"title":"Other","year":2001,"genre":"Strategy","developer":"Other Dev","publisher":"Pub","description":"Desc"}}`)
	if code != http.StatusOK || v["genre"] != "Manual Genre" || v["developer"] != "Manual Dev" || v["title"] != "Manual Title" || v["publisher"] != "Pub" || v["description"] != "Desc" {
		t.Fatalf("apply -> %d %+v", code, v)
	}
	// Remote cover in a candidate is rejected when it would fill a missing cover.
	if code, _ := post("/api/games/"+g.ID+"/metadata/apply", `{"candidate":{"title":"X","cover_url":"https://example.test/x.svg"}}`); code != http.StatusBadRequest {
		t.Fatalf("remote cover apply -> %d", code)
	}
	// Web distribution validation preserved.
	if code, _ := post("/api/games/"+g.ID+"/distributions", `{"label":"Web","kind":"unknown","rel_path":"Web/x.txt","web_url":"http://example.test/x"}`); code != http.StatusBadRequest {
		t.Fatalf("http web_url -> %d", code)
	}
	if code, _ := post("/api/games/"+g.ID+"/distributions", `{"label":"Web","kind":"unknown","rel_path":"Web/x.txt","web_url":"https://example.test/x"}`); code != http.StatusCreated {
		t.Fatalf("https web_url -> %d", code)
	}
}

func TestMetadataLookupReturnsLightweightHitsOnly(t *testing.T) {
	// Fake provider: search returns one hit; Fetch would be a second call.
	// Lookup must make exactly one Search call (no per-result enrichment).
	st := store.NewMemory()
	srv := New(st)
	calls := 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"search":[{"id":"Q1","label":"Test Game","description":"synthetic"}]}`))
	}))
	defer fake.Close()
	srv.Metadata = &metadata.Client{BaseURL: fake.URL, HTTP: fake.Client()}
	if _, err := st.UpdateSettings(t.Context(), domain.Settings{PreferredPlatforms: []string{"linux"}, MetadataEnabled: true, MetadataProvider: "wikidata"}); err != nil {
		t.Fatal(err)
	}
	g, _ := st.CreateGame(t.Context(), domain.Game{Title: "Test Game"})
	resp, err := http.Post(tsURL(srv, t)+"/api/games/"+g.ID+"/metadata/lookup", "application/json", bytes.NewBufferString(`{"query":"Test Game"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || calls != 1 {
		t.Fatalf("lookup status %d calls %d", resp.StatusCode, calls)
	}
}

func tsURL(srv *Server, t *testing.T) string {
	t.Helper()
	ts := httptest.NewServer(asAdmin(t, srv))
	t.Cleanup(ts.Close)
	return ts.URL
}
