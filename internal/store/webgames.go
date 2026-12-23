package store

import (
	"arcade/internal/domain"
	"context"
	"encoding/json"
)

func (m *MemoryStore) WebGames(_ context.Context, id string) ([]domain.WebGame, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.WebGame
	for _, g := range m.webGames {
		if id == "" || id == g.ID {
			out = append(out, g)
		}
	}
	return out, nil
}
func (m *MemoryStore) PutWebGame(_ context.Context, g domain.WebGame, remove bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.webGames == nil {
		m.webGames = map[string]domain.WebGame{}
	}
	if remove {
		delete(m.webGames, g.ID)
		for k := range m.backups {
			if k.Game == g.ID {
				delete(m.backups, k)
			}
		}
	} else {
		m.webGames[g.ID] = g
	}
	return nil
}
func (p *PostgresStore) WebGames(ctx context.Context, id string) ([]domain.WebGame, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT entry FROM web_games WHERE $1='' OR id=$1", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WebGame
	for rows.Next() {
		var raw []byte
		var g domain.WebGame
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
func (p *PostgresStore) PutWebGame(ctx context.Context, g domain.WebGame, remove bool) error {
	if remove {
		_, err := p.db.ExecContext(ctx, "DELETE FROM web_games WHERE id=$1", g.ID)
		return err
	}
	raw, err := json.Marshal(g)
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, "INSERT INTO web_games(id,entry) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET entry=excluded.entry", g.ID, raw)
	return err
}
