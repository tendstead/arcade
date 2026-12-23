package sources

import (
	"context"
	"errors"
	"os"
	"path"
	"sort"
	"strings"

	"arcade/internal/domain"
)

// Location reuses one read-only connection for one request. A continuation
// never holds a file descriptor or SSH connection between browser requests.
type Location struct {
	ctx       context.Context
	base, sub string
	remote    *SFTPFS
}

func (c *Config) Location(ctx context.Context, s domain.Source) (*Location, error) {
	if !s.Enabled {
		return nil, errors.New("source disabled")
	}
	if s.Kind == domain.SourceLocal {
		root, ok := c.Root(s.RootID)
		if !ok {
			return nil, errors.New("unknown root")
		}
		return &Location{ctx: ctx, base: root.Path, sub: s.Subpath}, nil
	}
	p, ok := c.Profile(s.ProfileID)
	if !ok {
		return nil, errors.New("unknown profile")
	}
	fs, err := ConnectSFTP(ctx, p)
	if err != nil {
		return nil, err
	}
	return &Location{ctx: ctx, base: p.BasePath, sub: s.Subpath, remote: fs}, nil
}
func (l *Location) Close() {
	if l.remote != nil {
		l.remote.Close()
	}
}

func (l *Location) stat(rel string) (Entry, error) {
	if err := l.ctx.Err(); err != nil {
		return Entry{}, err
	}
	if l.remote != nil {
		target, err := JoinRemote(l.base, l.sub, rel)
		if err != nil {
			return Entry{}, err
		}
		return l.remote.Stat(l.ctx, target)
	}
	_, fi, err := ResolveLocal(l.base, l.sub, rel)
	if err != nil {
		return Entry{}, err
	}
	return Entry{Name: fi.Name(), Size: fi.Size(), Mode: fi.Mode(), IsDir: fi.IsDir(), Mtime: fi.ModTime().UnixNano()}, nil
}
func (l *Location) list(rel string) ([]Entry, error) {
	if l.remote != nil {
		target, err := JoinRemote(l.base, l.sub, rel)
		if err != nil {
			return nil, err
		}
		return l.remote.ReadDir(l.ctx, target)
	}
	dir, err := OpenLocal(l.base, l.sub, rel)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	files, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(files))
	for _, f := range files {
		if err := l.ctx.Err(); err != nil {
			return nil, err
		}
		info, err := f.Info()
		if err != nil {
			return nil, err
		}
		entries = append(entries, Entry{Name: f.Name(), Size: info.Size(), Mode: info.Mode(), IsDir: f.IsDir(), Mtime: info.ModTime().UnixNano()})
	}
	return entries, nil
}
func (l *Location) open(rel string) (sampleFile, error) {
	if l.remote == nil {
		return OpenLocal(l.base, l.sub, rel)
	}
	target, err := JoinRemote(l.base, l.sub, rel)
	if err != nil {
		return nil, err
	}
	return l.remote.openFile(l.ctx, target)
}

var ErrChanged = errors.New("file changed while sampling")

func (l *Location) Inspect(rel string) (Candidate, string, error) {
	if domain.ValidateRelPath(rel) != nil {
		return Candidate{}, "", domain.ErrInvalid
	}
	for _, part := range strings.Split(rel, "/") {
		if isSaveDir(part) {
			return Candidate{}, "", domain.ErrInvalid
		}
	}
	e, err := l.stat(rel)
	if err != nil {
		return Candidate{}, "", err
	}
	c := Candidate{Name: path.Base(rel), RelPath: rel, Kind: GuessKind(rel, e.IsDir), IsDir: e.IsDir, Mtime: e.Mtime}
	if e.IsDir {
		walk := NewWalk(rel)
		_, _, err := walk.Page(l, MaxScanEntries)
		c.SizeBytes, c.PartialBytes = walk.size()
		return c, "", err
	}
	if e.Size < 0 {
		return Candidate{}, "", domain.ErrInvalid
	}
	f, err := l.open(rel)
	if err != nil {
		return Candidate{}, "", err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return Candidate{}, "", err
	}
	sig, err := sample(f, e.Size)
	if err != nil {
		return Candidate{}, "", err
	}
	after, err := f.Stat()
	if err != nil {
		return Candidate{}, "", err
	}
	now, err := l.stat(rel)
	if err != nil {
		return Candidate{}, "", err
	}
	if before.Size() != e.Size || before.ModTime().UnixNano() != e.Mtime || after.Size() != e.Size || after.ModTime().UnixNano() != e.Mtime || now != e {
		return Candidate{}, "", ErrChanged
	}
	if l.remote == nil {
		_, current, err := ResolveLocal(l.base, l.sub, rel)
		if err != nil || !os.SameFile(before, current) {
			return Candidate{}, "", ErrChanged
		}
	}
	c.SizeBytes = &e.Size
	return c, sig, nil
}

