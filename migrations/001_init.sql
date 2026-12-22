-- Arcade catalog. Catalog rows only; game files live elsewhere and are
-- referenced by safe relative paths. Deleting rows never touches files.
CREATE TABLE IF NOT EXISTS games (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  year INTEGER,
  developer TEXT NOT NULL DEFAULT '',
  publisher TEXT NOT NULL DEFAULT '',
  genre TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  tags JSONB NOT NULL DEFAULT '[]',
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS distributions (
  id TEXT PRIMARY KEY,
  game_id TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  label TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('installer','archive','image','installed','executable','directory','unknown')),
  rel_path TEXT NOT NULL,
  size_bytes BIGINT,
  version TEXT NOT NULL DEFAULT '',
  patch_notes TEXT NOT NULL DEFAULT '',
  mod_notes TEXT NOT NULL DEFAULT '',
  checklist JSONB NOT NULL DEFAULT '[]',
  notes TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS reports (
  id TEXT PRIMARY KEY,
  distribution_id TEXT NOT NULL REFERENCES distributions(id) ON DELETE CASCADE,
  platform TEXT NOT NULL CHECK (platform IN ('wine','proton','lutris','windows')),
  runtime TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL CHECK (result IN ('untested','failed','launches','playable','verified')),
  tested_on TIMESTAMPTZ NOT NULL,
  notes TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL
);
