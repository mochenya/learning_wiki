package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const sourceFlags = "provider source-url source-session-id "

var commands = []struct{ group, use, action, flags, help string }{
	{"", "context <query>", "get_context", sourceFlags + "limit", "召回历史思考和相关概念"},
	{"session", "list", "list_sessions", sourceFlags + "query concept from to limit cursor", "浏览学习时间线"},
	{"session", "get <id>", "get_session", "", "查看完整学习记录"},
	{"session", "upsert", "upsert_session", "file dry-run", "新建或续写学习记录"},
	{"concept", "list", "find_concepts", "parent level limit cursor", "浏览概念目录"},
	{"concept", "find <query>", "find_concepts", "parent level limit cursor", "按标题、ID 或别名搜索"},
	{"concept", "get <id>", "get_concept", "", "查看专题与反链"},
	{"concept", "tree", "tree", "", "展开概念树"},
	{"concept", "upsert", "upsert_concept", "file", "批量维护专题"},
	{"doubt", "list", "list_doubts", "concept status limit cursor", "查看疑惑和依据"},
	{"", "init", "init", "", "初始化本地库"},
	{"", "doctor", "doctor", "", "检查数据库或远程连接"},
	{"", "backup <path>", "backup", "", "备份到新文件"},
	{"", "version", "version", "verbose", "查看版本"},
	{"", "update", "update", "check to", "检查或更新官方安装的 CLI"},
	{"config", "path", "path", "", "查看配置路径"},
	{"config", "show", "show", "", "显示当前配置"},
	{"auth", "generate", "generate", "", "生成新凭据，不修改配置"},
	{"mcp", "stdio", "stdio", "", "启动本地 MCP"},
	{"mcp", "http", "http", "", "启动 MCP HTTP 服务"},
	{"", "web", "web", "listen no-open", "启动本机 Web 界面和 API 服务"},
}

var flagHelp = map[string]string{
	"file":              "JSON 文件，默认从 stdin 读取",
	"concept":           "概念 ID（含后代）",
	"parent":            "直接父级 ID",
	"level":             "domain 或 topic",
	"provider":          "来源平台",
	"source-url":        "对话链接",
	"source-session-id": "外部线程 ID",
	"query":             "关键词",
	"from":              "起点时间（含）",
	"to":                "终点时间（不含）",
	"update:to":         "指定发布版本，例如 0.1.1",
	"cursor":            "上一页返回的游标",
	"listen":            "监听地址，默认 127.0.0.1:8766（指定 127.0.0.1:0 自动分配空闲端口）",
}

func stringFlagHelp(action, name string) string {
	if help, ok := flagHelp[action+":"+name]; ok {
		return help
	}
	return flagHelp[name]
}

func request(cmd *cobra.Command, args []string, action string) (json.RawMessage, error) {
	flags := cmd.Flags()
	if strings.HasPrefix(action, "upsert_") {
		in := cmd.InOrStdin()
		file, _ := flags.GetString("file")
		if file != "" && file != "-" {
			f, err := os.Open(file)
			if err != nil {
				return nil, err
			}
			defer func() { _ = f.Close() }()
			in = f
		}
		raw, err := io.ReadAll(in)
		if err != nil {
			return nil, err
		}
		if !json.Valid(raw) {
			return nil, errors.New("请输入单个 JSON 对象")
		}
		return raw, nil
	}
	params := map[string]any{}
	src := map[string]string{}
	if len(args) > 0 {
		key := "query"
		if action == "get_session" || action == "get_concept" {
			key = "id"
		}
		params[key] = args[0]
	}
	flags.Visit(func(f *pflag.Flag) {
		k, v := f.Name, f.Value.String()
		switch k {
		case "provider":
			src[k] = v
		case "source-session-id":
			src["session_id"] = v
		case "source-url":
			src["url"] = v
		case "concept", "parent":
			params[k+"_id"] = v
		case "limit":
			params[k], _ = flags.GetInt(k)
		case "status":
			params[k], _ = flags.GetStringSlice(k)
		case "query", "from", "to", "level", "cursor":
			params[k] = v
		}
	})
	if len(src) > 0 {
		params["source"] = src
	}
	return json.Marshal(params)
}
