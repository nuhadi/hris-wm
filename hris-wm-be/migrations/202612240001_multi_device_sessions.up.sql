ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_pkey;
ALTER TABLE sessions ADD PRIMARY KEY (session_id);
CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions(user_id);
