// Package store defines persistence for the catalog. Implementations:
// MemoryStore (demo / tests) and PostgresStore (database/sql + pgx).
// Deleting a game only removes catalog rows; source files are never touched.
package store

import (
	"context"
	"sort"
	"strings"

	"arcade/internal/domain"
)

type Store interface {
	Backups(context.Context, BackupKey) (Archive, error)
	ReplaceBackups(context.Context, BackupKey, string, Archive) (bool, error)
	WebGames(context.Context, string) ([]domain.WebGame, error)
	PutWebGame(context.Context, domain.WebGame, bool) error
	PutPersonal(context.Context, string, string, domain.Personal) error
	Personal(context.Context, string) ([]PersonalGame, error)
	Outcomes(context.Context, string) ([]Outcome, error)
	PutProgress(context.Context, string, string, domain.Progress) error
	GameProgress(context.Context, string, string) (map[string][]domain.Progress, error)
	ArtIndex(context.Context, string) (map[string]map[string]string, error)
	Image(context.Context, string, string) (Image, error)
	SetImage(context.Context, string, string, []byte) error
	CoverGames(ctx context.Context, name string) ([]string, error)
	ListGames(ctx context.Context, query string) ([]domain.Game, error)
	GetGame(ctx context.Context, id string) (domain.GameDetail, error)
	CreateGame(ctx context.Context, g domain.Game) (domain.Game, error)
	UpdateGame(ctx context.Context, g domain.Game) (domain.Game, error)
	DeleteGame(ctx context.Context, id string) error
	AddDistribution(ctx context.Context, d domain.Distribution) (domain.Distribution, error)
	UpdateDistribution(ctx context.Context, d domain.Distribution) (domain.Distribution, error)
	DeleteDistribution(ctx context.Context, id string) error
	AddReport(ctx context.Context, r domain.Report) (domain.Report, error)
	Summary(ctx context.Context) (domain.Summary, error)
	Inventory(ctx context.Context) ([]domain.InventoryRow, error)
	GetSettings(ctx context.Context) (domain.Settings, error)
	UpdateSettings(ctx context.Context, s domain.Settings) (domain.Settings, error)
	ListSources(ctx context.Context) ([]domain.Source, error)
	GetSource(ctx context.Context, id string) (domain.Source, error)
	CreateSource(ctx context.Context, s domain.Source) (domain.Source, error)
	UpdateSource(ctx context.Context, s domain.Source) (domain.Source, error)
	DeleteSource(ctx context.Context, id string) error
	GetDistribution(ctx context.Context, id string) (domain.Distribution, error)
}

func sortGames(gs []domain.Game) {
	sort.SliceStable(gs, func(i, j int) bool {
		ki, kj := domain.SortKey(gs[i].Title), domain.SortKey(gs[j].Title)
		if ki != kj {
			return ki < kj
		}
		return gs[i].Title < gs[j].Title
	})
}

func matchesQuery(g domain.Game, q string) bool {
	if q == "" {
		return true
	}
	hay := strings.ToLower(strings.Join(append([]string{g.Title, g.Developer, g.Publisher, g.Genre}, g.Tags...), " "))
	return strings.Contains(hay, strings.ToLower(q))
}
