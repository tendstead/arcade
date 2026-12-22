-- Replay the provider migration against legacy preferences in a rolled-back transaction.
BEGIN;
INSERT INTO settings (id, metadata_provider, metadata_enabled, default_platform) VALUES
  (101, 'local', true, 'windows'),
  (102, 'wikidata', true, 'linux'),
  (103, '', false, 'android');
\ir 005_batch1.sql
DO $$
BEGIN
 IF NOT EXISTS (SELECT FROM settings WHERE id=101 AND metadata_provider='' AND NOT metadata_enabled AND NOT web_games_enabled AND default_platform='windows')
 OR NOT EXISTS (SELECT FROM settings WHERE id=102 AND metadata_provider='wikidata' AND metadata_enabled)
 OR NOT EXISTS (SELECT FROM settings WHERE id=103 AND metadata_provider='' AND NOT metadata_enabled AND default_platform='android')
 THEN RAISE EXCEPTION 'metadata preference migration failed';
 END IF;
END $$;
ROLLBACK;
