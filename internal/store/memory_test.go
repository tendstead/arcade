package store

import (
	"context"
	"testing"

	"arcade/internal/domain"
)

func TestMemoryCRUDAndSummary(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	g, err := s.CreateGame(ctx, domain.Game{Title: "The Test Game", Year: intPtr(1999)})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.AddDistribution(ctx, domain.Distribution{GameID: g.ID, Label: "Installer", Kind: domain.KindInstaller, RelPath: "Library/Test/setup.exe", SizeBytes: int64Ptr(100)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddDistribution(ctx, domain.Distribution{GameID: g.ID, Label: "Bad", Kind: domain.KindArchive, RelPath: "../escape"}); err == nil {
		t.Fatal("unsafe path accepted")
	}
	if _, err := s.AddReport(ctx, domain.Report{DistributionID: d.ID, Platform: domain.PlatformWine, Result: domain.ResultPlayable}); err != nil {
		t.Fatal(err)
	}
	detail, err := s.GetGame(ctx, g.ID)
	if err != nil || len(detail.Distributions) != 1 || len(detail.Reports) != 1 {
		t.Fatalf("detail: %+v %v", detail, err)
	}
	sum, _ := s.Summary(ctx)
	if sum.Games != 1 || sum.KnownSizeBytes != 100 || sum.UntestedCount != 0 || sum.PlayableCount != 1 {
		t.Fatalf("summary %+v", sum)
	}
	// Deleting catalog entry must not error on missing files (none exist).
	if err := s.DeleteGame(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetGame(ctx, g.ID); err != domain.ErrNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }

func TestInventoryAndSettings(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	g, _ := s.CreateGame(ctx, domain.Game{Title: "Inv Game"})
	d, _ := s.AddDistribution(ctx, domain.Distribution{GameID: g.ID, Label: "Copy", Kind: domain.KindArchive, RelPath: "x/y.zip", Links: []domain.GuideLink{{Label: "Guide", URL: "https://example.test/g"}}})
	rows, err := s.Inventory(ctx)
	if err != nil || len(rows) != 1 || rows[0].GameTitle != "Inv Game" || rows[0].Status != domain.ResultUntested {
		t.Fatalf("inventory %+v %v", rows, err)
	}
	if _, err := s.AddDistribution(ctx, domain.Distribution{GameID: g.ID, Label: "Bad", Kind: domain.KindArchive, RelPath: "x/z.zip", Links: []domain.GuideLink{{Label: "x", URL: "javascript:alert(1)"}}}); err == nil {
		t.Fatal("unsafe link accepted")
	}
	if _, err := s.UpdateSettings(ctx, domain.Settings{PreferredPlatforms: []string{"android"}, DefaultPlatform: "android"}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetSettings(ctx)
	if got.DefaultPlatform != "android" {
		t.Fatalf("settings %+v", got)
	}
	_ = d
}
