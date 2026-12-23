package httpapi

import (
	"arcade/internal/domain"
	"arcade/internal/store"
	"arcade/internal/webbuilds"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBackupPermissionsAndQuota(t *testing.T) {
	ctx := t.Context()
	st := store.NewMemory()
	s := New(st)
	cfg, err := webbuilds.Demo(t.TempDir(), "8123")
	if err != nil {
		t.Fatal(err)
	}
	s.WebBuilds = cfg
	member := demoKey(t, s, "member")
	guest := demoKey(t, s, "guest")
	settings, _ := st.GetSettings(ctx)
	settings.WebGamesEnabled = true
	if _, err := st.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	g := domain.WebGame{ID: "test", Title: "Test", BuildID: "signal", Collections: []string{"Family"}, Published: true}
	put := func() {
		if err := st.PutWebGame(ctx, g, false); err != nil {
			t.Fatal(err)
		}
	}
	put()
	h := s.Handler()
	call := func(key, method, path, body string, want int) store.Archive {
		t.Helper()
		r := httptest.NewRequest(method, "/api/web-games/test/backups"+path, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: cookieName, Value: key})
		r.Header.Set("X-Arcade", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d %s", w.Code, want, w.Body.String())
		}
		var a store.Archive
		if want == 200 && path == "" {
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	const body = `{"revision":"","consent":true,"save":{"game":"signal-catch","version":1,"turns":2,"best":1,"streak":0}}`
	call(guest, "GET", "", "", 404)
	call(member, "POST", "", strings.Replace(body, "true", "false", 1), 400)
	call(member, "POST", "", strings.Replace(body, "turns", "x", 1), 400)
	call(member, "POST", "", strings.Replace(body, "best\":1", "best\":3", 1), 400)
	rev := ""
	var first string
	for i := 0; i <= 10; i++ {
		want := 200
		if i == 10 {
			want = 400
		}
		a := call(member, "POST", "", strings.Replace(body, `""`, `"`+rev+`"`, 1), want)
		if i == 10 {
			break
		}
		if len(a.Items) != i+1 || a.Items[0].Data != "" || a.Revision == rev {
			t.Fatal("incorrect archive")
		}
		if i == 0 {
			first = "/" + a.Items[0].ID
		}
		rev = a.Revision
	}
	call(member, "GET", first, "", 200)
	g.Collections = nil
	put()
	call(member, "GET", first, "", 404)
	call(member, "POST", "", body, 404)
	call(member, "DELETE", first+"?revision="+rev, "", 404)
	g.Collections = []string{"Family"}
	put()
	cfg.Builds[0].SaveAdapter = ""
	call(member, "GET", "", "", 404)
}
