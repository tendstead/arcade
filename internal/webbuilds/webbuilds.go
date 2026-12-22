// Package webbuilds serves operator-configured, authorized standalone
// browser builds on a SEPARATE origin from the catalog API. It never
// serves the game library, never lists directories, rejects traversal
// and symlinks, and sends a restrictive CSP. Default-deny: no config,
// no builds.
package webbuilds

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Build is one operator-configured static build directory.
type Build struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Dir  string `json:"dir"` // server-side only; never serialised to the API
}

type fileEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Dir  string `json:"dir"`
}

// Public is the non-secret view exposed to the browser.
type Public struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Config struct{ Builds []Build }

func (c *Config) Public() []Public {
	out := []Public{}
	if c == nil {
		return out
	}
	for _, b := range c.Builds {
		out = append(out, Public{ID: b.ID, Name: b.Name})
	}
	return out
}

func (c *Config) Find(id string) (Build, bool) {
	if c == nil {
		return Build{}, false
	}
	for _, b := range c.Builds {
		if b.ID == id {
			return b, true
		}
	}
	return Build{}, false
}

// Load reads a JSON file: [{"id":"demo","name":"Demo","dir":"/abs/path"}].
// IDs must be safe slugs; dirs must be absolute existing directories.
func Load(file string) (*Config, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var entries []fileEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("web builds config: %w", err)
	}
	cfg := &Config{}
	seen := map[string]bool{}
	for _, e := range entries {
		if !validID(e.ID) || strings.TrimSpace(e.Name) == "" {
			return nil, fmt.Errorf("web builds config: invalid id/name %q", e.ID)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("web builds config: duplicate id %q", e.ID)
		}
		seen[e.ID] = true
		if !filepath.IsAbs(e.Dir) {
			return nil, fmt.Errorf("web build %q: dir is not absolute", e.ID)
		}
		info, err := os.Stat(e.Dir)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("web build %q: dir is not an existing directory", e.ID)
		}
		cfg.Builds = append(cfg.Builds, Build{ID: e.ID, Name: e.Name, Dir: filepath.Clean(e.Dir)})
	}
	return cfg, nil
}

func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// Handler serves /{id}/... for configured builds only. The catalog API
// is not mounted here, so builds cannot reach it.
func (c *Config) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", c.serve)
	return mux
}

func (c *Config) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/")
	id, sub, ok := strings.Cut(rest, "/")
	if !ok {
		sub = ""
	}
	b, found := c.Find(id)
	if !found {
		http.NotFound(w, r)
		return
	}
	if sub == "" || sub == "/" {
		sub = "index.html"
	}
	// Reject traversal before touching the filesystem.
	clean := path.Clean("/" + sub)
	if clean == "/" || strings.Contains(clean, "..") {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(b.Dir, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	// Containment + symlink rejection: resolved target must stay in Dir.
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	root, err := filepath.EvalSymlinks(b.Dir)
	if err != nil || (resolved != root && !strings.HasPrefix(resolved, root+string(filepath.Separator))) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Lstat(resolved)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(resolved)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'none'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(resolved), info.ModTime(), f)
}

var ErrNoBuilds = errors.New("no web builds configured")
