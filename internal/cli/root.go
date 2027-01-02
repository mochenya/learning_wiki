// Package cli 负责命令行交互和本地、远程用例的选择。
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"learningwiki/internal/app"
	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/lifecycle"
	"learningwiki/internal/sqlite"
	"learningwiki/internal/transport"
	"learningwiki/internal/update"
)

type options struct {
	life *lifecycle.Controller
	file string
	json bool
}

// Run 执行一次命令，结果和诊断信息分别写入 stdout 与 stderr。
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	var opts options

	root := &cobra.Command{Use: "learningwiki", Short: "检索、记录和回顾个人学习经历", SilenceErrors: true, SilenceUsage: true}
	root.Version = buildinfo.Version
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.PersistentFlags().StringVar(&opts.file, "config", "", "配置文件路径")
	root.PersistentFlags().BoolVar(&opts.json, "json", false, "返回 JSON")
	groups := map[string]*cobra.Command{"": root}
	for _, name := range []string{"concept", "session", "doubt", "mcp", "config", "auth"} {
		groups[name] = &cobra.Command{Use: name}
		root.AddCommand(groups[name])
	}
	for _, def := range commands {
		cmd := &cobra.Command{Use: def.use, Short: def.help, Args: cobra.NoArgs}
		if strings.Contains(def.use, "<") {
			cmd.Args = cobra.ExactArgs(1)
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error { return opts.execute(cmd, args, def.action) }
		for _, f := range strings.Fields(def.flags) {
			switch f {
			case "check":
				cmd.Flags().Bool(f, false, "只检查版本，不安装")
			case "verbose":
				cmd.Flags().Bool(f, false, "显示构建时间、提交、Go 版本和目标平台")
			case "dry-run":
				cmd.Flags().Bool(f, false, "仅预览，不提交")
			case "no-open":
				cmd.Flags().Bool(f, false, "仅输出访问链接，不自动打开浏览器")
			case "limit":
				cmd.Flags().Int(f, 0, "最多返回条数")
			case "status":
				cmd.Flags().StringSlice(f, nil, "疑惑状态，可重复")
			default:
				cmd.Flags().String(f, "", stringFlagHelp(def.action, f))
			}
		}
		groups[def.group].AddCommand(cmd)
	}
	err := root.ExecuteContext(ctx)
	if opts.life != nil {
		opts.life.Close()
		if err == nil {
			err = opts.life.Finish(ctx)
		}
	}
	if err != nil {
		if opts.json {
			var p *domain.Problem
			if !errors.As(err, &p) {
				p = &domain.Problem{Code: "CLI_ERROR", Message: err.Error()}
			}
			_ = json.NewEncoder(stderr).Encode(p)
		} else {
			_, _ = fmt.Fprintln(stderr, err)
		}
	}
	return err
}

func (o *options) execute(cmd *cobra.Command, args []string, action string) error {
	ctx := cmd.Context()
	show := func(v any) error { return display(cmd.OutOrStdout(), action, v, o.json) }
	switch action {
	case "update":
		return o.runUpdate(cmd, show)
	case "version":
		return o.runVersion(cmd, show)
	case "generate":
		return show(config.Generate())
	case "path":
		path, err := config.Path(o.file)
		if err != nil {
			return err
		}
		return show(path)
	case "init":
		return o.runInit(ctx, show)
	}
	cfg, err := config.Load(o.file)
	if err != nil {
		return err
	}
	if action == "show" {
		cfg.Auth.Env = cfg.TokenEnv()
		return show(cfg)
	}
	if cfg.Mode == "remote" {
		return o.runRemote(cmd, args, action, cfg, show)
	}
	return o.runLocal(cmd, args, action, cfg, show)
}

func (o *options) runUpdate(cmd *cobra.Command, show func(any) error) error {
	target, _ := cmd.Flags().GetString("to")
	check, _ := cmd.Flags().GetBool("check")
	if cmd.Flags().Changed("to") && target == "" {
		return errors.New("--to 需要版本号")
	}
	result, err := update.Run(cmd.Context(), target, check)
	if err != nil {
		return err
	}
	if o.json {
		return show(result)
	}
	if result.Development {
		return show(fmt.Sprintf("当前为开发版 %s，目标发布版 %s，请用原安装方式更新。", result.Current, result.Target))
	}
	if result.Updated {
		return show(fmt.Sprintf("已更新 %s → %s。请重启正在运行的 Learning Wiki Web 和 MCP 服务。", result.Current, result.Target))
	}
	if result.Available {
		return show(fmt.Sprintf("可更新 %s → %s，运行 learningwiki update --to %s", result.Current, result.Target, result.Target))
	}
	return show(fmt.Sprintf("当前 %s，目标 %s，无需升级。", result.Current, result.Target))
}

