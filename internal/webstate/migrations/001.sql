CREATE TABLE web_sessions (
    id           TEXT PRIMARY KEY,
    token_hash   TEXT NOT NULL UNIQUE,
    token_fp     TEXT NOT NULL,
    device_name  TEXT NOT NULL,
    created_ip   TEXT NOT NULL,
    last_ip      TEXT NOT NULL,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
);
CREATE INDEX idx_web_sessions_expires ON web_sessions(expires_at);

CREATE TABLE web_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL CHECK(json_valid(value)),
    updated_at INTEGER NOT NULL
);

CREATE TABLE auth_events (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    event      TEXT NOT NULL,
    ip         TEXT NOT NULL,
    user_agent TEXT NOT NULL,
    session_id TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_auth_events_created ON auth_events(created_at DESC, id DESC);

CREATE TABLE web_access_logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    ip         TEXT NOT NULL,
    actor      TEXT NOT NULL,
    session_id TEXT NOT NULL DEFAULT '',
    method     TEXT NOT NULL,
    path       TEXT NOT NULL,
    status     INTEGER NOT NULL,
    user_agent TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_web_access_logs_created ON web_access_logs(created_at DESC, id DESC);

PRAGMA user_version = 1;
