package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"arcade/internal/sources"
	"arcade/internal/store"
)

func setupSourcesServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Game"), 0o755)
	os.WriteFile(filepath.Join(root, "Game", "setup.exe"), []byte("INSTALLER"), 0o644)
	os.WriteFile(filepath.Join(root, "Game", "readme.txt"), []byte("hi"), 0o644)
	os.MkdirAll(filepath.Join(root, "Game", "saves"), 0o755)
	os.WriteFile(filepath.Join(root, "Game", "saves", "s.dat"), []byte("secret"), 0o644)
	roots, err := sources.ParseRoots(root)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(store.NewMemory())
	srv.Sources = &sources.Config{Roots: roots}
	ts := httptest.NewServer(asAdmin(t, srv))
	t.Cleanup(ts.Close)
	return ts, roots[0].ID
}

func doJSON(t *testing.T, method, url, body string, want int) map[string]any {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = bytes.NewBufferString(body)
	}
	req, _ := http.NewRequest(method, url, rdr)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s %s -> %d want %d: %s", method, url, resp.StatusCode, want, b)
	}
	var v map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&v)
	return v
}

func TestSourcesScanImportDownload(t *testing.T) {
	ts, rootID := setupSourcesServer(t)
	// Unknown root rejected (default deny).
	doJSON(t, "POST", ts.URL+"/api/sources", `{"name":"Bad","kind":"local","root_id":"nope"}`, http.StatusBadRequest)
	src := doJSON(t, "POST", ts.URL+"/api/sources", `{"name":"Main","kind":"local","root_id":"`+rootID+`","enabled":true}`, http.StatusCreated)
	srcID := src["id"].(string)

	resp, _ := http.Post(ts.URL+"/api/sources/"+srcID+"/scan", "application/json", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("scan %d", resp.StatusCode)
	}
	var cands []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&cands)
	resp.Body.Close()
	found := false
	for _, c := range cands {
		if c["rel_path"] == "Game/setup.exe" {
			found = true
		}
		if c["rel_path"] == "Game/saves/s.dat" {
			t.Fatal("save file scanned")
		}
	}
	if !found {
		t.Fatalf("setup.exe not in candidates: %+v", cands)
	}
	// Import as new game.
	d := doJSON(t, "POST", ts.URL+"/api/sources/"+srcID+"/import", `{"rel_path":"Game/setup.exe","title":"Synthetic Game","kind":"installer"}`, http.StatusCreated)
	distID := d["id"].(string)
	if d["source_id"] != srcID || d["rel_path"] != "Game/setup.exe" {
		t.Fatalf("imported dist %+v", d)
	}
	// Download streams the real file.
	resp, _ = http.Get(ts.URL + "/api/distributions/" + distID + "/download")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "INSTALLER" {
		t.Fatalf("download body %q", b)
	}
	// Traversal in browse rejected.
	resp, _ = http.Get(ts.URL + "/api/distributions/" + distID + "/browse?path=../x")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("browse traversal %d", resp.StatusCode)
	}
	resp.Body.Close()
	url := ts.URL + "/api/sources/" + srcID
	doJSON(t, "POST", url+"/test", "", 204)
	doJSON(t, "PUT", url, `{"name":"Main","kind":"local","root_id":"`+rootID+`","enabled":false}`, 200)
	doJSON(t, "POST", url+"/test", "", 409)
	doJSON(t, "POST", url+"/import", "{}", 409)
	doJSON(t, "GET", ts.URL+"/api/distributions/"+distID+"/download", "", 409)
}

func TestDownloadUnlinkedDistribution(t *testing.T) {
	ts, _ := setupSourcesServer(t)
	g := doJSON(t, "POST", ts.URL+"/api/games", `{"title":"Manual"}`, http.StatusCreated)
	d := doJSON(t, "POST", ts.URL+"/api/games/"+g["id"].(string)+"/distributions", `{"label":"x","kind":"installer","rel_path":"a/b.exe"}`, http.StatusCreated)
	resp, _ := http.Get(ts.URL + "/api/distributions/" + d["id"].(string) + "/download")
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("unlinked download %d, want 409", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestProfileManagement(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	v, err := sources.OpenVault(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.NewMemory())
	s.Sources = &sources.Config{Managed: v}
	ts := httptest.NewServer(asAdmin(t, s))
	defer ts.Close()
	url := ts.URL + "/api/sources/profiles"
	doJSON(t, "POST", url, `{"name":"Missing fingerprint"}`, 400)
	p := doJSON(t, "POST", url, `{"name":"Test","host":"example.invalid","user":"reader","port":22,"base_path":"/archive","fingerprint":"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`, 201)
	if p["public_key"] == nil || len(p) != 9 {
		t.Fatalf("unexpected public fields: %d", len(p))
	}
	id := p["id"].(string)
	a := doJSON(t, "POST", ts.URL+"/api/sources", `{"name":"Archive","kind":"sftp","profile_id":"`+id+`","enabled":true}`, 201)
	doJSON(t, "DELETE", url+"/"+id, "", 409)
	doJSON(t, "DELETE", ts.URL+"/api/sources/"+a["id"].(string), "", 204)
	doJSON(t, "DELETE", url+"/"+id, "", 204)
	member := demoKey(t, s, "member")
	for method, path := range map[string]string{"GET": "profiles", "POST": "profiles/test/test", "DELETE": "profiles/test", "PUT": "profiles/test"} {
		r := httptest.NewRequest(method, "/api/sources/"+path, nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: member})
		r.Header.Set("X-Arcade", "1")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("member %s %d", method, w.Code)
		}
	}
}
