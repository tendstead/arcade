package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"

	"arcade/internal/domain"
)

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type MemoryStore struct {
	backups  map[BackupKey]Archive
	webGames map[string]domain.WebGame
	personal map[[2]string]domain.Personal
	progress map[progressKey]domain.Progress
	artwork  map[artKey]Image
	mu       sync.RWMutex
	games    map[string]domain.Game
	dists    map[string]domain.Distribution
	reps     map[string]domain.Report
	sources  map[string]domain.Source
	settings domain.Settings
}

func NewMemory() *MemoryStore {
	return &MemoryStore{games: map[string]domain.Game{}, dists: map[string]domain.Distribution{}, reps: map[string]domain.Report{}, sources: map[string]domain.Source{}, settings: domain.Settings{PreferredPlatforms: []string{domain.OSLinux, domain.OSWindows}, DefaultPlatform: domain.OSLinux}}
}

func (m *MemoryStore) ListGames(_ context.Context, query string) ([]domain.Game, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.Game
	results := make(map[string]string)
	for _, r := range m.reps {
		dist, ok := m.dists[r.DistributionID]
		if !ok || r.Result == domain.ResultUntested {
			continue
		}
		if previous := results[dist.GameID]; previous != "" && previous != r.Result {
			results[dist.GameID] = "mixed"
		} else {
			results[dist.GameID] = r.Result
		}
	}
	for _, g := range m.games {
		if matchesQuery(g, query) {
			g.Compatibility = results[g.ID]
			if g.Compatibility == "" {
				g.Compatibility = domain.ResultUntested
			}
			out = append(out, g)
		}
	}
	sortGames(out)
	if out == nil {
		out = []domain.Game{}
	}
	return out, nil
}

func (m *MemoryStore) detailLocked(id string) (domain.GameDetail, error) {
	g, ok := m.games[id]
	if !ok {
		return domain.GameDetail{}, domain.ErrNotFound
	}
	d := domain.GameDetail{Game: g, Distributions: []domain.Distribution{}, Reports: []domain.Report{}}
	for _, dist := range m.dists {
		if dist.GameID == id {
			d.Distributions = append(d.Distributions, dist)
		}
	}
	sort.Slice(d.Distributions, func(i, j int) bool { return d.Distributions[i].Label < d.Distributions[j].Label })
	for _, r := range m.reps {
		for _, dist := range d.Distributions {
			if r.DistributionID == dist.ID {
				d.Reports = append(d.Reports, r)
			}
		}
	}
	sort.Slice(d.Reports, func(i, j int) bool { return d.Reports[i].TestedOn.After(d.Reports[j].TestedOn) })
	return d, nil
}

func (m *MemoryStore) GetGame(_ context.Context, id string) (domain.GameDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.detailLocked(id)
}

