package lifecycle

import (
	"context"
	"testing"
)

func TestRestartIntent(t *testing.T) {
	parent, stop := context.WithCancel(t.Context())
	defer stop()
	ctx, c := New(parent)
	defer c.Close()
	if !c.Request("test") || ctx.Err() == nil || parent.Err() != nil || c.Request("again") {
		t.Fatal("请求应只取消服务一次")
	}
	stop()
	if err := c.Finish(parent); err != nil {
		t.Fatal("外部退出信号应阻止重启", err)
	}
}
