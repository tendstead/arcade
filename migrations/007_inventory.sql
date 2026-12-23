-- Observations belong to the stable distribution. Existing bindings remain
-- unknown until the administrator scans their source.
ALTER TABLE distributions ADD COLUMN IF NOT EXISTS availability TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS partial_bytes BIGINT CHECK (partial_bytes >= 0),
  ADD COLUMN IF NOT EXISTS sample TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS observed_mtime BIGINT NOT NULL DEFAULT 0;
