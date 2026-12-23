package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"arcade/internal/access"
	"arcade/internal/domain"
)

// PostgresStore persists via database/sql with the pgx driver.
// It is exercised only when TEST_DATABASE_URL / DATABASE_URL is set;
// local checks use MemoryStore. SQL mirrors migrations/001_init.sql.
type PostgresStore struct{ db *sql.DB }

func OpenPostgres(ctx context.Context, dsn string) (*PostgresStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &PostgresStore{db: db}, nil
}

func (p *PostgresStore) Close() error { return p.db.Close() }

func scanGame(row interface{ Scan(...any) error }) (domain.Game, error) {
	var g domain.Game
	var tags []byte
	var year sql.NullInt64
	var rating sql.NullFloat64
	var vote sql.NullInt64
	err := row.Scan(&g.ID, &g.Title, &year, &g.Developer, &g.Publisher, &g.Genre, &g.Description, &tags, &g.CoverURL, &rating, &vote, &g.CreatedAt, &g.UpdatedAt, &g.MetadataCleared, &g.Compatibility)
	if err != nil {
		return g, err
	}
	if year.Valid {
		y := int(year.Int64)
		g.Year = &y
	}
	if rating.Valid {
		g.Rating = &rating.Float64
	}
	if vote.Valid {
		v := int(vote.Int64)
		g.VoteCount = &v
	}
	_ = json.Unmarshal(tags, &g.Tags)
	return g, nil
}