type folder struct {
	rel     string
	entries []Entry
	loaded  bool
	total   int64
	partial bool
	mtime   int64
}

// Paged scans retain a bounded stack while accommodating nested installed assets.
const maxReviewDepth = 12

// Walk emits a directory only after its descendants. The stack accumulates
// sizes across pages without rereading already enumerated directories.
type Walk struct {
	stack   []folder
	shallow bool
}

// NewTopLevelWalk lists immediate children without opening directories or estimating their size.
func NewTopLevelWalk() *Walk { w := NewWalk(""); w.shallow = true; return w }

func NewWalk(rel string) *Walk { return &Walk{stack: []folder{{rel: rel}}} }
func (w *Walk) size() (*int64, *int64) {
	var sum int64
	for _, f := range w.stack {
		sum += f.total
	}
	if len(w.stack) > 1 || w.stack[0].partial || len(w.stack[0].entries) > 0 {
		return nil, &sum
	}
	return &sum, nil
}
func (w *Walk) Page(l *Location, limit int) ([]Candidate, bool, error) {
	out := []Candidate{}
	for work := 0; work < limit; work++ {
		if err := l.ctx.Err(); err != nil {
			return nil, false, err
		}
		top := len(w.stack) - 1
		f := &w.stack[top]
		if !f.loaded {
			entries, err := l.list(f.rel)
			if err != nil {
				if top == 0 || !errors.Is(err, os.ErrPermission) {
					return nil, false, err
				}
				f.partial = true
			}
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
			f.entries = entries
			f.loaded = true
		}
		if len(f.entries) == 0 {
			if top == 0 {
				return out, true, nil
			}
			size := f.total
			c := Candidate{Name: path.Base(f.rel), RelPath: f.rel, Kind: domain.KindDirectory, IsDir: true, Mtime: f.mtime}
			if f.partial {
				c.PartialBytes = &size
			} else {
				c.SizeBytes = &size
			}
			out = append(out, c)
			parent := &w.stack[top-1]
			parent.total += size
			parent.partial = parent.partial || f.partial
			w.stack = w.stack[:top]
			continue
		}
		e := f.entries[0]
		f.entries = f.entries[1:]
		if path.Base(e.Name) != e.Name || domain.ValidateRelPath(e.Name) != nil || e.Mode&os.ModeSymlink != 0 || (!e.IsDir && !e.Mode.IsRegular()) || e.Size < 0 || isSaveDir(e.Name) {
			f.partial = true
			continue
		}
		rel := path.Join(f.rel, e.Name)
		if e.IsDir {
			if w.shallow {
				out = append(out, Candidate{Name: e.Name, RelPath: rel, Kind: domain.KindDirectory, IsDir: true, Mtime: e.Mtime})
				continue
			}
			depthLimit := top+1 >= maxReviewDepth
			w.stack = append(w.stack, folder{rel: rel, mtime: e.Mtime, loaded: depthLimit, partial: depthLimit})
			continue
		}
		size := e.Size
		f.total += size
		out = append(out, Candidate{Name: e.Name, RelPath: rel, SizeBytes: &size, Mtime: e.Mtime, Kind: GuessKind(e.Name, false)})
	}
	return out, len(w.stack) == 1 && len(w.stack[0].entries) == 0, nil
}

// Absence requires a live source root, even if a nested path is gone.
func (l *Location) Absence(rel string) (string, error) {
	_, err := l.stat(rel)
	if errors.Is(err, os.ErrNotExist) {
		if _, err = l.stat(""); err != nil {
			return "", err
		}
		return "missing", nil
	}
	if err != nil {
		return "", err
	}
	return "unknown", nil
}

// Download opens a seekable read-only handle and samples that same handle.
// Reject personal save directories even for a hand-crafted member URL.
func (l *Location) Download(rel string) (sampleFile, os.FileInfo, string, error) {
	if domain.ValidateRelPath(rel) != nil {
		return nil, nil, "", domain.ErrInvalid
	}
	for _, part := range strings.Split(rel, "/") {
		if isSaveDir(part) {
			return nil, nil, "", domain.ErrInvalid
		}
	}
	e, err := l.stat(rel)
	if err != nil || !e.Mode.IsRegular() {
		return nil, nil, "", domain.ErrNotFound
	}
	f, err := l.open(rel)
	if err != nil {
		return nil, nil, "", err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != e.Size || info.ModTime().UnixNano() != e.Mtime {
		f.Close()
		return nil, nil, "", ErrChanged
	}
	sig, err := sample(f, info.Size())
	if err != nil {
		f.Close()
		return nil, nil, "", err
	}
	return f, info, sig, nil
}
