package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arcade/internal/access"
	"arcade/internal/domain"
	"arcade/internal/store"
)

func demoKey(t *testing.T, s *Server, name string) string {
	t.Helper()
	if !s.Access.Demo() {
		s.Access = access.Demo(nil, domain.Settings{PreferredPlatforms: []string{"linux"}})
	}
	_, key, ok := s.Access.Login(name, "")
	if !ok {
		t.Fatal("demo login")
	}
	return key
}
func asAdmin(t *testing.T, s *Server) http.Handler {
	key := demoKey(t, s, "admin")
	handler := s.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Arcade", "1")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: key})
		handler.ServeHTTP(w, r)
	})
}
func TestCollectionAccess(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	s := New(st)
	member := demoKey(t, s, "member")
	guest := demoKey(t, s, "guest")
	curator := demoKey(t, s, "curator")
	admin := demoKey(t, s, "admin")
	handler := s.Handler()
	request := func(key, method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: cookieName, Value: key})
		r.Header.Set("X-Arcade", "1")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	game := func(title string) domain.Game {
		g, err := st.CreateGame(ctx, domain.Game{Title: title})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	a, b, shared, private := game("A"), game("B"), game("Shared"), game("Private")
	dist, err := st.AddDistribution(ctx, domain.Distribution{GameID: a.ID, RelPath: "a.zip", Kind: "archive", Label: "Only A"})
	if err != nil {
		t.Fatal(err)
	}
	grant := func(c access.Collection) access.Collection {
		t.Helper()
		v, err := s.Access.PutCollection(ctx, "admin", c)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	family := grant(access.Collection{Name: "A", GameIDs: []string{a.ID, shared.ID}, Grants: map[string]string{"member": "allow", "curator": "allow"}})
	grant(access.Collection{Name: "B", GameIDs: []string{b.ID, shared.ID}, Grants: map[string]string{"guest": "allow"}})
	request("", "GET", "games", "", 401)
	request(member, "GET", "games/"+a.ID, "", 200)
	request(guest, "GET", "games/"+b.ID, "", 200)
	request(member, "GET", "games/"+b.ID, "", 404)
	request(guest, "GET", "games/"+a.ID, "", 404)
	for _, key := range []string{member, guest, curator} {
		request(key, "GET", "games/"+shared.ID, "", 200)
		request(key, "GET", "games/"+private.ID, "", 404)
		request(key, "GET", "sources/roots", "", 403)
		request(key, "GET", "access", "", 403)
		request(key, "POST", "games", "{}", 403)
		request(key, "PUT", "settings", `{"web_games_enabled":true}`, 403)
		if body := request(key, "GET", "games?q=Private", "", 200); strings.TrimSpace(body) != "[]" {
			t.Fatal(body)
		}
	}
	request(member, "PUT", "games/"+a.ID, "{}", 403)
	request(guest, "POST", "distributions/"+dist.ID+"/reports", "{}", 404)
	for _, path := range []string{"download", "browse", "browse/download"} {
		request(guest, "GET", "distributions/"+dist.ID+"/"+path, "", 404)
	}
	if strings.Contains(request(guest, "GET", "inventory", "", 200), "a.zip") {
		t.Fatal("hidden path")
	}
	if !strings.Contains(request(guest, "GET", "summary", "", 200), `"games":2,"distributions":0`) {
		t.Fatal("hidden counts")
	}
	payload, _ := json.Marshal(a)
	request(curator, "PUT", "games/"+a.ID, string(payload), 200)
	request(curator, "PUT", "games/"+a.ID, string(payload), 409)
	request(curator, "PUT", "games/"+b.ID, string(payload), 404)
	grant(access.Collection{Name: "Denied", GameIDs: []string{shared.ID}, Grants: map[string]string{"member": "deny"}})
	request(member, "GET", "games/"+shared.ID, "", 404)
	family.Grants = map[string]string{}
	grant(family)
	request(member, "GET", "games/"+a.ID, "", 404)
	request(member, "GET", "distributions/"+dist.ID+"/download", "", 404)
	request(admin, "GET", "games/"+a.ID, "", 200)
	request(member, "POST", "logout", "{}", 204)
	request(member, "GET", "games", "", 401)
}
func TestSessionLifecycle(t *testing.T) {
	s := New(store.NewMemory())
	h := s.Handler()
	a, err := s.Access.PutAccount(t.Context(), "bootstrap", access.Account{Username: "admin", Role: "admin", Profile: access.DefaultProfile(domain.Settings{PreferredPlatforms: []string{"linux"}})}, "synthetic password")
	if err != nil {
		t.Fatal(err)
	}
	post := func(origin, header string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"admin","password":"synthetic password"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Arcade", header)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if post("https://other.invalid", "1").Code != 403 || post("", "").Code != 403 {
		t.Fatal("request protection")
	}
	w := post("", "1")
	if w.Code != 200 || strings.Contains(w.Body.String(), "password") {
		t.Fatal(w.Code)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie flags")
	}
	if _, ok := s.Access.Resolve(c.Value); !ok {
		t.Fatal("missing session")
	}
	if _, err = s.Access.PutAccount(t.Context(), a.ID, a, "new synthetic password"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Access.Resolve(c.Value); ok {
		t.Fatal("old session survived password reset")
	}
	if post("", "1").Code != 401 {
		t.Fatal("old password still accepted")
	}
}