func (m *MemoryStore) CreateGame(_ context.Context, g domain.Game) (domain.Game, error) {
	if err := domain.ValidateGame(&g); err != nil {
		return domain.Game{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	g.ID, g.CreatedAt, g.UpdatedAt = newID(), now, now
	m.games[g.ID] = g
	return g, nil
}

func (m *MemoryStore) UpdateGame(_ context.Context, g domain.Game) (domain.Game, error) {
	if err := domain.ValidateGame(&g); err != nil {
		return domain.Game{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.games[g.ID]
	if !ok {
		return domain.Game{}, domain.ErrNotFound
	}
	g.CreatedAt, g.UpdatedAt = old.CreatedAt, time.Now().UTC()
	m.games[g.ID] = g
	return g, nil
}

func (m *MemoryStore) DeleteGame(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.games[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.games, id)
	for k := range m.personal {
		if k[1] == id {
			delete(m.personal, k)
		}
	}
	for key := range m.artwork {
		if key.game == id {
			delete(m.artwork, key)
		}
	}
	for did, d := range m.dists {
		if d.GameID == id {
			m.clearProgress(did)
			delete(m.dists, did)
		}
	}
	// Reports of removed distributions go too (catalog only).
	for rid, r := range m.reps {
		if _, ok := m.dists[r.DistributionID]; !ok {
			delete(m.reps, rid)
		}
	}
	return nil
}

func (m *MemoryStore) AddDistribution(_ context.Context, d domain.Distribution) (domain.Distribution, error) {
	if err := domain.ValidateDistribution(&d); err != nil {
		return domain.Distribution{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.games[d.GameID]; !ok {
		return domain.Distribution{}, domain.ErrNotFound
	}
	now := time.Now().UTC()
	d.ID, d.CreatedAt, d.UpdatedAt = newID(), now, now
	m.dists[d.ID] = d
	return d, nil
}

func (m *MemoryStore) UpdateDistribution(_ context.Context, d domain.Distribution) (domain.Distribution, error) {
	if err := domain.ValidateDistribution(&d); err != nil {
		return domain.Distribution{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.dists[d.ID]
	if !ok {
		return domain.Distribution{}, domain.ErrNotFound
	}
	d.GameID, d.CreatedAt, d.UpdatedAt = old.GameID, old.CreatedAt, time.Now().UTC()
	m.dists[d.ID] = d
	return d, nil
}

func (m *MemoryStore) DeleteDistribution(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.dists[id]; !ok {
		return domain.ErrNotFound
	}
	m.clearProgress(id)
	delete(m.dists, id)
	for rid, r := range m.reps {
		if r.DistributionID == id {
			delete(m.reps, rid)
		}
	}
	return nil
}

func (m *MemoryStore) AddReport(_ context.Context, r domain.Report) (domain.Report, error) {
	if err := domain.ValidateReport(&r); err != nil {
		return domain.Report{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.dists[r.DistributionID]; !ok {
		return domain.Report{}, domain.ErrNotFound
	}
	r.ID, r.CreatedAt = newID(), time.Now().UTC()
	m.reps[r.ID] = r
	return r, nil
}

func (m *MemoryStore) Summary(_ context.Context) (domain.Summary, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := domain.Summary{Games: len(m.games), Distributions: len(m.dists), ReportCount: len(m.reps)}
	tested := map[string]bool{}
	playable := map[string]bool{}
	for _, r := range m.reps {
		tested[r.DistributionID] = true
		if r.Result == domain.ResultPlayable || r.Result == domain.ResultVerified {
			playable[r.DistributionID] = true
		}
	}
	for _, d := range m.dists {
		if d.SizeBytes == nil {
			s.UnknownSizeCount++
		} else {
			s.KnownSizeBytes += *d.SizeBytes
		}
		if !tested[d.ID] {
			s.UntestedCount++
		}
		if playable[d.ID] {
			s.PlayableCount++
		}
	}
	return s, nil
}

func (m *MemoryStore) Inventory(_ context.Context) ([]domain.InventoryRow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.InventoryRow
	for _, d := range m.dists {
		g, ok := m.games[d.GameID]
		if !ok {
			continue
		}
		var results []string
		count := 0
		for _, r := range m.reps {
			if r.DistributionID == d.ID {
				results = append(results, r.Result)
				count++
			}
		}
		out = append(out, domain.InventoryRow{Distribution: d, GameTitle: g.Title, HasPlayable: domain.HasPlayable(results), Status: domain.Compatibility(results), ReportCount: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GameTitle != out[j].GameTitle {
			return out[i].GameTitle < out[j].GameTitle
		}
		return out[i].Label < out[j].Label
	})
	if out == nil {
		out = []domain.InventoryRow{}
	}
	return out, nil
}

func (m *MemoryStore) GetSettings(_ context.Context) (domain.Settings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings, nil
}

func (m *MemoryStore) UpdateSettings(_ context.Context, s domain.Settings) (domain.Settings, error) {
	if err := domain.ValidateSettings(&s); err != nil {
		return domain.Settings{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings = s
	return s, nil
}

func (m *MemoryStore) ListSources(_ context.Context) ([]domain.Source, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Source, 0, len(m.sources))
	for _, s := range m.sources {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
func (m *MemoryStore) GetSource(_ context.Context, id string) (domain.Source, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sources[id]
	if !ok {
		return domain.Source{}, domain.ErrNotFound
	}
	return s, nil
}
func (m *MemoryStore) CreateSource(_ context.Context, s domain.Source) (domain.Source, error) {
	if err := domain.ValidateSource(&s); err != nil {
		return domain.Source{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	s.ID, s.CreatedAt, s.UpdatedAt = newID(), now, now
	m.sources[s.ID] = s
	return s, nil
}
func (m *MemoryStore) UpdateSource(_ context.Context, s domain.Source) (domain.Source, error) {
	if err := domain.ValidateSource(&s); err != nil {
		return domain.Source{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.sources[s.ID]
	if !ok {
		return domain.Source{}, domain.ErrNotFound
	}
	s.CreatedAt, s.UpdatedAt = old.CreatedAt, time.Now().UTC()
	m.sources[s.ID] = s
	return s, nil
}
func (m *MemoryStore) DeleteSource(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sources[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.sources, id) // catalog rows only; distributions keep their rel_path
	return nil
}
func (m *MemoryStore) GetDistribution(_ context.Context, id string) (domain.Distribution, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.dists[id]
	if !ok {
		return domain.Distribution{}, domain.ErrNotFound
	}
	return d, nil
}

var _ Store = (*MemoryStore)(nil)

func (m *MemoryStore) CoverGames(_ context.Context, name string) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var ids []string
	for _, g := range m.games {
		if g.CoverURL == name {
			ids = append(ids, g.ID)
		}
	}
	return ids, nil
}
