// Package sources implements Pass 2: operator-allowlisted local roots and
// SSH/SFTP profiles, read-only bounded discovery, and safe streaming
// downloads. It never writes to, moves, extracts or executes source files.
// Secrets (key files, known_hosts) stay server-side; only non-secret
// profile metadata is ever exposed to the browser.
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"arcade/internal/domain"
)

// Bounds for scans and downloads.
const (
	MaxScanEntries = 2000
	MaxScanDepth   = 6
	DialTimeout    = 10 * time.Second
	OpTimeout      = 30 * time.Second
	MaxDownload    = 64 << 30 // 64 GiB safety cap on a single streamed file
)

// Root is an operator-configured allowlisted local directory.
type Root struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// Profile is an operator-configured SSH connection profile. KeyFile and
// KnownHostsFile are server-side only and must never be serialised.
type Profile struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	User           string `json:"user"`
	BasePath       string `json:"base_path"`
	KeyFile        string `json:"-"`
	KnownHostsFile string `json:"-"`
}

type profileFile struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	User           string `json:"user"`
	BasePath       string `json:"base_path"`
	KeyFile        string `json:"key_file"`
	KnownHostsFile string `json:"known_hosts_file"`
}

// Config holds operator configuration. Empty means default-deny.
type Config struct {
	Roots    []Root
	Profiles []Profile
}

func (c *Config) Root(id string) (Root, bool) {
	if c == nil {
		return Root{}, false
	}
	for _, r := range c.Roots {
		if r.ID == id {
			return r, true
		}
	}
	return Root{}, false
}
func (c *Config) Profile(id string) (Profile, bool) {
	if c == nil {
		return Profile{}, false
	}
	for _, p := range c.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// ParseRoots parses ARCADE_ALLOWED_ROOTS: comma-separated absolute paths.
// IDs are stable slugs derived from the path; duplicates are dropped.
func ParseRoots(raw string) ([]Root, error) {
	var out []Root
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("allowlisted root %q is not absolute", p)
		}
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("allowlisted root %q is not an existing directory", p)
		}
		id := "root-" + fmt.Sprintf("%x", fnv(p))
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, Root{ID: id, Path: filepath.Clean(p)})
	}
	return out, nil
}

func fnv(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// LoadProfiles reads an operator JSON file. Missing file = no profiles.
// Profiles require a key file and a known_hosts file; passwords are never
// accepted. BasePath must be absolute.
func LoadProfiles(file string) ([]Profile, error) {
	if file == "" {
		return nil, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("ssh profiles: %w", err)
	}
	var raw []profileFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("ssh profiles: invalid JSON: %w", err)
	}
	var out []Profile
	for _, r := range raw {
		if r.ID == "" || r.Name == "" || r.Host == "" || r.User == "" || r.KeyFile == "" || r.KnownHostsFile == "" {
			return nil, fmt.Errorf("ssh profile %q: id, name, host, user, key_file and known_hosts_file are required", r.ID)
		}
		if !path.IsAbs(r.BasePath) {
			return nil, fmt.Errorf("ssh profile %q: base_path must be absolute", r.ID)
		}
		if r.Port == 0 {
			r.Port = 22
		}
		if r.Port < 1 || r.Port > 65535 {
			return nil, fmt.Errorf("ssh profile %q: bad port", r.ID)
		}
		out = append(out, Profile{ID: r.ID, Name: r.Name, Host: r.Host, Port: r.Port, User: r.User, BasePath: path.Clean(r.BasePath), KeyFile: r.KeyFile, KnownHostsFile: r.KnownHostsFile})
	}
	return out, nil
}

// Candidate is one discovered entry, relative to the source root/base.
type Candidate struct {
	RelPath           string `json:"rel_path"`
	Name              string `json:"name"`
	IsDir             bool   `json:"is_dir"`
	Kind              string `json:"kind"`
	SizeBytes         *int64 `json:"size_bytes,omitempty"`
	AlreadyAssociated bool   `json:"already_associated,omitempty"`
}

// Entry is a remote (SFTP) directory entry.
type Entry struct {
	Name  string
	IsDir bool
	Size  int64
	Mode  os.FileMode // symlink bit preserved via ModeSymlink
}

// RemoteFS abstracts SFTP for testing with fakes.
type RemoteFS interface {
	ReadDir(ctx context.Context, p string) ([]Entry, error)
	Stat(ctx context.Context, p string) (Entry, error)
	Open(ctx context.Context, p string) (io.ReadCloser, error)
}

// isSaveDir keeps personal saves separate from game distributions.
func isSaveDir(name string) bool {
	switch strings.ToLower(name) {
	case "saves", "savegames", "save", "savedgames":
		return true
	}
	return false
}

var fileKinds = map[string]string{
	".exe": domain.KindExecutable, ".msi": domain.KindInstaller, ".run": domain.KindInstaller,
	".zip": domain.KindArchive, ".7z": domain.KindArchive, ".rar": domain.KindArchive,
	".tar": domain.KindArchive, ".gz": domain.KindArchive, ".iso": domain.KindImage,
	".img": domain.KindImage, ".cue": domain.KindImage, ".bin": domain.KindImage,
	".apk": domain.KindUnknown, ".dmg": domain.KindImage, ".sh": domain.KindExecutable,
}

// GuessKind classifies a candidate by extension / directory-ness.
func GuessKind(name string, isDir bool) string {
	if isDir {
		return domain.KindDirectory
	}
	if k, ok := fileKinds[strings.ToLower(path.Ext(name))]; ok {
		return k
	}
	return domain.KindUnknown
}

