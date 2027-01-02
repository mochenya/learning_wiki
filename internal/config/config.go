// Package config 解析、校验并原子写回本地配置，并为 HTTP 服务和远程 CLI 按需读取凭据。
package config

// OAuthConfig 配置 MCP OAuth 2.1 资源服务器（RS）的验签与单人白名单。
type OAuthConfig struct {
	Enabled         bool     `toml:"enabled" json:"enabled,omitempty" doc:"是否启用 OAuth 2.1 资源服务器模式"`
	Issuer          string   `toml:"issuer" json:"issuer,omitempty" doc:"外部授权服务器（IdP）规范 issuer URL"`
	JWKSURL         string   `toml:"jwks_url" json:"jwks_url,omitempty" doc:"可选 JWKS 地址，留空自动按 RFC 8414 / OIDC 发现"`
	AllowedSubjects []string `toml:"allowed_subjects" json:"allowed_subjects,omitempty" doc:"允许访问本知识库的个人账号 sub 白名单"`
	RequiredScopes  []string `toml:"required_scopes" json:"required_scopes,omitempty" doc:"可选 JWT 必须包含的 scope 列表"`
}

// WebConfig 控制 Web UI 入口和独立运行态数据库位置。
type WebConfig struct {
	AllowSelfUpdate bool   `toml:"allow_self_update,omitempty" json:"allow_self_update,omitempty" doc:"允许常驻服务管理员安装稳定版，默认关闭"`
	Enabled         bool   `toml:"enabled,omitempty" json:"enabled,omitempty" doc:"learningwiki mcp http 启动时是否同端口启用 Web UI（默认 false；可由 LEARNINGWIKI_WEB_ENABLED 覆盖）"`
	StatePath       string `toml:"state_path,omitempty" json:"state_path,omitempty" doc:"可选自定义 web.db 路径，默认与学习库同目录"`
}

// LogConfig 控制常驻服务写往 stderr 的结构化运行日志级别与格式。
type LogConfig struct {
	Level  string `toml:"level,omitempty" json:"level,omitempty" enum:"debug,info,warn,error" doc:"运行日志最低级别（debug、info、warn、error，默认 info；可由 LEARNINGWIKI_LOG_LEVEL 覆盖）"`
	Format string `toml:"format,omitempty" json:"format,omitempty" enum:"json,text" doc:"运行日志输出格式（json 或 text，默认 json；可由 LEARNINGWIKI_LOG_FORMAT 覆盖）"`
}

// Config 只存凭据来源，可以安全展示。
type Config struct {
	Mode    string `toml:"mode" json:"mode" required:"false" enum:"local,remote" doc:"运行模式：local（本地 SQLite）或 remote（远程 MCP）"`
	Storage struct {
		Path string `toml:"path" json:"path" required:"false" doc:"本地 SQLite 学习库文件路径（local 模式）"`
	} `toml:"storage" json:"storage" required:"false"`
	Server struct {
		Listen         string   `toml:"listen" json:"listen" required:"false" doc:"常驻服务监听地址，默认 127.0.0.1:8765（可由 LEARNINGWIKI_LISTEN 覆盖）"`
		PublicURL      string   `toml:"public_url,omitempty" json:"public_url,omitempty" doc:"对外暴露的规范 HTTPS 地址，用于同源校验、Secure Cookie 与 OAuth aud（可由 LEARNINGWIKI_PUBLIC_URL 覆盖）"`
		Cert           string   `toml:"tls_cert_file,omitempty" json:"tls_cert_file,omitempty" doc:"直连公网时的 TLS 证书文件路径"`
		Key            string   `toml:"tls_key_file,omitempty" json:"tls_key_file,omitempty" doc:"直连公网时的 TLS 私钥文件路径"`
		TrustedProxies []string `toml:"trusted_proxies,omitempty" json:"trusted_proxies,omitempty" doc:"受信任反代 IP 或 CIDR 白名单，仅命中时读取 X-Real-IP / X-Forwarded-For（可由 LEARNINGWIKI_TRUSTED_PROXIES 逗号分隔覆盖）"`
	} `toml:"server" json:"server" required:"false"`
	Remote struct {
		URL string `toml:"url,omitempty" json:"url,omitempty" doc:"远程 MCP 服务地址（remote 模式）"`
	} `toml:"remote" json:"remote" required:"false"`
	Auth struct {
		Env   string      `toml:"token_env,omitempty" json:"token_env,omitempty" doc:"读取静态凭据的环境变量名（与 token_file 互斥）"`
		File  string      `toml:"token_file,omitempty" json:"token_file,omitempty" doc:"读取静态凭据的 0600 文件路径（与 token_env 互斥）"`
		OAuth OAuthConfig `toml:"oauth,omitzero" json:"oauth,omitzero"`
	} `toml:"auth" json:"auth" required:"false"`
	Web WebConfig `toml:"web,omitzero" json:"web,omitzero" required:"false"`
	Log LogConfig `toml:"log,omitzero" json:"log,omitzero" required:"false"`
}
