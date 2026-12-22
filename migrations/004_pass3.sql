-- Pass 3: metadata opt-in settings and web distribution fields.
-- Catalog rows only; no game files are touched.
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS web_url TEXT NOT NULL DEFAULT '';
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS web_build_id TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS metadata_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS metadata_provider TEXT NOT NULL DEFAULT '';
