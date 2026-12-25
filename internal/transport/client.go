package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
)

type bearer string

// RoundTrip 仅在请求副本上添加凭据，保留 SDK 原始请求。
func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(req)
}

// Client 持有一次远程 CLI 操作所需的 MCP 会话。
type Client struct{ session *mcp.ClientSession }

// Connect 使用已校验的远程配置握手，禁止重定向转发凭据。
func Connect(ctx context.Context, c config.Config) (*Client, error) {
	token, err := c.Token()
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "learningwiki-cli", Version: buildinfo.Version}, nil)
	httpClient := &http.Client{Timeout: 30 * time.Second, Transport: bearer(token), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: c.Remote.URL, HTTPClient: httpClient}, nil)
	if err != nil {
		return nil, err
	}
	return &Client{session}, nil
}

// Close 结束远程会话。
func (c *Client) Close() error { return c.session.Close() }

// Check 只执行工具发现，不读写学习记录。
func (c *Client) Check(ctx context.Context) error {
	_, err := c.session.ListTools(ctx, nil)
	return err
}

// Call 只返回结构化结果。远程不支持事务预览，拒绝回退为真实写入。
func (c *Client) Call(ctx context.Context, name string, args json.RawMessage, dry bool) (any, error) {
	if dry {
		return nil, domain.Invalid("dry_run", "远程不支持 --dry-run")
	}
	result, err := c.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, err
	}
	if result.IsError {
		b, _ := json.Marshal(result.StructuredContent)
		var problem domain.Problem
		if json.Unmarshal(b, &problem) == nil && problem.Code != "" {
			return nil, &problem
		}
		return nil, errors.New("远程工具调用失败")
	}
	if result.StructuredContent == nil {
		return nil, errors.New("远程响应缺少结构化结果")
	}
	return result.StructuredContent, nil
}
