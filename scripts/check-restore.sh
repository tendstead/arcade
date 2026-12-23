#!/bin/sh
# Runs only in the disposable PostgreSQL check container.
set -eu
cd /docker-entrypoint-initdb.d
createdb -U "$POSTGRES_USER" legacy_catalog
createdb -U "$POSTGRES_USER" restored_catalog
for migration in 00[1-5]_*.sql; do
  psql -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d legacy_catalog -f "$migration"
done
psql -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d legacy_catalog <<'SQL'
INSERT INTO games(id,title,created_at,updated_at) VALUES('sample','Preserved',now(),now());
INSERT INTO distributions(id,game_id,label,kind,rel_path,checklist_done,created_at,updated_at)
 VALUES('copy','sample','Disc','image','sample.iso','[true]',now(),now());
INSERT INTO reports(id,distribution_id,platform,result,tested_on,created_at)
 VALUES('test','copy','proton','playable',now(),now());
INSERT INTO settings (id, default_platform) VALUES(1, 'windows');
SQL
pg_dump -U "$POSTGRES_USER" -Fc -f /tmp/before-access.dump legacy_catalog
pg_restore --exit-on-error -U "$POSTGRES_USER" -d restored_catalog /tmp/before-access.dump
for db in legacy_catalog restored_catalog; do
  psql -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$db" <<'SQL'
\i 006_access.sql
\i 007_inventory.sql
\i 008_metadata.sql
\i 009_guides.sql
\i 010_downloads.sql
\i 011_statistics.sql
\i 012_web_games.sql
\i 013_save_backups.sql
DO $$
BEGIN
 IF NOT EXISTS (SELECT FROM reports WHERE id='test' AND runner='proton' AND platform='unknown' AND result='playable')
   OR EXISTS (SELECT FROM guide_progress)
   OR NOT EXISTS (SELECT FROM distributions WHERE id='copy' AND checklist_done='[true]'::jsonb)
 THEN RAISE EXCEPTION 'report or legacy progress migration failed'; END IF;
 IF NOT EXISTS (SELECT FROM games WHERE title='Preserved') OR EXISTS (SELECT FROM collection_games)
   OR EXISTS (SELECT FROM accounts) OR NOT EXISTS (SELECT FROM settings WHERE id=1 AND default_platform='windows')
 THEN RAISE EXCEPTION 'catalog or privacy changed'; END IF;
END $$;
SQL
done
echo 'Legacy migration and backup restore passed'
