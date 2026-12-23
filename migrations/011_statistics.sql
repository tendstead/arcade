CREATE TABLE IF NOT EXISTS personal_games (
 account_id TEXT REFERENCES accounts(id) ON DELETE CASCADE,
 game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
 favourite BOOLEAN NOT NULL DEFAULT false,
 rating INTEGER NOT NULL DEFAULT 0 CHECK (rating BETWEEN 0 AND 10),
 acquired DATE,
 PRIMARY KEY (account_id,game_id)
);
UPDATE downloads SET payload=jsonb_set(payload,'{completed_month}',to_jsonb(to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM')))
 WHERE payload->>'state'='completed' AND NOT payload ? 'completed_month';
