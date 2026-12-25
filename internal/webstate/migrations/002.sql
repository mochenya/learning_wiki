ALTER TABLE web_sessions ADD COLUMN user_agent TEXT NOT NULL DEFAULT '';
PRAGMA user_version = 2;
