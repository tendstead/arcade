package httpapi

import (
	"arcade/internal/domain"
	"testing"
)

func TestStorageCountsPathsNotLinks(t *testing.T) {
	size := int64(100)
	folder := int64(150)
	row := func(game, source, rel string, n *int64) domain.InventoryRow {
		return domain.InventoryRow{Distribution: domain.Distribution{GameID: game, SourceID: source, RelPath: rel, Kind: "archive", Sample: "sample", SizeBytes: n}}
	}
	dir := row("a", "base", "dir", &folder)
	dir.Kind = "directory"
	rows := []domain.InventoryRow{dir, row("a", "alias", "file", &size), row("a", "base", "dir/file", &size), row("a", "base", "copy", &size), row("hidden", "base", "private", &size), row("a", "base", "partial", nil)}
	roots := map[string]domain.Source{"base": {RootID: "one", Enabled: true}, "alias": {RootID: "one", Subpath: "dir", Enabled: true}}
	s := statistics{Availability: map[string]int{}, Kinds: map[string]int{}}
	s.storage(rows, roots, map[string]bool{"a": true})
	if s.Unique != 250 || s.Logical != 450 || s.Resources != 4 || s.Editions != 5 || s.Unknown != 1 || s.Duplicates != 1 {
		t.Fatalf("storage totals %+v", s)
	}
}
