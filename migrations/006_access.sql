-- Existing games intentionally have no collection memberships on upgrade.
CREATE TABLE IF NOT EXISTS accounts (
 id text PRIMARY KEY, revision text NOT NULL, username text UNIQUE NOT NULL, password_hash bytea NOT NULL,
 role text NOT NULL CHECK (role IN ('admin','curator','member')),
 disabled boolean NOT NULL DEFAULT false, profile jsonb NOT NULL
);
CREATE TABLE IF NOT EXISTS collections (id text PRIMARY KEY, revision text NOT NULL, name text NOT NULL);
CREATE TABLE IF NOT EXISTS collection_games (
 collection_id text REFERENCES collections ON DELETE CASCADE,
 game_id text REFERENCES games ON DELETE CASCADE,
 PRIMARY KEY (collection_id,game_id)
);
CREATE TABLE IF NOT EXISTS collection_grants (
 collection_id text REFERENCES collections ON DELETE CASCADE,
 account_id text REFERENCES accounts ON DELETE CASCADE,
 decision text NOT NULL CHECK (decision IN ('allow','deny')),
 PRIMARY KEY (collection_id,account_id)
);
ALTER TABLE reports ADD COLUMN IF NOT EXISTS author_id text REFERENCES accounts;
CREATE TABLE IF NOT EXISTS access_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 occurred_at timestamptz NOT NULL DEFAULT now(),
 actor text NOT NULL, action text NOT NULL, target text NOT NULL
);
CREATE INDEX IF NOT EXISTS games_cover_url ON games(cover_url);
