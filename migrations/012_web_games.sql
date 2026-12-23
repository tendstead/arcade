CREATE TABLE IF NOT EXISTS web_games (
 id TEXT PRIMARY KEY,
 entry JSONB NOT NULL
);
-- Existing edition links remain private. Administrators must publish explicitly.
INSERT INTO web_games(id,entry)
 SELECT 'legacy-'||d.id,jsonb_build_object(
 'id','legacy-'||d.id,'title',g.title||' · '||d.label,'description',g.description,
 'controls','','saves','','checks','{}'::jsonb,'collections','[]'::jsonb,
 'url',d.web_url,'build_id',CASE WHEN d.web_url='' THEN d.web_build_id ELSE '' END,
 'published',false,'updated_at',d.updated_at)
 FROM distributions d JOIN games g ON g.id=d.game_id
 WHERE d.web_url<>'' OR d.web_build_id<>''
 ON CONFLICT DO NOTHING;
