package sources

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanLocalSkipsSymlinksAndSaves(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "Game/setup.exe"), "x")
	writeFile(t, filepath.Join(root, "Game/disc.iso"), "y")
	writeFile(t, filepath.Join(root, "Game/saves/save1.dat"), "secret")
	writeFile(t, filepath.Join(root, "notes.txt"), "n")
	_ = os.Symlink(filepath.Join(root, "Game"), filepath.Join(root, "linkdir"))
	_ = os.Symlink(filepath.Join(root, "Game", "setup.exe"), filepath.Join(root, "link.exe"))
	cands, err := ScanLocal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, c := range cands {
		paths = append(paths, c.RelPath)
	}
	joined := strings.Join(paths, ",")
	for _, want := range []string{"Game/setup.exe", "Game/disc.iso", "notes.txt"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %v", want, paths)
		}
	}
	for _, bad := range []string{"saves", "linkdir", "link.exe"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("unsafe entry %s scanned: %v", bad, paths)
		}
	}
	if GuessKind("a.iso", false) != "image" || GuessKind("dir", true) != "directory" {
		t.Fatal("kind guessing wrong")
	}
}

func TestResolveLocalRejectsTraversalAndSymlink(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "hi")
	if _, _, err := ResolveLocal(root, "", "../a.txt"); err == nil {
		t.Fatal("traversal accepted")
	}
	_ = os.Symlink(filepath.Join(root, "a.txt"), filepath.Join(root, "evil.txt"))
	if _, _, err := ResolveLocal(root, "", "evil.txt"); err == nil {
		t.Fatal("symlink accepted")
	}
	if _, _, err := ResolveLocal(root, "", "a.txt"); err != nil {
		t.Fatal(err)
	}
}

func TestJoinRemoteContainment(t *testing.T) {
	if _, err := JoinRemote("/base", "../escape"); err == nil {
		t.Fatal("remote traversal accepted")
	}
	got, err := JoinRemote("/base", "sub", "f.exe")
	if err != nil || got != "/base/sub/f.exe" {
		t.Fatalf("got %q %v", got, err)
	}
}

type fakeFS struct {
	dirs  map[string][]Entry
	files map[string]string
}

func (f *fakeFS) ReadDir(_ context.Context, p string) ([]Entry, error) {
	if d, ok := f.dirs[p]; ok {
		return d, nil
	}
	return nil, os.ErrNotExist
}
func (f *fakeFS) Stat(_ context.Context, p string) (Entry, error) {
	if c, ok := f.files[p]; ok {
		return Entry{Name: filepath.Base(p), Size: int64(len(c))}, nil
	}
	if _, ok := f.dirs[p]; ok {
		return Entry{Name: filepath.Base(p), IsDir: true}, nil
	}
	return Entry{}, os.ErrNotExist
}
func (f *fakeFS) Open(_ context.Context, p string) (io.ReadCloser, error) {
	c, ok := f.files[p]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(strings.NewReader(c)), nil
}

func TestScanRemoteFake(t *testing.T) {
	fs := &fakeFS{
		dirs: map[string][]Entry{
			"/base":      {{Name: "Game", IsDir: true}, {Name: "saves", IsDir: true}, {Name: "link", Mode: os.ModeSymlink}},
			"/base/Game": {{Name: "setup.exe", Size: 3}, {Name: "disc.iso", Size: 4}},
		},
		files: map[string]string{"/base/Game/setup.exe": "abc"},
	}
	cands, err := ScanRemote(context.Background(), fs, "/base", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 3 {
		t.Fatalf("want 3 candidates (dir + 2 files), got %+v", cands)
	}
	rc, err := fs.Open(context.Background(), "/base/Game/setup.exe")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	if string(b) != "abc" {
		t.Fatalf("download content %q", b)
	}
}

func TestParseRootsRequiresAbsoluteExisting(t *testing.T) {
	if _, err := ParseRoots("relative/path"); err == nil {
		t.Fatal("relative root accepted")
	}
	if _, err := ParseRoots("/definitely/not/here-xyz"); err == nil {
		t.Fatal("missing root accepted")
	}
	roots, err := ParseRoots(t.TempDir())
	if err != nil || len(roots) != 1 {
		t.Fatalf("roots %+v %v", roots, err)
	}
}