// ScanLocal walks rootAbs/subpath read-only. Symlinks are skipped entirely
// (never followed), save directories are skipped, and the walk is bounded.
func ScanLocal(rootAbs, subpath string) ([]Candidate, error) {
	base := filepath.Join(rootAbs, filepath.FromSlash(subpath))
	info, err := os.Lstat(base)
	if err != nil {
		return nil, fmt.Errorf("source location unavailable: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("source location is a symlink; refusing")
	}
	var out []Candidate
	count := 0
	err = filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, not fatal
		}
		if p == base {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		relSlash := filepath.ToSlash(rel)
		depth := strings.Count(relSlash, "/") + 1
		if depth > MaxScanDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && isSaveDir(d.Name()) {
			return filepath.SkipDir
		}
		count++
		if count > MaxScanEntries {
			return errScanLimit
		}
		c := Candidate{RelPath: relSlash, Name: d.Name(), IsDir: d.IsDir(), Kind: GuessKind(d.Name(), d.IsDir())}
		if !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				sz := fi.Size()
				c.SizeBytes = &sz
			}
		}
		out = append(out, c)
		return nil
	})
	if errors.Is(err, errScanLimit) {
		return out, fmt.Errorf("scan limit reached (%d entries); narrow the subpath", MaxScanEntries)
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

var errScanLimit = errors.New("scan limit")

// JoinRemote joins base + parts with path.Clean and verifies containment.
func JoinRemote(base string, parts ...string) (string, error) {
	joined := path.Clean(path.Join(append([]string{base}, parts...)...))
	if joined != base && !strings.HasPrefix(joined, base+"/") {
		return "", fmt.Errorf("%w: path escapes source base", domain.ErrInvalid)
	}
	return joined, nil
}

// ScanRemote walks a RemoteFS read-only with the same bounds as ScanLocal.
func ScanRemote(ctx context.Context, fs RemoteFS, base, subpath string) ([]Candidate, error) {
	start, err := JoinRemote(base, subpath)
	if err != nil {
		return nil, err
	}
	var out []Candidate
	count := 0
	var walk func(dir, rel string, depth int) error
	walk = func(dir, rel string, depth int) error {
		if depth > MaxScanDepth {
			return nil
		}
		entries, err := fs.ReadDir(ctx, dir)
		if err != nil {
			return fmt.Errorf("cannot list %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.Mode&os.ModeSymlink != 0 {
				continue
			}
			childRel := e.Name
			if rel != "" {
				childRel = rel + "/" + e.Name
			}
			if e.IsDir && isSaveDir(e.Name) {
				continue
			}
			count++
			if count > MaxScanEntries {
				return errScanLimit
			}
			c := Candidate{RelPath: childRel, Name: e.Name, IsDir: e.IsDir, Kind: GuessKind(e.Name, e.IsDir)}
			if !e.IsDir {
				sz := e.Size
				c.SizeBytes = &sz
			}
			out = append(out, c)
			if e.IsDir {
				if err := walk(path.Join(dir, e.Name), childRel, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(start, "", 1); err != nil {
		if errors.Is(err, errScanLimit) {
			return out, fmt.Errorf("scan limit reached (%d entries); narrow the subpath", MaxScanEntries)
		}
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

// ResolveLocal resolves rootAbs/subpath/rel to an absolute path, rejecting
// traversal, symlinks and escapes. Returns the resolved path and Lstat info.
func ResolveLocal(rootAbs, subpath, rel string) (string, os.FileInfo, error) {
	if rel != "" {
		if err := domain.ValidateRelPath(rel); err != nil {
			return "", nil, err
		}
	}
	base := filepath.Join(rootAbs, filepath.FromSlash(subpath))
	target := filepath.Join(base, filepath.FromSlash(rel))
	info, err := os.Lstat(target)
	if err != nil {
		return "", nil, fmt.Errorf("file not found in source: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", nil, errors.New("refusing to serve a symlink")
	}
	// Resolve any symlinked parent components and re-check containment.
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", nil, err
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", nil, err
	}
	if realTarget != realBase && !strings.HasPrefix(realTarget, realBase+string(filepath.Separator)) {
		return "", nil, errors.New("path escapes source location")
	}
	return realTarget, info, nil
}

// BrowseEntry is one entry in a directory listing.
type BrowseEntry struct {
	Name      string `json:"name"`
	IsDir     bool   `json:"is_dir"`
	SizeBytes *int64 `json:"size_bytes,omitempty"`
}

// ListLocal lists one directory inside rootAbs/subpath/rel (rel may be "").
func ListLocal(rootAbs, subpath, rel string) ([]BrowseEntry, error) {
	target, info, err := ResolveLocal(rootAbs, subpath, rel)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("not a directory")
	}
	des, err := os.ReadDir(target)
	if err != nil {
		return nil, err
	}
	var out []BrowseEntry
	for _, d := range des {
		if d.Type()&os.ModeSymlink != 0 {
			continue
		}
		e := BrowseEntry{Name: d.Name(), IsDir: d.IsDir()}
		if !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				sz := fi.Size()
				e.SizeBytes = &sz
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// ListRemote lists one directory inside base/subpath/rel.
func ListRemote(ctx context.Context, fs RemoteFS, base, subpath, rel string) ([]BrowseEntry, error) {
	target, err := JoinRemote(base, subpath, rel)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("cannot list directory: %w", err)
	}
	var out []BrowseEntry
	for _, e := range entries {
		if e.Mode&os.ModeSymlink != 0 {
			continue
		}
		be := BrowseEntry{Name: e.Name, IsDir: e.IsDir}
		if !e.IsDir {
			sz := e.Size
			be.SizeBytes = &sz
		}
		out = append(out, be)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}
