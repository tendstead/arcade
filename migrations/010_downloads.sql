CREATE TABLE IF NOT EXISTS download_policy (
 singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
 config JSONB NOT NULL DEFAULT '{"global_mib":50,"slots":8,"limits":{}}',
 next_write TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO download_policy(singleton) VALUES(true) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS downloads (
 id TEXT PRIMARY KEY,
 owner_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 distribution_id TEXT NOT NULL REFERENCES distributions(id) ON DELETE CASCADE,
 resource TEXT NOT NULL,
 version TEXT NOT NULL,
 payload JSONB NOT NULL,
 updated_at TIMESTAMPTZ NOT NULL,
 lease TEXT,
 expires TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS one_download_per_owner ON downloads(owner_id) WHERE lease IS NOT NULL;
CREATE INDEX IF NOT EXISTS personal_downloads ON downloads(owner_id,updated_at DESC);
