-- Batch 1: demo-only cover/rating fields, default-off Web Games opt-in,
-- and safe migration of old local-only metadata settings (disabled, no
-- network provider enabled). Catalog rows only; no game files touched.
ALTER TABLE games ADD COLUMN IF NOT EXISTS cover_url TEXT NOT NULL DEFAULT '';
ALTER TABLE games ADD COLUMN IF NOT EXISTS rating DOUBLE PRECISION;
ALTER TABLE games ADD COLUMN IF NOT EXISTS vote_count INTEGER;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS web_games_enabled BOOLEAN NOT NULL DEFAULT false;
-- Old local JSON import settings: disable lookup and clear the provider.
-- Never enable a network provider as a side effect of migration.
UPDATE settings SET metadata_enabled = false, metadata_provider = ''
  WHERE metadata_provider = 'local' OR metadata_provider NOT IN ('', 'wikidata');
