package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"learningwiki/internal/app"
	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/logging"
	"learningwiki/internal/sqlite"
	"learningwiki/internal/transport"
	"learningwiki/internal/web"
	"learningwiki/internal/webstate"
	"learningwiki/internal/webui"
)

func newServiceLogger(cfg config.Config, stderr io.Writer) (*slog.Logger, error) {
	opts := logging.ResolveOptions(cfg.Log.Level, cfg.Log.Format)
	return logging.New(stderr, opts)
}

func newStdioLogger(cfg config.Config, stderr io.Writer) (*slog.Logger, error) {
	opts := logging.ResolveOptions(cfg.Log.Level, cfg.Log.Format)
	if opts.Level == "" {
		// stdio 模式默认仅向 stderr 记录 ERROR，避免向 MCP 客户端输出常规 INFO 噪音。
		opts.Level = "error"
	}
	return logging.New(stderr, opts)
}

type cliLocalAdmin struct {
	customPath string
	db         *sqlite.Store
	remote     *transport.Client
	mode       string
}

func (a *cliLocalAdmin) ConfigPath() string {
	p, err := config.Path(a.customPath)
	if err != nil {
		return ""
	}
	return p
}

func (a *cliLocalAdmin) LoadConfig() (config.Config, error) {
	return config.Load(a.customPath)
}

func (a *cliLocalAdmin) SaveConfig(c config.Config) error {
	return config.Save(a.customPath, c)
}

func (a *cliLocalAdmin) Doctor(ctx context.Context) (web.DoctorResult, error) {
	if a.mode == "remote" {
		if a.remote == nil {
			return web.DoctorResult{OK: false, Mode: "remote", Message: "未初始化远程客户端"}, nil
		}
		if err := a.remote.Check(ctx); err != nil {
			return web.DoctorResult{OK: false, Mode: "remote", Message: err.Error()}, nil
		}
		return web.DoctorResult{OK: true, Mode: "remote", Message: "remote OK"}, nil
	}
	if a.db == nil {
		return web.DoctorResult{OK: false, Mode: "local", Message: "未打开本地数据库"}, nil
	}
	if err := a.db.Check(ctx); err != nil {
		return web.DoctorResult{OK: false, Mode: "local", Message: err.Error()}, nil
	}
	return web.DoctorResult{OK: true, Mode: "local", Message: "local OK"}, nil
}

func (a *cliLocalAdmin) Backup(ctx context.Context, dst string) error {
	if a.mode != "local" || a.db == nil {
		return errors.New("远程模式不支持本地备份")
	}
	return a.db.Backup(ctx, dst)
}

func serveMCPHTTP(ctx context.Context, cfg config.Config, service *app.Service, db *sqlite.Store, stderr io.Writer) error {
	rootLogger, err := newServiceLogger(cfg, stderr)
	if err != nil {
		return err
	}
	mcpServer := transport.ServerWithLogger(service, rootLogger.With("component", "mcp"))
	if !cfg.Web.Enabled {
		return transport.ServeHTTPWithOptions(ctx, cfg, mcpServer, transport.ServeOptions{
			ReadyCheck: db.Ping,
			Logger:     rootLogger,
		})
	}
	statePath, err := cfg.WebStatePath()
	if err != nil {
		return err
	}
	state, err := webstate.Open(ctx, statePath)
	if err != nil {
		return fmt.Errorf("打开 Web 状态库失败: %w", err)
	}
	defer state.Close()

	proxies, err := cfg.ParseTrustedProxies()
	if err != nil {
		return err
	}
	token, err := cfg.OptionalToken()
	if err != nil {
		return err
	}
	webHandler, err := web.NewHandler(web.Options{
		Caller:            service,
		State:             state,
		Mode:              cfg.Mode,
		StaticToken:       token,
		PublicURL:         cfg.Server.PublicURL,
		TrustedProxies:    proxies,
		ForceSecureCookie: cfg.Server.Cert != "" || strings.HasPrefix(strings.ToLower(cfg.Server.PublicURL), "https://"),
		LocalMode:         false,
		LocalAdmin:        nil,
		StaticFS:          webui.FS(),
		Logger:            rootLogger.With("component", "web"),
	})
	if err != nil {
		return err
	}
	readyCheck := func(ctx context.Context) error {
		if err := db.Ping(ctx); err != nil {
			return fmt.Errorf("学习库不可用: %w", err)
		}
		if err := state.Ping(ctx); err != nil {
			return fmt.Errorf("Web 状态库不可用: %w", err)
		}
		return nil
	}
	return transport.ServeHTTPWithOptions(ctx, cfg, mcpServer, transport.ServeOptions{
		WebHandler: webHandler,
		ReadyCheck: readyCheck,
		Logger:     rootLogger,
	})
}

