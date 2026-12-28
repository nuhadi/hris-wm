DELETE FROM sessions a USING sessions b WHERE a.user_id = b.user_id AND a.updated_at < b.updated_at;
DROP INDEX IF EXISTS sessions_user_id_idx;
ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_pkey;
ALTER TABLE sessions ADD PRIMARY KEY (user_id);
