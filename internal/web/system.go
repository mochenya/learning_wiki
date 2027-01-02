package web

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"learningwiki/internal/buildinfo"
	"learningwiki/internal/domain"
	"learningwiki/internal/update"
)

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
		return huma.Operation{
			OperationID:   id,
			Method:        method,
			Path:          "/system/" + path,
			Summary:       summary,
			Tags:          []string{"System"},
			DefaultStatus: status,
			Errors: []int{
				http.StatusUnauthorized,
				http.StatusForbidden,
				http.StatusConflict,
				http.StatusServiceUnavailable,
			},
		}
	}
	huma.Register(api, op("system-info", http.MethodGet, "info", "读取当前 Web 服务构建信息"), func(context.Context, *struct{}) (*bodyOutput[buildinfo.BuildInfo], error) {
		return &bodyOutput[buildinfo.BuildInfo]{Body: buildinfo.Current()}, nil
	})
	huma.Register(api, op("update-status", http.MethodGet, "update", "读取更新进度和重启状态"), func(ctx context.Context, _ *struct{}) (*bodyOutput[update.UpdateStatus], error) {
		if h.opts.Updates == nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "SERVICE_UNAVAILABLE", Message: "更新服务未启用"})
		}
		return h.updateOutput(h.opts.Updates.Status()), nil
	})
	huma.Register(api, op("check-update", http.MethodPost, "update/check", "检查最新稳定版"), func(ctx context.Context, in *checkInput) (*bodyOutput[update.UpdateStatus], error) {
		if h.opts.Updates == nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "SERVICE_UNAVAILABLE", Message: "更新服务未启用"})
		}
		s, err := h.opts.Updates.Check(in.Auto)
		if err != nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "CONFLICT", Message: err.Error()})
		}
		return h.updateOutput(s), nil
	})
	huma.Register(api, op("install-update", http.MethodPost, "update", "安装已确认的最新稳定版"), func(ctx context.Context, in *installInput) (*bodyOutput[update.UpdateStatus], error) {
		if in.Body.Expected == "" {
			return nil, h.toHumaError(ctx, domain.Invalid("expected_version", "缺少目标版本"))
		}
		if h.opts.Updates == nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "SERVICE_UNAVAILABLE", Message: "更新服务未启用"})
		}
		s, err := h.opts.Updates.Install(in.Body.Expected)
		if err != nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "CONFLICT", Message: err.Error()})
		}
		h.logger.InfoContext(ctx, "管理员启动程序更新", "version", in.Body.Expected)
		return h.updateOutput(s), nil
	})
	huma.Register(api, op("restart-web", http.MethodPost, "restart", "重启已安装更新的本机 Web 服务"), func(ctx context.Context, _ *struct{}) (*bodyOutput[update.UpdateStatus], error) {
		if !h.canRestart() || h.opts.Updates == nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "FORBIDDEN", Message: "仅支持本机独立 Web 重启"})
		}
		if err := h.opts.Updates.Restart(ctx, h.opts.Life.Request); err != nil {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "CONFLICT", Message: "无法重启，请检查安装版本或手动启动"})
		}
		return h.updateOutput(h.opts.Updates.Status()), nil
	})
}

func (h *Handler) canRestart() bool {
	return h.opts.LocalMode && h.opts.LocalAdmin != nil && h.opts.Life != nil
}

func (h *Handler) updateOutput(s update.UpdateStatus) *bodyOutput[update.UpdateStatus] {
	s.CanRestart = h.canRestart() && s.RestartRequired
	return &bodyOutput[update.UpdateStatus]{Body: s}
}
