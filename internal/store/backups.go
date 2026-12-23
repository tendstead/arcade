package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type BackupKey struct{ Account, Game, Build string }
type Backup struct {
	ID      string    `json:"id"`
	Device  string    `json:"device"`
	Created time.Time `json:"created_at"`
	Size    int       `json:"size"`
	Data    string    `json:"data,omitempty"`
}
type Archive struct {
	Revision string   `json:"revision"`
	Items    []Backup `json:"items"`
}

func (m *MemoryStore) Backups(_ context.Context, k BackupKey) (Archive, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a := m.backups[k]
	a.Items = slices.Clone(a.Items)
	return a, nil
}
func (m *MemoryStore) ReplaceBackups(_ context.Context, k BackupKey, expected string, a Archive) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.webGames[k.Game]; !ok || m.backups[k].Revision != expected {
		return false, nil
	}
	if m.backups == nil {
		m.backups = map[BackupKey]Archive{}
	}
	a.Items = slices.Clone(a.Items)
	m.backups[k] = a
	return true, nil
}
func (p *PostgresStore) Backups(ctx context.Context, k BackupKey) (Archive, error) {
	var a Archive
	var raw []byte
	err := p.db.QueryRowContext(ctx, "SELECT revision,items FROM save_backups WHERE account_id=$1 AND game_id=$2 AND build_id=$3", k.Account, k.Game, k.Build).Scan(&a.Revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil
	}
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(raw, &a.Items)
	return a, err
}

// Keep a revision even for an emptied archive so stale first writes cannot succeed.
func (p *PostgresStore) ReplaceBackups(ctx context.Context, k BackupKey, expected string, a Archive) (bool, error) {
	raw, err := json.Marshal(a.Items)
	if err != nil {
		return false, err
	}
	var res sql.Result
	if expected == "" {
		res, err = p.db.ExecContext(ctx, "INSERT INTO save_backups(account_id,game_id,build_id,revision,items) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", k.Account, k.Game, k.Build, a.Revision, raw)
	} else {
		res, err = p.db.ExecContext(ctx, "UPDATE save_backups SET revision=$4,items=$5 WHERE account_id=$1 AND game_id=$2 AND build_id=$3 AND revision=$6", k.Account, k.Game, k.Build, a.Revision, raw, expected)
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
