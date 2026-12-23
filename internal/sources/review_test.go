package sources

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type counter struct {
	*bytes.Reader
	read, calls int
}

func (c *counter) ReadAt(p []byte, off int64) (int, error) {
	c.calls++
	n, err := c.Reader.ReadAt(p, off)
	c.read += n
	return n, err
}
func TestBoundedSamples(t *testing.T) {
	for _, n := range []int{1, 65536, 65537, 320 << 10, 321 << 10, 2 << 20} {
		b := make([]byte, n)
		r := &counter{Reader: bytes.NewReader(b)}
		sig, err := sample(r, int64(n))
		if err != nil || sig == "" || r.calls > 5 || r.read != min(n, 320<<10) || n <= 320<<10 && r.calls != 1 {
			t.Fatalf("%d: %v %d %d", n, err, r.calls, r.read)
		}
		b[n-1] = 1
		different, err := sample(bytes.NewReader(b), int64(n))
		if err != nil || sig == different {
			t.Fatal("tail not covered")
		}
	}
}
func TestPagedReview(t *testing.T) {
	dir := t.TempDir()
	loc := &Location{ctx: t.Context(), base: dir}
	for i := range MaxScanEntries + 1 {
		writeFile(t, filepath.Join(dir, "Game", fmt.Sprintf("%05d.bin", i)), "x")
	}
	walk := NewWalk("")
	seen := map[string]bool{}
	for page := 0; ; page++ {
		items, done, err := walk.Page(loc, 200)
		if err != nil || len(items) > 200 || page > 12 {
			t.Fatalf("page %d: %v", page, err)
		}
		for _, item := range items {
			if seen[item.RelPath] {
				t.Fatal("repeated path")
			}
			seen[item.RelPath] = true
			if item.IsDir && (item.SizeBytes == nil || *item.SizeBytes != MaxScanEntries+1) {
				t.Fatal("missing recursive total")
			}
		}
		if done {
			break
		}
	}
	if len(seen) != MaxScanEntries+2 {
		t.Fatal(len(seen))
	}
	folder, _, err := loc.Inspect("Game")
	if err != nil || folder.SizeBytes != nil || folder.PartialBytes == nil || *folder.PartialBytes != MaxScanEntries {
		t.Fatal("partial folder size", err)
	}
	if err = os.Symlink(dir, filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	if _, _, err = loc.Inspect("other/Game"); err == nil {
		t.Fatal("followed symlink")
	}
}