func (p *PostgresStore) ListGames(ctx context.Context, query string) ([]domain.Game, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT id,title,year,developer,publisher,genre,description,tags,cover_url,rating,vote_count,created_at,updated_at,metadata_cleared,
 COALESCE(summary.status, 'untested')
 FROM games
 LEFT JOIN (
   SELECT d.game_id, CASE WHEN count(DISTINCT r.result)>1 THEN 'mixed' ELSE min(r.result) END AS status
   FROM reports r JOIN distributions d ON d.id=r.distribution_id
   WHERE r.result <> 'untested'
   GROUP BY d.game_id
 ) summary ON summary.game_id=games.id
 ORDER BY lower(title)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Game
	for rows.Next() {
		g, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		if matchesQuery(g, query) {
			out = append(out, g)
		}
	}
	sortGames(out)
	if out == nil {
		out = []domain.Game{}
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetGame(ctx context.Context, id string) (domain.GameDetail, error) {
	g, err := scanGame(p.db.QueryRowContext(ctx, `SELECT id,title,year,developer,publisher,genre,description,tags,cover_url,rating,vote_count,created_at,updated_at,metadata_cleared, '' FROM games WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.GameDetail{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.GameDetail{}, err
	}
	d := domain.GameDetail{Game: g, Distributions: []domain.Distribution{}, Reports: []domain.Report{}}
	rows, err := p.db.QueryContext(ctx, `SELECT id,game_id,label,kind,rel_path,size_bytes,version,patch_notes,mod_notes,checklist,checklist_done,runtime,known_issues,compatibility_notes,links,notes,source_id,web_url,web_build_id,created_at,updated_at,availability,partial_bytes,sample,observed_mtime,guide FROM distributions WHERE game_id=$1 ORDER BY label`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		dist, err := scanDist(rows)
		if err != nil {
			return d, err
		}
		d.Distributions = append(d.Distributions, dist)
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	rrows, err := p.db.QueryContext(ctx, `SELECT r.id,r.distribution_id,r.platform,r.runtime,r.result,r.tested_on,r.notes,r.created_at,coalesce(r.author_id,''),r.runner,r.method_id,r.method_name,r.version FROM reports r JOIN distributions d ON d.id=r.distribution_id WHERE d.game_id=$1 ORDER BY r.tested_on DESC`, id)
	if err != nil {
		return d, err
	}
	defer rrows.Close()
	for rrows.Next() {
		var r domain.Report
		if err := rrows.Scan(&r.ID, &r.DistributionID, &r.Platform, &r.Runtime, &r.Result, &r.TestedOn, &r.Notes, &r.CreatedAt, &r.AuthorID, &r.Runner, &r.MethodID, &r.MethodName, &r.Version); err != nil {
			return d, err
		}
		d.Reports = append(d.Reports, r)
	}
	return d, rrows.Err()
}

func scanDist(row interface{ Scan(...any) error }) (domain.Distribution, error) {
	var d domain.Distribution
	var size sql.NullInt64
	var checklist, done, links, guide []byte
	err := row.Scan(&d.ID, &d.GameID, &d.Label, &d.Kind, &d.RelPath, &size, &d.Version, &d.PatchNotes, &d.ModNotes, &checklist, &done, &d.Runtime, &d.KnownIssues, &d.CompatibilityNotes, &links, &d.Notes, &d.SourceID, &d.WebURL, &d.WebBuildID, &d.CreatedAt, &d.UpdatedAt, &d.Availability, &d.PartialBytes, &d.Sample, &d.ObservedMtime, &guide)
	if err != nil {
		return d, err
	}
	if size.Valid {
		v := size.Int64
		d.SizeBytes = &v
	}
	_ = json.Unmarshal(checklist, &d.Checklist)
	if err := json.Unmarshal(guide, &d.Guide); err != nil {
		return d, err
	}
	_ = json.Unmarshal(links, &d.Links)
	return d, nil
}

func (p *PostgresStore) CreateGame(ctx context.Context, g domain.Game) (domain.Game, error) {
	if err := domain.ValidateGame(&g); err != nil {
		return g, err
	}
	tags, _ := json.Marshal(g.Tags)
	var year any
	if g.Year != nil {
		year = *g.Year
	}
	now := time.Now().UTC()
	err := p.db.QueryRowContext(ctx, `INSERT INTO games(id,title,year,developer,publisher,genre,description,tags,cover_url,rating,vote_count,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, newID(), g.Title, year, g.Developer, g.Publisher, g.Genre, g.Description, tags, g.CoverURL, g.Rating, g.VoteCount, now, now).Scan(&g.ID)
	if err != nil {
		return g, err
	}
	g.CreatedAt, g.UpdatedAt = now, now
	return g, nil
}

func (p *PostgresStore) UpdateGame(ctx context.Context, g domain.Game) (domain.Game, error) {
	if err := domain.ValidateGame(&g); err != nil {
		return g, err
	}
	tags, _ := json.Marshal(g.Tags)
	var year any
	if g.Year != nil {
		year = *g.Year
	}
	res, err := p.db.ExecContext(ctx, `UPDATE games SET title=$2,year=$3,developer=$4,publisher=$5,genre=$6,description=$7,tags=$8,cover_url=$9,rating=$10,vote_count=$11,updated_at=$12,metadata_cleared=$13 WHERE id=$1`, g.ID, g.Title, year, g.Developer, g.Publisher, g.Genre, g.Description, tags, g.CoverURL, g.Rating, g.VoteCount, time.Now().UTC(), g.MetadataCleared)
	if err != nil {
		return g, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return g, domain.ErrNotFound
	}
	fresh, err := p.GetGame(ctx, g.ID)
	return fresh.Game, err
}

func (p *PostgresStore) DeleteGame(ctx context.Context, id string) error {
	res, err := p.db.ExecContext(ctx, `DELETE FROM games WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil // FK cascades remove distributions/reports; files untouched.
}

func (p *PostgresStore) AddDistribution(ctx context.Context, d domain.Distribution) (domain.Distribution, error) {
	if err := domain.ValidateDistribution(&d); err != nil {
		return d, err
	}
	var size any
	if d.SizeBytes != nil {
		size = *d.SizeBytes
	}
	checklist, _ := json.Marshal(d.Checklist)
	done := []byte("[]")
	guide, _ := json.Marshal(d.Guide)
	links, _ := json.Marshal(d.Links)
	now := time.Now().UTC()
	err := p.db.QueryRowContext(ctx, `INSERT INTO distributions(id,game_id,label,kind,rel_path,size_bytes,version,patch_notes,mod_notes,checklist,checklist_done,runtime,known_issues,compatibility_notes,links,notes,source_id,web_url,web_build_id,created_at,updated_at,availability,partial_bytes,sample,observed_mtime,guide) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26) RETURNING id`, newID(), d.GameID, d.Label, d.Kind, d.RelPath, size, d.Version, d.PatchNotes, d.ModNotes, checklist, done, d.Runtime, d.KnownIssues, d.CompatibilityNotes, links, d.Notes, d.SourceID, d.WebURL, d.WebBuildID, now, now, d.Availability, d.PartialBytes, d.Sample, d.ObservedMtime, guide).Scan(&d.ID)
	if err != nil {
		if isFK(err) {
			return d, domain.ErrNotFound
		}
		return d, err
	}
	d.CreatedAt, d.UpdatedAt = now, now
	return d, nil
}

func (p *PostgresStore) UpdateDistribution(ctx context.Context, d domain.Distribution) (domain.Distribution, error) {
	if err := domain.ValidateDistribution(&d); err != nil {
		return d, err
	}
	var size any
	if d.SizeBytes != nil {
		size = *d.SizeBytes
	}
	checklist, _ := json.Marshal(d.Checklist)

	guide, _ := json.Marshal(d.Guide)
	links, _ := json.Marshal(d.Links)
	res, err := p.db.ExecContext(ctx, `UPDATE distributions SET label=$2,kind=$3,rel_path=$4,size_bytes=$5,version=$6,patch_notes=$7,mod_notes=$8,checklist=$9,runtime=$10,known_issues=$11,compatibility_notes=$12,links=$13,notes=$14,source_id=$15,web_url=$16,web_build_id=$17,updated_at=$18,availability=$19,partial_bytes=$20,sample=$21,observed_mtime=$22,guide=$23 WHERE id=$1`, d.ID, d.Label, d.Kind, d.RelPath, size, d.Version, d.PatchNotes, d.ModNotes, checklist, d.Runtime, d.KnownIssues, d.CompatibilityNotes, links, d.Notes, d.SourceID, d.WebURL, d.WebBuildID, time.Now().UTC(), d.Availability, d.PartialBytes, d.Sample, d.ObservedMtime, guide)
	if err != nil {
		return d, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return d, domain.ErrNotFound
	}
	return p.GetDistribution(ctx, d.ID)
}

func (p *PostgresStore) DeleteDistribution(ctx context.Context, id string) error {
	res, err := p.db.ExecContext(ctx, `DELETE FROM distributions WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (p *PostgresStore) AddReport(ctx context.Context, r domain.Report) (domain.Report, error) {
	if err := domain.ValidateReport(&r); err != nil {
		return r, err
	}
	now := time.Now().UTC()
	err := p.db.QueryRowContext(ctx, `INSERT INTO reports(id,distribution_id,platform,runtime,result,tested_on,notes,created_at,author_id,runner,method_id,method_name,version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,$11,$12,$13) RETURNING id`, newID(), r.DistributionID, r.Platform, r.Runtime, r.Result, r.TestedOn, r.Notes, now, r.AuthorID, r.Runner, r.MethodID, r.MethodName, r.Version).Scan(&r.ID)
	if err != nil {
		if isFK(err) {
			return r, domain.ErrNotFound
		}
		return r, err
	}
	r.CreatedAt = now
	return r, nil
}

func (p *PostgresStore) Summary(ctx context.Context) (domain.Summary, error) {
	var s domain.Summary
	err := p.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM games),(SELECT count(*) FROM distributions),(SELECT count(*) FROM reports)`).Scan(&s.Games, &s.Distributions, &s.ReportCount)
	if err != nil {
		return s, err
	}
	err = p.db.QueryRowContext(ctx, `SELECT COALESCE(sum(size_bytes),0), count(*) FILTER (WHERE size_bytes IS NULL) FROM distributions`).Scan(&s.KnownSizeBytes, &s.UnknownSizeCount)
	if err != nil {
		return s, err
	}
	err = p.db.QueryRowContext(ctx, `SELECT count(*) FROM distributions d WHERE NOT EXISTS (SELECT 1 FROM reports r WHERE r.distribution_id=d.id)`).Scan(&s.UntestedCount)
	if err != nil {
		return s, err
	}
	err = p.db.QueryRowContext(ctx, `SELECT count(DISTINCT distribution_id) FROM reports WHERE result IN ('playable','verified')`).Scan(&s.PlayableCount)
	return s, err
}

func isFK(err error) bool {
	return err != nil && (contains(err.Error(), "foreign key") || contains(err.Error(), "violates"))
}
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func (p *PostgresStore) Inventory(ctx context.Context) ([]domain.InventoryRow, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT d.id,d.game_id,d.label,d.kind,d.rel_path,d.size_bytes,d.version,d.patch_notes,d.mod_notes,d.checklist,d.checklist_done,d.runtime,d.known_issues,d.compatibility_notes,d.links,d.notes,d.source_id,d.web_url,d.web_build_id,d.created_at,d.updated_at,d.availability,d.partial_bytes,d.sample,d.observed_mtime,d.guide,g.title FROM distributions d JOIN games g ON g.id=d.game_id ORDER BY g.title, d.label`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.InventoryRow
	for rows.Next() {
		var row domain.InventoryRow
		var size sql.NullInt64
		var checklist, done, links, guide []byte
		if err := rows.Scan(&row.ID, &row.GameID, &row.Label, &row.Kind, &row.RelPath, &size, &row.Version, &row.PatchNotes, &row.ModNotes, &checklist, &done, &row.Runtime, &row.KnownIssues, &row.CompatibilityNotes, &links, &row.Notes, &row.SourceID, &row.WebURL, &row.WebBuildID, &row.CreatedAt, &row.UpdatedAt, &row.Availability, &row.PartialBytes, &row.Sample, &row.ObservedMtime, &guide, &row.GameTitle); err != nil {
			return nil, err
		}
		if size.Valid {
			v := size.Int64
			row.SizeBytes = &v
		}
		_ = json.Unmarshal(checklist, &row.Checklist)
		if err := json.Unmarshal(guide, &row.Guide); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(links, &row.Links)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The Inbox refreshes this list per page. Fetch all report statuses
	// in one round trip instead of querying separately for every edition.
	reports, err := p.db.QueryContext(ctx, "SELECT distribution_id,result FROM reports")
	if err != nil {
		return nil, err
	}
	defer reports.Close()
	byID := map[string][]string{}
	for reports.Next() {
		var id, result string
		if err := reports.Scan(&id, &result); err != nil {
			return nil, err
		}
		byID[id] = append(byID[id], result)
	}
	if err := reports.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		results := byID[out[i].ID]
		out[i].HasPlayable = domain.HasPlayable(results)
		out[i].Status = domain.Compatibility(results)
		out[i].ReportCount = len(results)
	}
	if out == nil {
		out = []domain.InventoryRow{}
	}
	return out, nil
}

func (p *PostgresStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	var s domain.Settings
	var prefs []byte
	err := p.db.QueryRowContext(ctx, `SELECT preferred_platforms, default_platform, show_untested_first, metadata_enabled, metadata_provider, web_games_enabled,metadata_auto FROM settings WHERE id=1`).Scan(&prefs, &s.DefaultPlatform, &s.ShowUntestedFirst, &s.MetadataEnabled, &s.MetadataProvider, &s.WebGamesEnabled, &s.MetadataAuto)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Settings{PreferredPlatforms: []string{domain.OSLinux, domain.OSWindows}, DefaultPlatform: domain.OSLinux}, nil
	}
	if err != nil {
		return s, err
	}
	_ = json.Unmarshal(prefs, &s.PreferredPlatforms)
	return s, nil
}

func (p *PostgresStore) UpdateSettings(ctx context.Context, s domain.Settings) (domain.Settings, error) {
	if err := domain.ValidateSettings(&s); err != nil {
		return domain.Settings{}, err
	}
	prefs, _ := json.Marshal(s.PreferredPlatforms)
	_, err := p.db.ExecContext(ctx, `INSERT INTO settings(id,preferred_platforms,default_platform,show_untested_first,metadata_enabled,metadata_provider,web_games_enabled,updated_at,metadata_auto) VALUES(1,$1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(id) DO UPDATE SET preferred_platforms=$1, default_platform=$2, show_untested_first=$3, metadata_enabled=$4, metadata_provider=$5, web_games_enabled=$6, updated_at=$7,metadata_auto=$8`, prefs, s.DefaultPlatform, s.ShowUntestedFirst, s.MetadataEnabled, s.MetadataProvider, s.WebGamesEnabled, time.Now().UTC(), s.MetadataAuto)
	return s, err
}

func (p *PostgresStore) GetDistribution(ctx context.Context, id string) (domain.Distribution, error) {
	d, err := scanDist(p.db.QueryRowContext(ctx, `SELECT id,game_id,label,kind,rel_path,size_bytes,version,patch_notes,mod_notes,checklist,checklist_done,runtime,known_issues,compatibility_notes,links,notes,source_id,web_url,web_build_id,created_at,updated_at,availability,partial_bytes,sample,observed_mtime,guide FROM distributions WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Distribution{}, domain.ErrNotFound
	}
	return d, err
}
func scanSource(row interface{ Scan(...any) error }) (domain.Source, error) {
	var s domain.Source
	err := row.Scan(&s.ID, &s.Name, &s.Kind, &s.RootID, &s.ProfileID, &s.Subpath, &s.Enabled, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}
func (p *PostgresStore) ListSources(ctx context.Context) ([]domain.Source, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT id,name,kind,root_id,profile_id,subpath,enabled,created_at,updated_at FROM sources ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Source{}
	for rows.Next() {
		s, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
func (p *PostgresStore) GetSource(ctx context.Context, id string) (domain.Source, error) {
	s, err := scanSource(p.db.QueryRowContext(ctx, `SELECT id,name,kind,root_id,profile_id,subpath,enabled,created_at,updated_at FROM sources WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Source{}, domain.ErrNotFound
	}
	return s, err
}
func (p *PostgresStore) CreateSource(ctx context.Context, s domain.Source) (domain.Source, error) {
	if err := domain.ValidateSource(&s); err != nil {
		return s, err
	}
	now := time.Now().UTC()
	err := p.db.QueryRowContext(ctx, `INSERT INTO sources(id,name,kind,root_id,profile_id,subpath,enabled,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, newID(), s.Name, s.Kind, s.RootID, s.ProfileID, s.Subpath, s.Enabled, now, now).Scan(&s.ID)
	if err != nil {
		return s, err
	}
	s.CreatedAt, s.UpdatedAt = now, now
	return s, nil
}
func (p *PostgresStore) UpdateSource(ctx context.Context, s domain.Source) (domain.Source, error) {
	if err := domain.ValidateSource(&s); err != nil {
		return s, err
	}
	res, err := p.db.ExecContext(ctx, `UPDATE sources SET name=$2,kind=$3,root_id=$4,profile_id=$5,subpath=$6,enabled=$7,updated_at=$8 WHERE id=$1`, s.ID, s.Name, s.Kind, s.RootID, s.ProfileID, s.Subpath, s.Enabled, time.Now().UTC())
	if err != nil {
		return s, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return s, domain.ErrNotFound
	}
	return s, nil
}
func (p *PostgresStore) DeleteSource(ctx context.Context, id string) error {
	res, err := p.db.ExecContext(ctx, `DELETE FROM sources WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

var _ Store = (*PostgresStore)(nil)

func (p *PostgresStore) OpenDirectory(ctx context.Context, password string) (*access.Directory, error) {
	st, err := p.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	return access.Open(ctx, p.db, password, st)
}

func (p *PostgresStore) CoverGames(ctx context.Context, name string) ([]string, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT id FROM games WHERE cover_url=$1", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (p *PostgresStore) MetadataDB() *sql.DB { return p.db }

func (p *PostgresStore) DownloadDB() *sql.DB { return p.db }
