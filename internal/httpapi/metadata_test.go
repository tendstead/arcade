package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"arcade/internal/domain"
	"arcade/internal/metadata"
	"arcade/internal/store"
)

func TestMetadataGateApplyFillMissingOnlyAndImportGone(t *testing.T) {
	st := store.NewMemory()
	srv := New(st)
	srv.Metadata = metadata.NewQueue(st, metadata.Providers(true))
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
	// A browser may confirm only a server-generated preview.
	if code, _ := post("/api/games/"+g.ID+"/metadata/apply", `{"candidate":{"title":"Other","cover_url":"https://example.test/x.svg"}}`); code != 400 {
		t.Fatalf("untrusted candidate accepted %d", code)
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
	var calls atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"search":[{"id":"Q1","label":"Test Game","description":"synthetic"}]}`))
	}))
	defer fake.Close()
	srv.Metadata = metadata.NewQueue(st, map[string]metadata.Provider{"wikidata": &metadata.Client{BaseURL: fake.URL, HTTP: fake.Client()}})
	if err := srv.Metadata.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateSettings(t.Context(), domain.Settings{PreferredPlatforms: []string{"linux"}, MetadataEnabled: true, MetadataProvider: "wikidata"}); err != nil {
		t.Fatal(err)
	}
	g, _ := st.CreateGame(t.Context(), domain.Game{Title: "Test Game"})
	resp, err := http.Post(tsURL(srv, t)+"/api/games/"+g.ID+"/metadata/lookup", "application/json", bytes.NewBufferString(`{"query":"Test Game"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline) && srv.Metadata.Status(g).State != "review"; {
		time.Sleep(time.Millisecond)
	}
	if resp.StatusCode != http.StatusAccepted || calls.Load() != 1 || srv.Metadata.Status(g).State != "review" {
		t.Fatalf("lookup status %d calls %d", resp.StatusCode, calls.Load())
	}
}

func tsURL(srv *Server, t *testing.T) string {
	t.Helper()
	ts := httptest.NewServer(asAdmin(t, srv))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestQueuePrivateAndNewGamesOptIn(t *testing.T) {
	st := store.NewMemory()
	srv := New(st)
	srv.Metadata = metadata.NewQueue(st, metadata.Providers(true))
	url := tsURL(srv, t)
	settings := domain.Settings{MetadataEnabled: true, MetadataProvider: "wikidata", PreferredPlatforms: []string{"linux"}}
	if _, err := st.UpdateSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	doJSON(t, "POST", url+"/api/games", `{"title":"Explicit only"}`, 201)
	if len(srv.Metadata.List()) != 0 {
		t.Fatal("unrequested work")
	}
	settings.MetadataAuto = true
	if _, err := st.UpdateSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	game := doJSON(t, "POST", url+"/api/games", `{"title":"Automatic"}`, 201)
	if len(srv.Metadata.List()) != 1 {
		t.Fatal("missing job")
	}
	key := demoKey(t, srv, "member")
	path := "/api/games/" + game["id"].(string) + "/metadata"
	for _, route := range []string{"/api/metadata", path, path + "/lookup", path + "/preview", path + "/ignore", path + "/apply"} {
		method := "POST"
		if route == path || route == "/api/metadata" {
			method = "GET"
		}
		req := httptest.NewRequest(method, route, nil)
		req.Header.Set("X-Arcade", "1")
		req.AddCookie(&http.Cookie{Name: cookieName, Value: key})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Fatalf("member access %s: %d", route, rec.Code)
		}
	}
}
