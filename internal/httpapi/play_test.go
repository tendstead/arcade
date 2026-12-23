package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arcade/internal/domain"
	"arcade/internal/store"
	"arcade/internal/webbuilds"
)

func TestIsolatedGameHost(t *testing.T) {
	ctx := t.Context()
	st := store.NewMemory()
	s := New(st)
	cfg, err := webbuilds.Demo(t.TempDir(), "8123")
	if err != nil {
		t.Fatal(err)
	}
	s.WebBuilds = cfg
	admin := demoKey(t, s, "admin")
	member := demoKey(t, s, "member")
	guest := demoKey(t, s, "guest")
	origin := cfg.Builds[0].PlayerOrigin("member")
	catalog, play := s.Handler(), s.PlayHandler()
	g := domain.WebGame{ID: "test", Title: "Test", BuildID: "signal", Collections: []string{"Family"}, Updated: time.Now().UTC()}
	if err = st.PutWebGame(ctx, g, false); err != nil {
		t.Fatal(err)
	}
	call := func(handler http.Handler, method, url, body string, c *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("X-Arcade", "1")
		if strings.HasPrefix(url, origin) {
			r.Header.Set("Origin", origin)
			r.Header.Set("X-Arcade-Launch", "1")
		}
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d %s", method, url, w.Code, want, w.Body.String())
		}
		return w
	}
	login := func(key string) *http.Cookie { return &http.Cookie{Name: cookieName, Value: key} }
	set := func(enabled bool) {
		settings, _ := st.GetSettings(ctx)
		settings.WebGamesEnabled = enabled
		if _, err := st.UpdateSettings(ctx, settings); err != nil {
			t.Fatal(err)
		}
	}
	launch := func(key string, want int) string {
		t.Helper()
		w := call(catalog, "POST", "/api/web-games/test/play", "", login(key), want)
		if want != 200 {
			return ""
		}
		var response struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		expected := origin
		if key == admin {
			expected = cfg.Builds[0].PlayerOrigin("admin")
		}
		code, ok := strings.CutPrefix(response.URL, expected+"/_arcade/start#")
		if !ok {
			t.Fatal("wrong origin")
		}
		return code
	}
	launch(admin, 404)
	set(true)
	launch(member, 404)
	launch(admin, 200)
	g.Published = true
	if err = st.PutWebGame(ctx, g, false); err != nil {
		t.Fatal(err)
	}
	launch(guest, 404)
	call(play, "GET", origin+"/", "", login(admin), 404)
	code := launch(member, 200)
	response := call(play, "POST", origin+"/_arcade/exchange", code, nil, 204)
	cookie := response.Result().Cookies()[0]
	if cookie.Name == cookieName || cookie.Value == member || !cookie.HttpOnly || cookie.Domain != "" {
		t.Fatal("session isolation")
	}
	call(play, "POST", origin+"/_arcade/exchange", code, nil, 404)
	call(play, "GET", origin+"/", "", cookie, 200)
	call(play, "GET", origin+"/signal.js", "", cookie, 200)
	call(play, "GET", origin+"/api/games", "", cookie, 404)
	call(play, "GET", "http://other.localhost:8123/", "", cookie, 404)
	set(false)
	call(play, "GET", origin+"/signal.js", "", cookie, 404)
	set(true)
	_, groups := s.Access.Snapshot()
	for _, group := range groups {
		if group.ID == "Family" {
			group.Grants["member"] = "deny"
			if _, err = s.Access.PutCollection(ctx, "admin", group); err != nil {
				t.Fatal(err)
			}
		}
	}
	call(play, "GET", origin+"/signal.js", "", cookie, 404)
	launch(member, 404)
	call(catalog, "DELETE", "/api/web-games/test", "", login(admin), 204)
	launch(admin, 404)
}

func TestExternalPublication(t *testing.T) {
	ctx := t.Context()
	st := store.NewMemory()
	s := New(st)
	h := asAdmin(t, s)
	settings, _ := st.GetSettings(ctx)
	settings.WebGamesEnabled = true
	if _, err := st.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	submit := func(method, path string, g domain.WebGame, code int) domain.WebGame {
		t.Helper()
		body, _ := json.Marshal(g)
		r := httptest.NewRequest(method, "/api/web-games"+path, strings.NewReader(string(body)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
		var result domain.WebGame
		if code < 300 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	g := domain.WebGame{Title: "Link", URL: "http://example.invalid", Published: true}
	submit("POST", "", g, 400)
	g.URL = "https://example.invalid"
	g.LegacyRuntime = "ruffle"
	submit("POST", "", g, 400)
	g.LegacyRuntime = ""
	draft := submit("POST", "", g, 201)
	if draft.Published {
		t.Fatal("creation published a draft")
	}
	draft.Published = true
	published := submit("PUT", "/"+draft.ID, draft, 200)
	if !published.Published {
		t.Fatal("did not publish")
	}
	submit("PUT", "/"+draft.ID, draft, 409)
	published.URL = "https://other.invalid"
	if submit("PUT", "/"+draft.ID, published, 200).Published {
		t.Fatal("changed destination retained publication")
	}
}
