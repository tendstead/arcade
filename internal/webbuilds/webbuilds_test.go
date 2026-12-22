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