func (o *options) runVersion(cmd *cobra.Command, show func(any) error) error {
	verbose, _ := cmd.Flags().GetBool("verbose")
	if !verbose {
		return show(buildinfo.Version)
	}
	info := buildinfo.Current()
	if o.json {
		return show(info)
	}
	msg := fmt.Sprintf("Learning Wiki %s\nCommit: %s\nGo: %s\nPlatform: %s/%s", info.Version, info.Commit, info.GoVersion, info.OS, info.Arch)
	if info.BuildTime != "" {
		msg += "\nBuilt: " + info.BuildTime
	}
	return show(msg)
}

func (o *options) runInit(ctx context.Context, show func(any) error) error {
	if err := ensureDefaultConfig(o.file); err != nil {
		return err
	}
	cfg, err := config.Load(o.file)
	if err != nil {
		return err
	}
	if cfg.Mode == "remote" {
		return errors.New("该命令仅支持 local 模式")
	}
	db, err := openLocalDB(ctx, cfg.Storage.Path, true)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return show(cfg.Storage.Path)
}

func ensureDefaultConfig(customPath string) error {
	path, err := config.Path(customPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return err
	}
	_, writeErr := f.WriteString("mode = \"local\"\n")
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func openLocalDB(ctx context.Context, path string, create bool) (*sqlite.Store, error) {
	db, err := sqlite.Open(ctx, path, create)
	if err != nil {
		return nil, fmt.Errorf("无法打开本地学习库，请检查路径和版本，新库请先运行 learningwiki init: %w", err)
	}
	return db, nil
}

func (o *options) runRemote(cmd *cobra.Command, args []string, action string, cfg config.Config, show func(any) error) error {
	switch action {
	case "backup", "stdio", "http":
		return errors.New("该命令仅支持 local 模式")
	}
	if cmd.Flags().Changed("dry-run") {
		return domain.Invalid("dry_run", "远程不支持 --dry-run")
	}
	ctx := cmd.Context()
	client, err := transport.Connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if action == "doctor" {
		if err = client.Check(ctx); err != nil {
			return err
		}
		return show("remote OK")
	}
	return o.runBackend(cmd, args, action, cfg, client, nil, client, show)
}

func (o *options) runLocal(cmd *cobra.Command, args []string, action string, cfg config.Config, show func(any) error) error {
	ctx := cmd.Context()
	db, err := openLocalDB(ctx, cfg.Storage.Path, false)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	switch action {
	case "doctor":
		if err = db.Check(ctx); err != nil {
			return err
		}
		return show("local OK")
	case "backup":
		if err = db.Backup(ctx, args[0]); err != nil {
			return err
		}
		return show(args[0])
	}
	service, err := app.New(db)
	if err != nil {
		return err
	}
	switch action {
	case "stdio":
		logger, err := newStdioLogger(cfg, cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		return transport.Server(service, transport.ServerOptions{Logger: logger.With("component", "mcp")}).Run(ctx, &mcp.StdioTransport{})
	case "http":
		return serveMCPHTTP(ctx, cfg, service, db, cmd.ErrOrStderr())
	}
	return o.runBackend(cmd, args, action, cfg, service, db, nil, show)
}

func (o *options) runBackend(
	cmd *cobra.Command,
	args []string,
	action string,
	cfg config.Config,
	backend app.Caller,
	localDB *sqlite.Store,
	remoteClient *transport.Client,
	show func(any) error,
) error {
	ctx := cmd.Context()
	if action == "web" {
		listen, _ := cmd.Flags().GetString("listen")
		noOpen, _ := cmd.Flags().GetBool("no-open")
		ctx, o.life = lifecycle.New(ctx)
		return runWebCommand(ctx, o.life, cfg, o.file, backend, localDB, remoteClient, listen, noOpen, cmd.OutOrStdout(), cmd.ErrOrStderr())
	}
	if action == "tree" {
		all, err := app.ConceptTree(ctx, backend)
		if err != nil {
			return err
		}
		return show(all)
	}
	raw, err := request(cmd, args, action)
	if err != nil {
		return err
	}
	dry, _ := cmd.Flags().GetBool("dry-run")
	value, err := backend.Call(ctx, action, raw, dry)
	if err != nil {
		return err
	}
	return show(value)
}