func runWebCommand(
	ctx context.Context,
	cfg config.Config,
	cfgFile string,
	backend caller,
	localDB *sqlite.Store,
	remoteClient *transport.Client,
	listenAddr string,
	noOpen bool,
	stdout io.Writer,
	stderr io.Writer,
) error {
	rootLogger, err := newServiceLogger(cfg, stderr)
	if err != nil {
		return err
	}
	serverLogger := rootLogger.With("component", "http_server")
	if strings.TrimSpace(listenAddr) == "" {
		listenAddr = "127.0.0.1:0"
	}
	checkCfg := cfg
	checkCfg.Server.Listen = listenAddr
	if err := checkCfg.CheckListener(); err != nil {
		return err
	}
	isLoopback := config.IsLoopbackListen(listenAddr)

	statePath, err := cfg.WebStatePath()
	if err != nil {
		return err
	}
	state, err := webstate.Open(ctx, statePath)
	if err != nil {
		return fmt.Errorf("打开 Web 状态库失败: %w", err)
	}
	defer state.Close()

	proxies, err := cfg.ParseTrustedProxies()
	if err != nil {
		return err
	}
	// 纯本机回环直连默认不信任转发头，避免本机意外伪造。
	if isLoopback {
		proxies = nil
	}

	var token string
	if isLoopback {
		// 本机模式不强制要求配置静态 Token；如已配置则兼容密码登录。
		token, _ = cfg.OptionalToken()
	} else {
		token, err = cfg.OptionalToken()
		if err != nil {
			return err
		}
	}

	var localAdmin web.LocalAdmin
	if isLoopback {
		localAdmin = &cliLocalAdmin{
			customPath: cfgFile,
			db:         localDB,
			remote:     remoteClient,
			mode:       cfg.Mode,
		}
	}

	publicURL := cfg.Server.PublicURL
	if isLoopback && cfg.Server.Cert == "" {
		// 纯本机回环 HTTP 访问不继承公网 HTTPS public_url，避免强制下发 Secure Cookie。
		publicURL = ""
	}

	handler, err := web.NewHandler(web.Options{
		Caller:            backend,
		State:             state,
		Mode:              cfg.Mode,
		StaticToken:       token,
		PublicURL:         publicURL,
		TrustedProxies:    proxies,
		ForceSecureCookie: cfg.Server.Cert != "",
		LocalMode:         isLoopback,
		LocalAdmin:        localAdmin,
		StaticFS:          webui.FS(),
		Logger:            rootLogger.With("component", "web"),
	})
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	defer ln.Close()

	scheme := "http"
	if cfg.Server.Cert != "" {
		scheme = "https"
	}
	baseURL := fmt.Sprintf("%s://%s", scheme, ln.Addr().String())
	openURL := baseURL
	if isLoopback {
		code, err := handler.IssueBootstrapCode()
		if err != nil {
			return err
		}
		openURL = baseURL + "/auth/local?code=" + code
		fmt.Fprintf(stdout, "Learning Wiki Web（本机模式）已启动：%s\n", openURL)
	} else {
		fmt.Fprintf(stdout, "Learning Wiki Web 已启动：%s\n", baseURL)
	}
	// 仅向 stderr 记录监听地址与模式元信息，绝不记录含一次性登录码的 openURL。
	serverLogger.LogAttrs(ctx, slog.LevelInfo, "web server listening",
		slog.String("listen", ln.Addr().String()),
		slog.Bool("tls", cfg.Server.Cert != ""),
		slog.Bool("local_mode", isLoopback),
		slog.String("mode", cfg.Mode),
		slog.String("version", buildinfo.Version),
	)
	if !noOpen && isLoopback {
		go openBrowser(openURL)
	}

	srv := &http.Server{
		Handler:           handler,
		ErrorLog:          logging.NewStdErrorLogger(serverLogger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	done := make(chan error, 1)
	go func() {
		if cfg.Server.Cert != "" {
			done <- srv.ServeTLS(ln, cfg.Server.Cert, cfg.Server.Key)
		} else {
			done <- srv.Serve(ln)
		}
	}()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		serverLogger.LogAttrs(ctx, slog.LevelError, "web server exited", slog.String("error", err.Error()))
		return err
	case <-ctx.Done():
		serverLogger.LogAttrs(context.Background(), slog.LevelInfo, "web server shutting down")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdown)
		if err != nil {
			serverLogger.LogAttrs(context.Background(), slog.LevelError, "web server shutdown failed", slog.String("error", err.Error()))
			return err
		}
		serverLogger.LogAttrs(context.Background(), slog.LevelInfo, "web server stopped")
		return nil
	}
}

func openBrowser(target string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	_ = cmd.Start()
}
