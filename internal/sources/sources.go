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
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"arcade/internal/domain"
	"golang.org/x/crypto/ssh"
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
	Managed        bool   `json:"managed"`
	PublicKey      string `json:"public_key,omitempty"`
	Fingerprint    string `json:"fingerprint,omitempty"`
	signer         ssh.Signer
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
	Managed  *Vault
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
	if c.Managed != nil {
		if p, ok := c.Managed.get(id); ok {
			return p, true
		}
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
	PartialBytes      *int64 `json:"partial_bytes,omitempty"`
	Mtime             int64  `json:"-"`
	RelPath           string `json:"rel_path"`
	Name              string `json:"name"`
	IsDir             bool   `json:"is_dir"`
	Kind              string `json:"kind"`
	SizeBytes         *int64 `json:"size_bytes,omitempty"`
	AlreadyAssociated bool   `json:"already_associated,omitempty"`
}

// Entry is a remote (SFTP) directory entry.
type Entry struct {
	Mtime int64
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
	root, err := sourceRoot(rootAbs, subpath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var out []Candidate
	count := 0
	err = fs.WalkDir(root.FS(), ".", func(relSlash string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if relSlash == "." {
			return nil
		}
		depth := strings.Count(relSlash, "/") + 1
		if depth > MaxScanDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return nil
		}
		if d.IsDir() && isSaveDir(d.Name()) {
			return filepath.SkipDir
		}
		count++
		if count > MaxScanEntries {
			return ErrScanLimit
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
	if errors.Is(err, ErrScanLimit) {
		return out, ErrScanLimit
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

var ErrScanLimit = errors.New("scan limit")

// JoinRemote joins base + parts with path.Clean and verifies containment.
func JoinRemote(base string, parts ...string) (string, error) {
	for _, p := range parts {
		if p != "" && domain.ValidateRelPath(p) != nil {
			return "", domain.ErrInvalid
		}
	}
	base = path.Clean(base)
	joined := path.Clean(path.Join(append([]string{base}, parts...)...))
	if base != "/" && joined != base && !strings.HasPrefix(joined, base+"/") {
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
			if path.Base(e.Name) != e.Name || domain.ValidateRelPath(e.Name) != nil || (!e.IsDir && !e.Mode.IsRegular()) || e.Mode&os.ModeSymlink != 0 {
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
				return ErrScanLimit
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
		if errors.Is(err, ErrScanLimit) {
			return out, ErrScanLimit
		}
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

// Keep the opened source directory as the boundary for all later I/O.
func sourceRoot(base, sub string) (*os.Root, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	if sub == "" {
		return root, nil
	}
	defer root.Close()
	info, err := localInfo(root, sub)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("source must be a directory")
	}
	return root.OpenRoot(sub)
}
func localInfo(root *os.Root, rel string) (os.FileInfo, error) {
	if rel == "" {
		return root.Stat(".")
	}
	if err := domain.ValidateRelPath(rel); err != nil {
		return nil, err
	}
	var info os.FileInfo
	var err error
	name := ""
	for _, part := range strings.Split(rel, "/") {
		name = filepath.Join(name, part)
		info, err = root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil, errors.New("unsupported file type")
		}
	}
	return info, nil
}
func ResolveLocal(base, sub, rel string) (string, os.FileInfo, error) {
	root, err := sourceRoot(base, sub)
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	info, err := localInfo(root, rel)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(base, sub, rel), info, nil
}
func OpenLocal(base, sub, rel string) (*os.File, error) {
	root, err := sourceRoot(base, sub)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := localInfo(root, rel)
	if err != nil {
		return nil, err
	}
	if rel == "" {
		rel = "."
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		f.Close()
		return nil, errors.New("source changed")
	}
	return f, nil
}

// BrowseEntry is one entry in a directory listing.
type BrowseEntry struct {
	Name      string `json:"name"`
	IsDir     bool   `json:"is_dir"`
	SizeBytes *int64 `json:"size_bytes,omitempty"`
}

// ListLocal lists one directory inside rootAbs/subpath/rel (rel may be "").
func ListLocal(rootAbs, subpath, rel string) ([]BrowseEntry, error) {
	dir, err := OpenLocal(rootAbs, subpath, rel)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	des, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var out []BrowseEntry
	for _, d := range des {
		if !d.IsDir() && !d.Type().IsRegular() {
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
		if path.Base(e.Name) != e.Name || domain.ValidateRelPath(e.Name) != nil || (!e.IsDir && !e.Mode.IsRegular()) || e.Mode&os.ModeSymlink != 0 {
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
