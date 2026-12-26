CREATE TABLE mcp_tool_calls (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    tool             TEXT NOT NULL,
    transport        TEXT NOT NULL,
    client_name      TEXT NOT NULL DEFAULT '',
    client_version   TEXT NOT NULL DEFAULT '',
    mcp_session_id   TEXT NOT NULL DEFAULT '',
    request_id       TEXT NOT NULL DEFAULT '',
    ip               TEXT NOT NULL DEFAULT '',
    auth_method      TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL,
    problem_code     TEXT NOT NULL DEFAULT '',
    duration_ms      INTEGER NOT NULL,
    action           TEXT NOT NULL DEFAULT '',
    target_id        TEXT NOT NULL DEFAULT '',
    created_concepts TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(created_concepts)),
    created_at       INTEGER NOT NULL
);
CREATE INDEX idx_mcp_tool_calls_created ON mcp_tool_calls(created_at DESC, id DESC);
CREATE INDEX idx_mcp_tool_calls_tool ON mcp_tool_calls(tool, created_at DESC, id DESC);

PRAGMA user_version = 4;
