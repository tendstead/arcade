package store

import (
	"arcade/internal/domain"
	"context"
)

type PersonalGame struct {
	Game string
	domain.Personal
}
type Outcome struct {
	Game, Platform, Result string
	Count                  int
}

func (m *MemoryStore) PutPersonal(_ context.Context, account, game string, v domain.Personal) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.games[game]; !ok {
		return domain.ErrNotFound
	}
	if m.personal == nil {
		m.personal = map[[2]string]domain.Personal{}
	}
	m.personal[[2]string{account, game}] = v
	return nil
}
func (m *MemoryStore) Personal(_ context.Context, account string) ([]PersonalGame, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []PersonalGame
	for k, v := range m.personal {
		if account == "" || account == k[0] {
			out = append(out, PersonalGame{k[1], v})
		}
	}
	return out, nil
}
func (m *MemoryStore) Outcomes(_ context.Context, account string) ([]Outcome, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Outcome
	for _, r := range m.reps {
		if account == "" || account == r.AuthorID {
			out = append(out, Outcome{m.dists[r.DistributionID].GameID, r.Platform, r.Result, 1})
		}
	}
	return out, nil
}
func (p *PostgresStore) PutPersonal(ctx context.Context, account, game string, v domain.Personal) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO personal_games(account_id,game_id,favourite,rating,acquired)
 VALUES($1,$2,$3,$4,NULLIF($5,'')::date)
 ON CONFLICT(account_id,game_id) DO UPDATE SET favourite=excluded.favourite,rating=excluded.rating,acquired=excluded.acquired`, account, game, v.Favourite, v.Rating, v.Acquired)
	return err
}
func (p *PostgresStore) Personal(ctx context.Context, account string) ([]PersonalGame, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT game_id,favourite,rating,coalesce(to_char(acquired,'YYYY-MM-DD'),'') FROM personal_games WHERE $1='' OR account_id=$1", account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PersonalGame
	for rows.Next() {
		var v PersonalGame
		if err = rows.Scan(&v.Game, &v.Favourite, &v.Rating, &v.Acquired); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (p *PostgresStore) Outcomes(ctx context.Context, account string) ([]Outcome, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT d.game_id,r.platform,r.result,count(*) FROM reports r JOIN distributions d ON d.id=r.distribution_id
 WHERE $1='' OR r.author_id=$1 GROUP BY d.game_id,r.platform,r.result`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Outcome
	for rows.Next() {
		var v Outcome
		if err = rows.Scan(&v.Game, &v.Platform, &v.Result, &v.Count); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
