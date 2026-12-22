-- Pass 2: named sources (subfolders of operator-allowlisted roots / SSH
-- profiles). Catalog rows only; source files are never moved or modified.
-- Operator roots and SSH profiles (key files, known_hosts) live in server
-- configuration, never in this table or the browser.
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS source_id TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS sources (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('local','sftp')),
  root_id TEXT NOT NULL DEFAULT '',
  profile_id TEXT NOT NULL DEFAULT '',
  subpath TEXT NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
