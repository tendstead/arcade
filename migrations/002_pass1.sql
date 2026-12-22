-- Pass 1: distribution guides and platform settings. Catalog rows only.
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS checklist_done JSONB NOT NULL DEFAULT '[]';
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS runtime TEXT NOT NULL DEFAULT '';
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS known_issues TEXT NOT NULL DEFAULT '';
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS compatibility_notes TEXT NOT NULL DEFAULT '';
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS links JSONB NOT NULL DEFAULT '[]';
CREATE TABLE IF NOT EXISTS settings (
  id INTEGER PRIMARY KEY,
  preferred_platforms JSONB NOT NULL DEFAULT '["linux","windows"]',
  default_platform TEXT NOT NULL DEFAULT 'linux',
  show_untested_first BOOLEAN NOT NULL DEFAULT false,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
