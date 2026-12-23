CREATE TABLE IF NOT EXISTS save_backups (
 account_id text REFERENCES accounts(id) ON DELETE CASCADE,
 game_id text REFERENCES web_games(id) ON DELETE CASCADE,
 build_id text NOT NULL,
 revision text NOT NULL,
 items jsonb NOT NULL CHECK (jsonb_array_length(items) <= 10),
 PRIMARY KEY(account_id,game_id,build_id)
);
