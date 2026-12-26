-- 恢复文件配置时清空覆盖内容，保留递增版本，拒绝旧页面再次写入。
CREATE TABLE oauth_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    config_json TEXT,
    revision INTEGER NOT NULL CHECK (revision >= 0)
);
INSERT INTO oauth_settings VALUES (1, NULL, 0);
PRAGMA user_version = 3;
