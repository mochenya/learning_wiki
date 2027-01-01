package web

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"learningwiki/internal/buildinfo"
	"learningwiki/internal/update"
)

type systemInfoOutput struct{ Body buildinfo.BuildInfo }
type updateOutput struct{ Body update.UpdateStatus }
type checkInput struct {
	Auto bool `query:"auto"`
}
type installInput struct {
	Body struct {
		Expected string `json:"expected_version" minLength:"1" maxLength:"64"`
	}
}

func (h *Handler) registerSystem(api huma.API) {
	op := func(id, method, path, summary string) huma.Operation {
		status := http.StatusOK
		if method == http.MethodPost {
			status = http.StatusAccepted
		}
		return huma.Operation{OperationID: id, Method: method, Path: "/system/" + path, Summary: summary, Tags: []string{"System"}, DefaultStatus: status, Errors: []int{401, 403, 409, 503}}
	}
	huma.Register(api, op("system-info", "GET", "info", "读取当前 Web 服务构建信息"), func(context.Context, *struct{}) (*systemInfoOutput, error) {
		return &systemInfoOutput{buildinfo.Current()}, nil
	})
	huma.Register(api, op("update-status", "GET", "update", "读取更新进度和重启状态"), func(context.Context, *struct{}) (*updateOutput, error) {
		if h.opts.Updates == nil {
			return nil, huma.Error503ServiceUnavailable("更新服务未启用")
		}
		return h.updateOutput(h.opts.Updates.Status()), nil
	})
	huma.Register(api, op("check-update", "POST", "update/check", "检查最新稳定版"), func(ctx context.Context, in *checkInput) (*updateOutput, error) {
		return h.startUpdate(ctx, "", in.Auto)
	})
	huma.Register(api, op("install-update", "POST", "update", "安装已确认的最新稳定版"), func(ctx context.Context, in *installInput) (*updateOutput, error) {
		if in.Body.Expected == "" {
			return nil, huma.Error400BadRequest("缺少目标版本")
		}
		return h.startUpdate(ctx, in.Body.Expected, false)
	})
	huma.Register(api, op("restart-web", "POST", "restart", "重启已安装更新的本机 Web 服务"), func(ctx context.Context, _ *struct{}) (*updateOutput, error) {
		if !h.canRestart() || h.opts.Updates == nil {
			return nil, huma.Error403Forbidden("仅支持本机独立 Web 重启")
		}
		if err := h.opts.Updates.Restart(ctx, h.opts.Life.Request); err != nil {
			return nil, huma.Error409Conflict("无法重启，请检查安装版本或手动启动")
		}
		return h.updateOutput(h.opts.Updates.Status()), nil
	})
}

func (h *Handler) canRestart() bool {
	return h.opts.LocalMode && h.opts.LocalAdmin != nil && h.opts.Life != nil
}

func (h *Handler) updateOutput(s update.UpdateStatus) *updateOutput {
	s.CanRestart = h.canRestart() && s.RestartRequired
	return &updateOutput{s}
}

func (h *Handler) startUpdate(ctx context.Context, target string, auto bool) (*updateOutput, error) {
	if h.opts.Updates == nil {
		return nil, huma.Error503ServiceUnavailable("更新服务未启用")
	}
	s, err := h.opts.Updates.Start(target, auto)
	if err != nil {
		return nil, huma.Error409Conflict(err.Error())
	}
	if target != "" {
		h.logger.InfoContext(ctx, "管理员启动程序更新", "version", target)
	}
	return h.updateOutput(s), nil
}
