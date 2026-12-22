package main

import (
	"context"
	"testing"

	"arcade/internal/domain"
	"arcade/internal/store"
)

func TestSeedHasEightGamesWithInternalArtAndDistributions(t *testing.T) {
	st := store.NewMemory()
	if err := seed(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	games, err := st.ListGames(context.Background(), "")
	if err != nil || len(games) != 8 {
		t.Fatalf("games %d err %v", len(games), err)
	}
	want := map[string]string{
		"Empire Earth": "/art/empire.svg", "Civilization II": "/art/civ.svg",
		"Alpine Signal": "/art/alpine.svg", "Orbital Drift": "/art/orbit.svg",
		"Neon Circuit": "/art/neon.svg", "Tidal Depths": "/art/ocean.svg",
		"Pine Hollow": "/art/pine.svg", "Dune Relay": "/art/dune.svg",
	}
	for _, g := range games {
		if want[g.Title] != g.CoverURL {
			t.Errorf("%s cover %q want %q", g.Title, g.CoverURL, want[g.Title])
		}
		d, err := st.GetGame(context.Background(), g.ID)
		if err != nil || len(d.Distributions) == 0 {
			t.Errorf("%s distributions %v err %v", g.Title, d.Distributions, err)
		}
	}
}

func TestLibraryShowsConflictingResultsAcrossCopies(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	if err := seed(ctx, st); err != nil {
		t.Fatal(err)
	}
	games, err := st.ListGames(ctx, "Empire Earth")
	if err != nil || len(games) != 1 || games[0].Compatibility != "playable" {
		t.Fatalf("first result: %v, %v", games, err)
	}
	detail, err := st.GetGame(ctx, games[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range detail.Distributions {
		if d.Kind == domain.KindImage {
			if _, err := st.AddReport(ctx, domain.Report{DistributionID: d.ID, Platform: domain.PlatformWindows, Result: domain.ResultFailed}); err != nil {
				t.Fatal(err)
			}
		}
	}
	games, err = st.ListGames(ctx, "Empire Earth")
	if err != nil || len(games) != 1 || games[0].Compatibility != "mixed" {
		t.Fatalf("mixed results: %v, %v", games, err)
	}
}
