package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/mod/semver"

	"learningwiki/internal/buildinfo"
)

// UpdateStatus 是进程内的快照。检查发布清单和替换程序共用一个任务槽。
type UpdateStatus struct {
	Phase       string     `json:"phase" enum:"idle,checking,available,up_to_date,development,downloading,verifying,installing,restart_pending,failed"`
	Running     string     `json:"running_version"`
	Installed   string     `json:"installed_version,omitempty"`
	Latest      string     `json:"latest_version,omitempty"`
	CheckedAt   *time.Time `json:"checked_at,omitempty"`
	Development bool       `json:"development"`
	CanUpdate   bool       `json:"can_update"`
	// CanRestart 由 Web 层按运行模式与重启能力填充。
	CanRestart      bool   `json:"can_restart"`
	RestartRequired bool   `json:"restart_required"`
	Reason          string `json:"disabled_reason,omitempty"`
	Downloaded      int64  `json:"downloaded_bytes,omitempty"`
	Total           int64  `json:"total_bytes,omitempty"`
	Error           string `json:"error,omitempty"`
}

// Manager 持有当前服务的任务和启动时解析的程序路径。
type Manager struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	u      updater
	busy   bool
	status UpdateStatus
	file   os.FileInfo
}

// NewManager 创建进程内更新管理器；allow 控制是否允许执行自更新安装。
func NewManager(ctx context.Context, allow bool) *Manager {
	u, err := newUpdater()
	if err != nil {
		u.current = buildinfo.Version
	}
	return newManager(ctx, u, allow)
}

func newManager(ctx context.Context, u updater, allow bool) *Manager {
	ctx, cancel := context.WithCancel(ctx)
	s := UpdateStatus{Running: u.current, Phase: "idle", Development: !valid(u.current)}
	_, err := installation(u.path)
	switch {
	case s.Development:
		s.Reason = "开发构建请从源码重新编译。"
	case !allow:
		s.Reason = "请通过服务原有的部署方式更新。"
	case err != nil || filepath.Base(u.path) != executableName:
		s.Reason = "未找到匹配的安装记录，请按原安装方式更新。"
	default:
		s.Installed = u.current
	}
	m := &Manager{ctx: ctx, cancel: cancel, u: u, status: s}
	if s.Installed != "" {
		m.file, _ = os.Lstat(u.path)
	}
	return m
}

// Close 取消进行中的更新任务并等待后台协程退出。
func (m *Manager) Close() {
	m.mu.Lock()
	m.cancel()
	m.mu.Unlock()
	m.wg.Wait()
}

// Status 返回当前更新状态快照，必要时同步外部 CLI 替换后的已安装版本。
func (m *Manager) Status() UpdateStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshInstalled()
	return m.status
}

// 仅在脚本托管的程序被外部 CLI 替换时试读新版，普通轮询只比较文件身份。
func (m *Manager) refreshInstalled() {
	if m.busy || m.file == nil || m.ctx.Err() != nil {
		return
	}
	info, err := os.Lstat(m.u.path)
	if err != nil || !info.Mode().IsRegular() || os.SameFile(m.file, info) {
		return
	}
	lock, err := lockInstall(m.u.path)
	if err != nil {
		return
	}
	defer func() { _ = lock.Close() }()
	v := installedVersion(m.ctx, m.u.path)
	s := &m.status
	s.Installed = v
	if v == "" {
		s.CanUpdate = false
		s.RestartRequired = false
		s.Phase = "failed"
		s.Error = "无法确认已安装版本，请检查程序文件。"
		return
	}
	m.file = info
	if semver.Compare("v"+v, "v"+s.Running) > 0 {
		s.Phase = "restart_pending"
		s.RestartRequired = true
		s.CanUpdate = false
		s.Error = ""
	} else if s.RestartRequired {
		s.Phase = "idle"
		s.RestartRequired = false
	}
}

// Check 启动后台版本检查任务；auto 为 true 且 24 小时内已检查过时直接返回缓存状态。
func (m *Manager) Check(auto bool) (UpdateStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshInstalled()
	if err := m.canStartLocked(); err != nil {
		return m.status, err
	}
	if auto && m.status.CheckedAt != nil && time.Since(*m.status.CheckedAt) < 24*time.Hour {
		return m.status, nil
	}
	return m.launchLocked("")
}

// Install 启动后台更新安装任务，target 必须与最近一次检查确认的最新版本一致。
func (m *Manager) Install(target string) (UpdateStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshInstalled()
	if err := m.canStartLocked(); err != nil {
		return m.status, err
	}
	if target == "" || !m.status.CanUpdate || target != m.status.Latest {
		return m.status, errors.New("请重新检查可用版本")
	}
	return m.launchLocked(target)
}

func (m *Manager) canStartLocked() error {
	if m.busy || m.status.RestartRequired || m.ctx.Err() != nil {
		return errors.New("任务正在进行或等待重启")
	}
	return nil
}

func (m *Manager) launchLocked(target string) (UpdateStatus, error) {
	if m.u.client == nil {
		return m.status, errors.New("无法确定程序路径")
	}
	m.busy = true
	m.status.Phase = "checking"
	m.status.Error = ""
	m.status.CanUpdate = false
	m.wg.Add(1)
	go m.run(target)
	return m.status, nil
}

func (m *Manager) run(target string) {
	defer m.wg.Done()
	u := m.u
	u.expected = target
	u.progress = func(phase string, n, total int64) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.status.Phase = phase
		m.status.Downloaded = n
		m.status.Total = total
	}
	r, err := u.run(m.ctx, "", target == "")
	m.mu.Lock()
	defer m.mu.Unlock()
	m.busy = false
	s := &m.status
	s.Downloaded = 0
	s.Total = 0
	if err != nil {
		phase := s.Phase
		s.Phase = "failed"
		s.Error = "检查失败，请确认能访问 GitHub 后重试。"
		if target != "" {
			switch phase {
			case "verifying":
				s.Error = "安装包校验失败，请重新检查更新。"
			case "installing":
				s.Error = "程序验证或替换失败，请检查文件权限及其他进程占用。"
			case "checking":
				s.Error = "无法确认目标版本或锁定安装记录，请重新检查。"
			default:
				s.Error = "安装失败，请检查网络和安装权限后重新检查。"
			}
		}
		return
	}
	now := time.Now().UTC()
	s.CheckedAt = &now
	s.Latest = r.Target
	switch {
	case r.Updated:
		s.Phase = "restart_pending"
		s.Installed = r.Target
		m.file, _ = os.Lstat(m.u.path)
		s.RestartRequired = true
	case r.Development:
		s.Phase = "development"
	case r.Available:
		s.Phase = "available"
		s.CanUpdate = s.Reason == ""
	default:
		s.Phase = "up_to_date"
	}
}

// Restart 在验证安装版本时持有安装锁，避免与 CLI 更新交叉。
func (m *Manager) Restart(ctx context.Context, request func(string) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshInstalled()
	if !m.status.RestartRequired {
		return errors.New("没有等待重启的更新")
	}
	lock, err := lockInstall(m.u.path)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err = verify(ctx, m.u.path, m.status.Installed); err != nil {
		return err
	}
	if !request(m.u.path) {
		return errors.New("重启已在进行")
	}
	return nil
}
