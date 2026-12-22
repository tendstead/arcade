package domain

import "testing"

func TestValidateRelPath(t *testing.T) {
	for _, ok := range []string{"Library/Game/setup.exe", "a/b/c.iso", "file.zip"} {
		if err := ValidateRelPath(ok); err != nil {
			t.Errorf("%q should be valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "/abs/x", "../x", "a/../b", `a\b`, "C:/x", "a//b", "./x", "a/"} {
		if err := ValidateRelPath(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestSortKeyIgnoresArticles(t *testing.T) {
	if SortKey("The Elder Scrolls") != "elder scrolls" {
		t.Fatalf("got %q", SortKey("The Elder Scrolls"))
	}
}

func TestValidateGameAndDistribution(t *testing.T) {
	if err := ValidateGame(&Game{Title: "  "}); err == nil {
		t.Fatal("empty title accepted")
	}
	d := Distribution{Label: "x", Kind: "bogus", RelPath: "a/b"}
	if err := ValidateDistribution(&d); err == nil {
		t.Fatal("bad kind accepted")
	}
	d.Kind = KindArchive
	if err := ValidateDistribution(&d); err != nil {
		t.Fatal(err)
	}
}

func TestGuideLinkValidation(t *testing.T) {
	d := Distribution{Label: "x", Kind: KindInstaller, RelPath: "a/b.exe", Links: []GuideLink{{Label: "Manual", URL: "https://example.test/manual"}}}
	if err := ValidateDistribution(&d); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"javascript:alert(1)", "ftp://x/y", "https://user:pass@example.test/", "/relative", "example.test"} {
		d.Links = []GuideLink{{Label: "x", URL: bad}}
		if err := ValidateDistribution(&d); err == nil {
			t.Fatalf("accepted unsafe link %q", bad)
		}
	}
}
func TestSettingsValidation(t *testing.T) {
	s := Settings{PreferredPlatforms: []string{"linux", "linux", "web"}, DefaultPlatform: "web"}
	if err := ValidateSettings(&s); err != nil {
		t.Fatal(err)
	}
	if len(s.PreferredPlatforms) != 2 {
		t.Fatalf("dedupe failed: %+v", s)
	}
	if err := ValidateSettings(&Settings{PreferredPlatforms: []string{"dos"}}); err == nil {
		t.Fatal("accepted unknown platform")
	}
}
func TestBestStatus(t *testing.T) {
	if BestStatus(nil) != ResultUntested || BestStatus([]string{"failed", "playable"}) != ResultPlayable {
		t.Fatal("best status wrong")
	}
}

func TestCoverURLAndRatingValidation(t *testing.T) {
	for _, ok := range []string{"/art/empire.svg", "/art/alpine-1.svg"} {
		if err := ValidateCoverURL(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"https://example.test/x.svg", "/art/../x.svg", "/art/x.png", "/art/sub/x.svg", "art/x.svg", "/art/.svg", "/art/x.svg?y=1"} {
		if err := ValidateCoverURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	r := 11.0
	if err := ValidateGame(&Game{Title: "X", Rating: &r}); err == nil {
		t.Fatal("rating >10 accepted")
	}
	if err := ValidateSettings(&Settings{MetadataProvider: "local"}); err == nil {
		t.Fatal("local provider accepted")
	}
	if err := ValidateSettings(&Settings{WebGamesEnabled: false}); err != nil {
		t.Fatal(err)
	}
}
