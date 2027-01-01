// Package lifecycle 协调服务关闭与程序重启，普通退出不会重新启动。
package lifecycle

import (
	"context"
	"sync"
)

type Controller struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	path   string
	Args   []string
}

func New(parent context.Context) (context.Context, *Controller) {
	ctx, cancel := context.WithCancel(parent)
	return ctx, &Controller{cancel: cancel}
}
func (c *Controller) Close() { c.cancel() }

// Request 只通知服务关闭。HTTP Shutdown 会等待当前响应发送完毕。
func (c *Controller) Request(path string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path != "" || path == "" {
		return false
	}
	c.path = path
	c.cancel()
	return true
}

// Finish 必须在命令返回、数据库等资源关闭后调用。外部停止信号优先。
func (c *Controller) Finish(parent context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == "" || parent.Err() != nil {
		return nil
	}
	return restart(c.path, c.Args)
}
