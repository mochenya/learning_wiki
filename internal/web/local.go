package web

import (
	"context"
	"strings"

	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/webstate"
)

// LocalConfigBody 描述本机配置读取结果（不含明文 Token）。
type LocalConfigBody struct {
	Path            string        `json:"path" doc:"当前生效的 config.toml 绝对路径"`
	Config          config.Config `json:"config" doc:"脱敏后的配置内容（仅包含凭据环境变量名或文件路径）"`
	RestartRequired bool          `json:"restart_required,omitempty" doc:"保存后为 true，提示监听地址、存储路径等启动项需重启生效"`
}

// LocalConfigOutput 包装本机配置响应。
type LocalConfigOutput struct {
	Body LocalConfigBody
}

// SaveLocalConfigInput 定义本机配置写入请求。
type SaveLocalConfigInput struct {
	Body config.Config
}

// LocalDoctorOutput 包装本机健康检查结果。
type LocalDoctorOutput struct {
	Body DoctorResult
}

// LocalBackupBody 定义本机备份目标路径。
type LocalBackupBody struct {
	Path string `json:"path" minLength:"1" doc:"目标快照路径，文件已存在时拒绝覆盖"`
}

// LocalBackupInput 定义本机备份输入。
type LocalBackupInput struct {
	Body LocalBackupBody
}

// LocalBackupOutput 包装本机备份结果。
type LocalBackupOutput struct {
	Body LocalBackupBody
}

func (h *Handler) opLocalGetConfig(ctx context.Context, _ *struct{}) (*LocalConfigOutput, error) {
	cfg, err := h.opts.LocalAdmin.LoadConfig()
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &LocalConfigOutput{
		Body: LocalConfigBody{
			Path:   h.opts.LocalAdmin.ConfigPath(),
			Config: cfg,
		},
	}, nil
}

func (h *Handler) opLocalSaveConfig(ctx context.Context, input *SaveLocalConfigInput) (*LocalConfigOutput, error) {
	ai := authFromContext(ctx)
	if err := h.opts.LocalAdmin.SaveConfig(input.Body); err != nil {
		return nil, h.toHumaError(ctx, domain.Invalid("config", err.Error()))
	}
	saved, err := h.opts.LocalAdmin.LoadConfig()
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	h.recordAuthEvent(ctx, webstate.AuthEvent{
		Event:     "settings_updated",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: ai.Session.ID,
		Detail:    "local config.toml updated",
	}, h.now())
	return &LocalConfigOutput{
		Body: LocalConfigBody{
			Path:            h.opts.LocalAdmin.ConfigPath(),
			Config:          saved,
			RestartRequired: true,
		},
	}, nil
}

func (h *Handler) opLocalDoctor(ctx context.Context, _ *struct{}) (*LocalDoctorOutput, error) {
	res, err := h.opts.LocalAdmin.Doctor(ctx)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &LocalDoctorOutput{Body: res}, nil
}

func (h *Handler) opLocalBackup(ctx context.Context, input *LocalBackupInput) (*LocalBackupOutput, error) {
	target := strings.TrimSpace(input.Body.Path)
	if target == "" {
		return nil, h.toHumaError(ctx, domain.Invalid("path", "请指定备份目标文件路径"))
	}
	if err := h.opts.LocalAdmin.Backup(ctx, target); err != nil {
		return nil, h.toHumaError(ctx, domain.Invalid("path", err.Error()))
	}
	return &LocalBackupOutput{Body: LocalBackupBody{Path: target}}, nil
}
