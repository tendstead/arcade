ALTER TABLE distributions ADD COLUMN IF NOT EXISTS guide JSONB NOT NULL DEFAULT '{}';
-- Legacy shared flags have no reliable owner. Preserve the column for backup
-- compatibility but never attribute it to a viewer.
CREATE TABLE IF NOT EXISTS guide_progress (
 account_id TEXT REFERENCES accounts(id) ON DELETE CASCADE,
 distribution_id TEXT REFERENCES distributions(id) ON DELETE CASCADE,
 method_id TEXT NOT NULL, revision TEXT NOT NULL, done JSONB NOT NULL,
 PRIMARY KEY (account_id,distribution_id,method_id)
);
ALTER TABLE reports ADD COLUMN IF NOT EXISTS runner TEXT NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS method_id TEXT NOT NULL DEFAULT 'default',
 ADD COLUMN IF NOT EXISTS method_name TEXT NOT NULL DEFAULT 'Default method',
 ADD COLUMN IF NOT EXISTS version TEXT NOT NULL DEFAULT '';
ALTER TABLE reports DROP CONSTRAINT IF EXISTS reports_platform_check;
UPDATE reports SET runner=CASE WHEN platform='windows' THEN 'native' ELSE platform END,
 platform=CASE WHEN platform='windows' THEN 'windows' ELSE 'unknown' END WHERE runner='';
ALTER TABLE reports ADD CONSTRAINT reports_platform_check CHECK (platform IN ('linux','windows','macos','android','web','unknown'));
CREATE TABLE IF NOT EXISTS game_artwork (
 game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
 slot TEXT NOT NULL, revision TEXT NOT NULL, content BYTEA NOT NULL,
 PRIMARY KEY(game_id,slot)
);
