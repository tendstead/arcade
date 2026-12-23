// Package webbuilds serves operator-configured, authorized standalone
// browser builds on a SEPARATE origin from the catalog API. It never
// serves the game library, never lists directories, rejects traversal
// and symlinks, and sends a restrictive CSP. Default-deny: no config,
// no builds.
package webbuilds

import (
	"arcade/internal/sources"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Build is one operator-configured static build directory.
type Build struct {
	SaveAdapter    string `json:"save_adapter"`
	ManualSaves    bool   `json:"manual_saves"`
	AccountOrigins bool   `json:"account_origins"`
	Runtime        string `json:"runtime"`
	Threads        bool   `json:"threads"`
	Origin         string `json:"origin"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Dir            string `json:"dir"` // server-side only; never serialised to the API
}

type fileEntry = Build

// Public is the non-secret view exposed to the browser.
type Public struct {
	ManualSaves    bool     `json:"manual_saves"`
	AccountOrigins bool     `json:"account_origins"`
	Runtime        string   `json:"runtime"`
	Threads        bool     `json:"threads"`
	Compression    []string `json:"compression"`
	Wasm           bool     `json:"has_wasm"`
	Warnings       []string `json:"warnings"`
	ID             string   `json:"id"`
	Name           string   `json:"name"`
}

type Config struct{ Builds []Build }

func (c *Config) Public() []Public {
	out := []Public{}
	if c == nil {
		return out
	}
	for _, b := range c.Builds {
		out = append(out, b.inspect())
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
		if e.SaveAdapter != "" && !e.SupportsBackups() {
			return nil, fmt.Errorf("unsupported save integration for %q", e.ID)
		}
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
		if e.AccountOrigins && e.Origin == "" {
			return nil, errors.New("account origins require a dedicated game hostname")
		}
		if origin := e.Origin; origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Hostname() == "" || u.User != nil || origin != u.Scheme+"://"+u.Host || u.Scheme != "https" && !(u.Scheme == "http" && strings.HasSuffix(u.Hostname(), ".localhost")) {
				return nil, errors.New("web build needs a dedicated HTTPS origin without a path")
			}
			for _, other := range cfg.Builds {
				if other.Origin == "" {
					continue
				}
				v, _ := url.Parse(other.Origin)
				if strings.EqualFold(u.Hostname(), v.Hostname()) {
					return nil, errors.New("each build needs its own hostname")
				}
			}
		}
		real, err := filepath.EvalSymlinks(e.Dir)
		if err != nil || real != filepath.Clean(e.Dir) {
			return nil, errors.New("web build directory cannot use symlinks")
		}
		switch e.Runtime {
		case "":
			e.Runtime = "html"
		case "html", "webgl", "wasm", "unity", "godot":
		default:
			return nil, errors.New("unknown web runtime")
		}
		e.Dir = filepath.Clean(e.Dir)
		cfg.Builds = append(cfg.Builds, e)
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
	for _, part := range strings.Split(sub, "/") {
		if strings.HasPrefix(part, ".") || part == "" {
			http.NotFound(w, r)
			return
		}
	}
	f, err := sources.OpenLocal(b.Dir, "", sub)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	b.headers(w.Header(), sub)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(sub), info.ModTime(), f)
}

var ErrNoBuilds = errors.New("no web builds configured")

// SeparateRoots rejects accidental exposure of library files or nested builds.
func (c *Config) SeparateRoots(other []string) error {
	if c == nil {
		return nil
	}
	paths := append([]string{}, other...)
	for _, b := range c.Builds {
		for _, dir := range paths {
			real, err := filepath.EvalSymlinks(dir)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return err
			}
			abs, err := filepath.Abs(real)
			if err != nil {
				return err
			}
			forward, err := filepath.Rel(abs, b.Dir)
			if err != nil {
				return err
			}
			reverse, err := filepath.Rel(b.Dir, abs)
			if err != nil {
				return err
			}
			if filepath.IsLocal(forward) || filepath.IsLocal(reverse) {
				return errors.New("use separate, non-overlapping directories for each web build and library")
			}
		}
		paths = append(paths, b.Dir)
	}
	return nil
}
func (b Build) SupportsBackups() bool {
	return b.SaveAdapter == "signal-v1" && b.ManualSaves && b.AccountOrigins
}
