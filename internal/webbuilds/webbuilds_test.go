package webbuilds

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) (*Config, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>Synthetic build</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "link.txt"))
	return &Config{Builds: []Build{{ID: "demo", Name: "Demo", Dir: dir}}}, dir
}

func TestServeBuild(t *testing.T) {
	cfg, _ := setup(t)
	srv := httptest.NewServer(cfg.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/demo/")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("index: %v %v", resp.StatusCode, err)
	}
	if resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing CSP")
	}
	resp.Body.Close()
	for _, p := range []string{"/demo/../secret.txt", "/demo/%2e%2e/secret.txt", "/demo/link.txt", "/unknown/", "/api/games"} {
		r, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusNotFound {
			t.Errorf("%s -> %d, want 404", p, r.StatusCode)
		}
		r.Body.Close()
	}
}

func TestLoadValidation(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "builds.json")
	if err := os.WriteFile(f, []byte(`[{"id":"Bad_ID","name":"x","dir":"`+dir+`"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(f); err == nil {
		t.Fatal("bad id accepted")
	}
	if err := os.WriteFile(f, []byte(`[{"id":"ok","name":"OK","dir":"`+dir+`"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(f)
	if err != nil || len(cfg.Public()) != 1 || cfg.Public()[0].ID != "ok" {
		t.Fatalf("load: %+v %v", cfg, err)
	}
}

func TestDedicatedOriginsAndRoots(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{Builds: []Build{{ID: "one", Dir: dir}}}
	for _, root := range []string{dir, filepath.Dir(dir)} {
		if cfg.SeparateRoots([]string{root}) == nil {
			t.Fatal("overlapping build accepted")
		}
	}
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if cfg.SeparateRoots([]string{nested}) == nil {
		t.Fatal("nested source accepted")
	}
	if cfg.SeparateRoots([]string{t.TempDir()}) != nil {
		t.Fatal("independent roots rejected")
	}
	for _, origin := range []string{"http://public.example", "https://example.invalid/path", "https://example.invalid:8000"} {
		f := filepath.Join(t.TempDir(), "builds.json")
		data := `[{"id":"one","name":"One","dir":"` + dir + `","origin":"https://example.invalid"},{"id":"two","name":"Two","dir":"` + nested + `","origin":"` + origin + `"}]`
		if err := os.WriteFile(f, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(f); err == nil {
			t.Errorf("accepted origin %s", origin)
		}
	}
}

func TestEngineHeadersAndInspection(t *testing.T) {
	cfg, dir := setup(t)
	b := &cfg.Builds[0]
	b.Runtime = "unity"
	b.Threads = true
	b.Origin = "https://build.example.invalid"
	for _, tc := range []struct{ name, mime, enc string }{
		{"runtime.wasm.br", "application/wasm", "br"},
		{"runtime.data.gz", "application/octet-stream", "gzip"},
		{"framework.js.br", "application/javascript", "br"},
		{"runtime.pck", "application/octet-stream", ""},
		{"runtime.wasm.unityweb", "application/octet-stream", ""},
	} {
		if err := os.WriteFile(filepath.Join(dir, tc.name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		cfg.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/demo/"+tc.name, nil))
		h := w.Header()
		if w.Code != 200 || h.Get("Content-Type") != tc.mime || h.Get("Content-Encoding") != tc.enc || h.Get("Cross-Origin-Embedder-Policy") != "require-corp" || h.Get("Cross-Origin-Opener-Policy") != "same-origin" {
			t.Fatalf("headers for %s: %v", tc.name, h)
		}
	}
	info := cfg.Public()[0]
	if !info.Wasm || len(info.Compression) != 2 || len(info.Warnings) != 0 {
		t.Fatal(info)
	}
	b.Runtime = "godot"
	if len(b.inspect().Warnings) != 0 {
		t.Fatal(b.inspect())
	}
	if err := os.Remove(filepath.Join(dir, "runtime.pck")); err != nil {
		t.Fatal(err)
	}
	if len(b.inspect().Warnings) == 0 {
		t.Fatal("missing pack was not reported")
	}
	b.Threads = false
	h := make(http.Header)
	b.headers(h, "index.html")
	if h.Get("Cross-Origin-Embedder-Policy") != "" {
		t.Fatal("unexpected isolation mode")
	}
}

func TestPlayerOriginSurvivesBuildMove(t *testing.T) {
	c, err := Demo(t.TempDir(), "8123")
	if err != nil {
		t.Fatal(err)
	}
	b := c.Builds[0]
	first := b.PlayerOrigin("one")
	if first == b.PlayerOrigin("two") {
		t.Fatal("shared player storage")
	}
	b.Name = "Moved"
	b.Dir = t.TempDir()
	if first != b.PlayerOrigin("one") {
		t.Fatal("renaming or moving changed storage partition")
	}
	b.ID = "new-game"
	if first == b.PlayerOrigin("one") {
		t.Fatal("shared game storage")
	}
}
