package store

import (
	"arcade/internal/domain"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

type Image struct {
	Revision string
	Content  []byte
}
type artKey struct{ game, slot string }
type progressKey struct{ account, dist, method string }

func (m *MemoryStore) clearProgress(dist string) {
	for k := range m.progress {
		if k.dist == dist {
			delete(m.progress, k)
		}
	}
}
func (m *MemoryStore) PutProgress(_ context.Context, account, dist string, p domain.Progress) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.progress == nil {
		m.progress = map[progressKey]domain.Progress{}
	}
	p.Done = slices.Clone(p.Done)
	m.progress[progressKey{account, dist, p.MethodID}] = p
	return nil
}
func (m *MemoryStore) GameProgress(_ context.Context, account, game string) (map[string][]domain.Progress, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[string][]domain.Progress{}
	for k, p := range m.progress {
		if k.account == account && m.dists[k.dist].GameID == game {
			out[k.dist] = append(out[k.dist], p)
		}
	}
	return out, nil
}
func (p *PostgresStore) PutProgress(ctx context.Context, account, dist string, v domain.Progress) error {
	data, err := json.Marshal(v.Done)
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, `INSERT INTO guide_progress(account_id,distribution_id,method_id,revision,done)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT(account_id,distribution_id,method_id)
 DO UPDATE SET revision=EXCLUDED.revision, done=EXCLUDED.done`, account, dist, v.MethodID, v.Revision, data)
	return err
}
func (p *PostgresStore) GameProgress(ctx context.Context, account, game string) (map[string][]domain.Progress, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT distribution_id,method_id,revision,done FROM guide_progress
 JOIN distributions ON distributions.id=distribution_id WHERE game_id=$1 AND account_id=$2`, game, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]domain.Progress{}
	for rows.Next() {
		var dist string
		var v domain.Progress
		var data []byte
		if err := rows.Scan(&dist, &v.MethodID, &v.Revision, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &v.Done); err != nil {
			return nil, err
		}
		out[dist] = append(out[dist], v)
	}
	return out, rows.Err()
}
func (m *MemoryStore) SetImage(_ context.Context, game, slot string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.games[game]; !ok {
		return domain.ErrNotFound
	}
	if m.artwork == nil {
		m.artwork = map[artKey]Image{}
	}
	k := artKey{game, slot}
	if data == nil {
		delete(m.artwork, k)
	} else {
		m.artwork[k] = Image{newID(), data}
	}
	return nil
}
func (m *MemoryStore) Image(_ context.Context, game, slot string) (Image, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	img, ok := m.artwork[artKey{game, slot}]
	if !ok {
		return Image{}, domain.ErrNotFound
	}
	return img, nil
}
func indexImage(out map[string]map[string]string, id, slot, rev string) {
	if out[id] == nil {
		out[id] = map[string]string{}
	}
	out[id][slot] = "/api/games/" + id + "/artwork/" + slot + "?v=" + rev
}
func (m *MemoryStore) ArtIndex(_ context.Context, game string) (map[string]map[string]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[string]map[string]string{}
	for k, v := range m.artwork {
		if game == "" || game == k.game {
			indexImage(out, k.game, k.slot, v.Revision)
		}
	}
	return out, nil
}
func (p *PostgresStore) SetImage(ctx context.Context, game, slot string, data []byte) error {
	if data == nil {
		_, err := p.db.ExecContext(ctx, "DELETE FROM game_artwork WHERE game_id=$1 AND slot=$2", game, slot)
		return err
	}
	_, err := p.db.ExecContext(ctx, `INSERT INTO game_artwork(game_id,slot,revision,content) VALUES($1,$2,$3,$4)
 ON CONFLICT(game_id,slot) DO UPDATE SET revision=EXCLUDED.revision,content=EXCLUDED.content`, game, slot, newID(), data)
	return err
}
func (p *PostgresStore) Image(ctx context.Context, game, slot string) (Image, error) {
	var img Image
	err := p.db.QueryRowContext(ctx, "SELECT revision,content FROM game_artwork WHERE game_id=$1 AND slot=$2", game, slot).Scan(&img.Revision, &img.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return img, domain.ErrNotFound
	}
	return img, err
}
func (p *PostgresStore) ArtIndex(ctx context.Context, game string) (map[string]map[string]string, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT game_id,slot,revision FROM game_artwork WHERE $1='' OR game_id=$1", game)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]string{}
	for rows.Next() {
		var id, slot, rev string
		if err = rows.Scan(&id, &slot, &rev); err != nil {
			return nil, err
		}
		indexImage(out, id, slot, rev)
	}
	return out, rows.Err()
}
