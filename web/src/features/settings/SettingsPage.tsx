import { omitUndefined } from '@/lib/omitUndefined';
import { useQuery } from '@tanstack/react-query';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import {
  Check,
  ChevronDown,
  Laptop,
  LogOut,
  Pencil,
  ShieldAlert,
  Stethoscope,
  Trash2,
} from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, InsetPanel } from '@/components/ui/card';
import { Input, Textarea } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { metaQueryOptions, useLogoutMutation, type MetaInfo } from '@/features/auth/queries';
import { cn } from '@/lib/cn';
import { formatDateTime } from '@/lib/format';
import {
  authSessionsQueryOptions,
  localConfigQueryOptions,
  useCreateBackupMutation,
  usePatchWebSettingsMutation,
  useRenameAuthSessionMutation,
  useRevokeAuthSessionMutation,
  useRevokeOtherSessionsMutation,
  useRunDoctorMutation,
  useSaveLocalConfigMutation,
  webSettingsQueryOptions,
  type LocalConfigModel,
  type WebSettings,
} from './queries';
import { OAuthSettingsSection } from './oauth/OAuthSettingsSection';

import { SystemSection } from './system/SystemSection';
type SettingsSection = 'system' | 'oauth' | 'site' | 'devices' | 'local';

/**
 * 站点与系统设置页（/settings）。
 * 左侧按功能分组切换，右侧为圆角纸面设置卡片，根据运行模式动态展示本机配置与维护能力。
 */
export function SettingsPage() {
  const { data: meta } = useQuery(metaQueryOptions());
  const hash = useRouterState({ select: (s) => s.location.hash });
  const navigate = useNavigate();
  const section: SettingsSection =
    hash === 'system' || hash === 'devices' || hash === 'oauth' || hash === 'local' ? hash : 'site';

  const canManageLocal = Boolean(meta?.can_manage_config);
  const effectiveSection: SettingsSection =
    (section === 'local' && !canManageLocal) || (section === 'oauth' && !meta?.can_manage_oauth)
      ? 'site'
      : section;

  const sections: { id: SettingsSection; label: string }[] = [
    { id: 'site', label: '站点与访问' },
    { id: 'devices', label: '登录设备' },
    ...(meta?.can_manage_oauth ? [{ id: 'oauth' as const, label: 'OAuth 鉴权' }] : []),
    ...(canManageLocal ? [{ id: 'local' as const, label: '本机配置与维护' }] : []),
    { id: 'system', label: '关于与更新' },
  ];

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-4xl space-y-5">
        <header className="border-b border-line pb-4 pl-10 md:pl-0">
          <h1 className="font-serif text-2xl font-semibold text-pine">设置</h1>
          <p className="mt-1 text-sm text-ink-muted">管理站点展示、访问权限、登录设备与服务配置</p>
        </header>

        <div className="grid gap-6 md:grid-cols-[190px_minmax(0,1fr)] md:items-start">
          {/* 设置页内左侧二级分类 */}
          <nav className="flex flex-row gap-1.5 overflow-x-auto md:flex-col" aria-label="设置分类">
            {sections.map((item) => {
              const active = effectiveSection === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => void navigate({ to: '/settings', hash: item.id, replace: true })}
                  className={cn(
                    'shrink-0 rounded-xl border px-3.5 py-2.5 text-left text-sm font-medium transition-colors cursor-pointer',
                    active
                      ? 'border-sage/35 bg-sage-tint text-pine'
                      : 'border-transparent text-ink-muted hover:bg-surface hover:text-ink',
                  )}
                >
                  {item.label}
                </button>
              );
            })}
          </nav>

          {/* 右侧设置内容 */}
          <div className="min-w-0">
            {effectiveSection === 'system' ? (
              <SystemSection remote={meta?.mode === 'remote'} />
            ) : null}
            {effectiveSection === 'site' ? <SiteSettingsSection /> : null}
            {effectiveSection === 'devices' ? <DevicesSection /> : null}
            {effectiveSection === 'oauth' && meta?.can_manage_oauth ? (
              <OAuthSettingsSection />
            ) : null}
            {effectiveSection === 'local' && meta ? <LocalAdminSection meta={meta} /> : null}
          </div>
        </div>
      </div>
    </div>
  );
}

/**
 * 站点展示、访客权限与日志保留策略（保存后立即生效）。
 */
function SiteSettingsSection() {
  const query = useQuery(webSettingsQueryOptions());

  if (query.isLoading) {
    return (
      <Card className="space-y-4">
        <div className="h-6 w-40 animate-pulse rounded-lg bg-paper" />
        <div className="h-24 animate-pulse rounded-2xl bg-paper" />
      </Card>
    );
  }

  if (query.error || !query.data) {
    return (
      <Card className="border-rust/30 bg-rust-tint text-sm text-rust">
        {getErrorMessage(query.error, '加载站点设置失败')}
      </Card>
    );
  }

  return <SiteSettingsForm key={query.dataUpdatedAt} initial={query.data} />;
}

function SiteSettingsForm({ initial }: { initial: WebSettings }) {
  const patchMutation = usePatchWebSettingsMutation();
  const [draft, setDraft] = useState<WebSettings>(initial);
  const [savedNotice, setSavedNotice] = useState(false);

  const handleSave = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSavedNotice(false);
    try {
      await patchMutation.mutateAsync({
        site_title: draft.site_title.trim(),
        site_subtitle: draft.site_subtitle.trim(),
        allow_anonymous: draft.allow_anonymous,
        hide_source_locator: draft.hide_source_locator,
        robots_disallow: draft.robots_disallow,
        session_ttl_days: draft.session_ttl_days,
        access_log_enabled: draft.access_log_enabled,
        access_log_retention_days: draft.access_log_retention_days,
      });
      setSavedNotice(true);
    } catch {
      // 错误由 patchMutation.error 展示
    }
  };

  return (
    <form onSubmit={handleSave} className="space-y-4">
      <Card className="space-y-5">
        <div>
          <h2 className="font-serif text-lg font-semibold text-pine">站点信息</h2>
          <p className="mt-0.5 text-xs text-ink-muted">修改后立即生效，无需重启服务</p>
        </div>

        <div className="space-y-4">
          <div className="space-y-1.5">
            <label htmlFor="site-title" className="block text-sm font-medium text-ink">
              站点名称
            </label>
            <Input
              id="site-title"
              value={draft.site_title}
              maxLength={80}
              required
              onChange={(e) => setDraft({ ...draft, site_title: e.target.value })}
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor="site-subtitle" className="block text-sm font-medium text-ink">
              站点简介
            </label>
            <Input
              id="site-subtitle"
              value={draft.site_subtitle}
              maxLength={200}
              placeholder="可选，将显示在登录页标题下方"
              onChange={(e) => setDraft({ ...draft, site_subtitle: e.target.value })}
            />
          </div>
        </div>
      </Card>

      <Card className="divide-y divide-line">
        <div className="pb-4">
          <h2 className="font-serif text-lg font-semibold text-pine">访问与隐私</h2>
        </div>

        <SettingToggleRow
          title="允许访客只读浏览"
          description="开启后，未登录访客可进入知识库查看内容，但不能修改任何设置或数据"
          checked={draft.allow_anonymous}
          onCheckedChange={(checked) => setDraft({ ...draft, allow_anonymous: checked })}
        />

        <SettingToggleRow
          title="访客隐藏原始对话链接"
          description="在只读模式下隐藏外部对话地址与线程标识，仅保留来源平台名称"
          checked={draft.hide_source_locator}
          onCheckedChange={(checked) => setDraft({ ...draft, hide_source_locator: checked })}
        />

        <SettingToggleRow
          title="禁止搜索引擎收录"
          description="告知搜索引擎不要抓取本站点页面"
          checked={draft.robots_disallow}
          onCheckedChange={(checked) => setDraft({ ...draft, robots_disallow: checked })}
        />

        <div className="flex flex-col gap-2 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <div className="text-sm font-medium text-ink">登录有效天数</div>
            <div className="text-xs text-ink-muted">新登录设备的最长保持时间（1 至 90 天）</div>
          </div>
          <Input
            type="number"
            min={1}
            max={90}
            value={draft.session_ttl_days}
            onChange={(e) =>
              setDraft({
                ...draft,
                session_ttl_days: Number.parseInt(e.target.value || '14', 10),
              })
            }
            className="w-28 text-center font-mono"
          />
        </div>

        <SettingToggleRow
          title="记录访问日志"
          description="记录知识库的浏览请求，便于在「日志与审计」中查看"
          checked={draft.access_log_enabled}
          onCheckedChange={(checked) => setDraft({ ...draft, access_log_enabled: checked })}
        />

        <div className="flex flex-col gap-2 pt-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <div className="text-sm font-medium text-ink">访问日志保留天数</div>
            <div className="text-xs text-ink-muted">
              超过期限的访问记录会自动清理（1 至 365 天）
            </div>
          </div>
          <Input
            type="number"
            min={1}
            max={365}
            value={draft.access_log_retention_days}
            disabled={!draft.access_log_enabled}
            onChange={(e) =>
              setDraft({
                ...draft,
                access_log_retention_days: Number.parseInt(e.target.value || '30', 10),
              })
            }
            className="w-28 text-center font-mono"
          />
        </div>
      </Card>

      {patchMutation.error ? (
        <div className="rounded-2xl border border-rust/30 bg-rust-tint px-4 py-3 text-sm text-rust">
          {getErrorMessage(patchMutation.error, '保存设置失败')}
        </div>
      ) : null}

      <div className="flex items-center justify-end gap-3">
        {savedNotice ? (
          <span className="inline-flex items-center gap-1 text-sm text-sage">
            <Check className="h-4 w-4" />
            已保存并生效
          </span>
        ) : null}
        <Button type="submit" variant="primary" disabled={patchMutation.isPending}>
          {patchMutation.isPending ? '保存中...' : '保存设置'}
        </Button>
      </div>
    </form>
  );
}

/**
 * 活跃登录设备管理：改名、移除单个设备、移除其他全部设备、退出当前登录。
 */
function DevicesSection() {
  const navigate = useNavigate();
  const query = useQuery(authSessionsQueryOptions());
  const renameMutation = useRenameAuthSessionMutation();
  const revokeMutation = useRevokeAuthSessionMutation();
  const revokeOthersMutation = useRevokeOtherSessionsMutation();
  const logoutMutation = useLogoutMutation();

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState('');
  const [confirmKickOthers, setConfirmKickOthers] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);

  const items = query.data?.items ?? [];
  const otherCount = items.filter((item) => !item.current).length;

  const handleRenameSubmit = async (id: string) => {
    const trimmed = editingName.trim();
    if (!trimmed) {
      return;
    }
    setFeedback(null);
    try {
      await renameMutation.mutateAsync({ id, deviceName: trimmed });
      setEditingId(null);
      setFeedback('设备名称已更新');
    } catch {
      // 错误通过 mutation.error 显示
    }
  };

  const handleRevoke = async (id: string, isCurrent?: boolean) => {
    setFeedback(null);
    try {
      await revokeMutation.mutateAsync(id);
      if (isCurrent) {
        await navigate({ to: '/login', replace: true });
        return;
      }
      setFeedback('已移除该登录设备');
    } catch {
      // 错误通过 mutation.error 显示
    }
  };

  const handleKickOthers = async () => {
    setFeedback(null);
    try {
      const res = await revokeOthersMutation.mutateAsync();
      setConfirmKickOthers(false);
      setFeedback(`已移除其他 ${res.revoked} 台设备`);
    } catch {
      // 错误通过 mutation.error 显示
    }
  };

  const handleLogout = async () => {
    await logoutMutation.mutateAsync();
    await navigate({ to: '/login', replace: true });
  };

  const activeError =
    renameMutation.error ?? revokeMutation.error ?? revokeOthersMutation.error ?? query.error;

  return (
    <div className="space-y-4">
      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-serif text-lg font-semibold text-pine">已登录设备</h2>
            <p className="mt-0.5 text-xs text-ink-muted">
              可随时修改设备备注或移除不再使用的登录会话
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {otherCount > 0 ? (
              confirmKickOthers ? (
                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    variant="danger"
                    size="sm"
                    onClick={handleKickOthers}
                    disabled={revokeOthersMutation.isPending}
                  >
                    确认移除 {otherCount} 台
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => setConfirmKickOthers(false)}
                  >
                    取消
                  </Button>
                </div>
              ) : (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setConfirmKickOthers(true)}
                >
                  移除其他所有设备
                </Button>
              )
            ) : null}
            <Button
              type="button"
              variant="danger"
              size="sm"
              onClick={handleLogout}
              disabled={logoutMutation.isPending}
            >
              <LogOut className="h-3.5 w-3.5" />
              退出当前登录
            </Button>
          </div>
        </div>

        {activeError ? (
          <div className="rounded-xl border border-rust/30 bg-rust-tint px-3.5 py-2.5 text-xs text-rust">
            {getErrorMessage(activeError, '设备操作失败')}
          </div>
        ) : null}

        {feedback ? (
          <div className="rounded-xl border border-sage/30 bg-sage-tint px-3.5 py-2 text-xs text-pine">
            {feedback}
          </div>
        ) : null}

        {query.isLoading ? (
          <div className="space-y-2.5">
            <div className="h-24 animate-pulse rounded-2xl bg-paper" />
            <div className="h-24 animate-pulse rounded-2xl bg-paper" />
          </div>
        ) : items.length === 0 ? (
          <p className="py-6 text-center text-sm text-ink-muted">暂无活跃登录设备</p>
        ) : (
          <div className="space-y-3">
            {items.map((session) => {
              const isEditing = editingId === session.id;
              return (
                <InsetPanel key={session.id} className="space-y-2.5">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-1 items-center gap-2">
                      <Laptop className="h-4 w-4 shrink-0 text-pine" />
                      {isEditing ? (
                        <div className="flex flex-1 flex-wrap items-center gap-2">
                          <Input
                            value={editingName}
                            maxLength={64}
                            onChange={(e) => setEditingName(e.target.value)}
                            className="h-8 max-w-xs bg-surface text-sm"
                            autoFocus
                          />
                          <Button
                            type="button"
                            variant="primary"
                            size="sm"
                            onClick={() => void handleRenameSubmit(session.id)}
                            disabled={renameMutation.isPending || !editingName.trim()}
                          >
                            保存
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => setEditingId(null)}
                          >
                            取消
                          </Button>
                        </div>
                      ) : (
                        <>
                          <span className="truncate font-medium text-ink">
                            {session.device_name}
                          </span>
                          {session.current ? <Badge variant="sage">当前设备</Badge> : null}
                        </>
                      )}
                    </div>

                    {!isEditing ? (
                      <div className="flex shrink-0 items-center gap-1.5">
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setEditingId(session.id);
                            setEditingName(session.device_name);
                          }}
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          改名
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          className="hover:bg-rust-tint hover:text-rust"
                          onClick={() => void handleRevoke(session.id, session.current)}
                          disabled={revokeMutation.isPending}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          {session.current ? '退出' : '移除'}
                        </Button>
                      </div>
                    ) : null}
                  </div>

                  <div className="grid gap-1 text-xs text-ink-muted sm:grid-cols-2">
                    <div>
                      最近活跃：
                      <span className="font-mono">{formatDateTime(session.last_seen_at)}</span>
                    </div>
                    <div>
                      过期时间：
                      <span className="font-mono">{formatDateTime(session.expires_at)}</span>
                    </div>
                    <div>
                      最近 IP：<span className="font-mono">{session.last_ip}</span>
                      {session.created_ip !== session.last_ip ? (
                        <span className="ml-1.5 font-mono">（首次 {session.created_ip}）</span>
                      ) : null}
                    </div>
                    <div>
                      会话编号：<span className="font-mono">{session.id}</span>
                    </div>
                  </div>

                  {session.user_agent ? (
                    <div className="truncate font-mono text-[11px] text-ink-muted/85">
                      浏览器标识：{session.user_agent}
                    </div>
                  ) : null}
                </InsetPanel>
              );
            })}
          </div>
        )}
      </Card>
    </div>
  );
}

/**
 * 本机配置文件管理、状态诊断与数据库备份（仅本机回环模式显示）。
 */
function LocalAdminSection({ meta }: { meta: MetaInfo }) {
  const configQuery = useQuery(localConfigQueryOptions(true));
  const doctorMutation = useRunDoctorMutation();
  const backupMutation = useCreateBackupMutation();
  const [backupPath, setBackupPath] = useState('');

  const handleBackup = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const target = backupPath.trim();
    if (!target) {
      return;
    }
    try {
      await backupMutation.mutateAsync(target);
      setBackupPath('');
    } catch {
      // 错误通过 backupMutation.error 展示
    }
  };

  return (
    <div className="space-y-4">
      {/* 诊断与快照备份 */}
      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-serif text-lg font-semibold text-pine">状态诊断与备份</h2>
            <p className="mt-0.5 text-xs text-ink-muted">
              检查当前连接与数据库状态，或导出快照文件
            </p>
          </div>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => void doctorMutation.mutateAsync()}
            disabled={doctorMutation.isPending}
          >
            <Stethoscope className="h-3.5 w-3.5" />
            {doctorMutation.isPending ? '正在检查...' : '运行诊断'}
          </Button>
        </div>

        {doctorMutation.data ? (
          <div
            className={cn(
              'rounded-xl border px-3.5 py-2.5 text-xs',
              doctorMutation.data.ok
                ? 'border-sage/35 bg-sage-tint text-pine'
                : 'border-rust/35 bg-rust-tint text-rust',
            )}
          >
            {doctorMutation.data.ok ? '诊断通过：' : '诊断未通过：'}
            {doctorMutation.data.message}
          </div>
        ) : null}

        {doctorMutation.error ? (
          <div className="rounded-xl border border-rust/30 bg-rust-tint px-3.5 py-2.5 text-xs text-rust">
            {getErrorMessage(doctorMutation.error, '运行诊断失败')}
          </div>
        ) : null}

        {meta.mode === 'local' ? (
          <form onSubmit={handleBackup} className="space-y-2 border-t border-line pt-4">
            <label htmlFor="backup-path" className="block text-sm font-medium text-ink">
              创建本地数据库快照
            </label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <Input
                id="backup-path"
                value={backupPath}
                onChange={(e) => setBackupPath(e.target.value)}
                placeholder="输入新备份文件路径，例如：/home/user/wiki-backup.db"
                className="font-mono text-xs"
              />
              <Button
                type="submit"
                variant="outline"
                disabled={backupMutation.isPending || !backupPath.trim()}
              >
                {backupMutation.isPending ? '备份中...' : '创建备份'}
              </Button>
            </div>
            {backupMutation.data ? (
              <p className="text-xs text-sage">已成功备份至：{backupMutation.data.path}</p>
            ) : null}
            {backupMutation.error ? (
              <p className="text-xs text-rust">
                {getErrorMessage(backupMutation.error, '备份失败')}
              </p>
            ) : null}
          </form>
        ) : null}
      </Card>

      {/* 本机配置文件表单 */}
      {configQuery.isLoading ? (
        <Card className="h-44 animate-pulse bg-surface" />
      ) : configQuery.error || !configQuery.data ? (
        <Card className="border-rust/30 bg-rust-tint text-sm text-rust">
          {getErrorMessage(configQuery.error, '读取本机配置失败')}
        </Card>
      ) : (
        <LocalConfigForm
          key={configQuery.dataUpdatedAt}
          configPath={configQuery.data.path}
          initial={configQuery.data.config}
        />
      )}
    </div>
  );
}

function LocalConfigForm({
  configPath,
  initial,
}: {
  configPath: string;
  initial: LocalConfigModel;
}) {
  const saveMutation = useSaveLocalConfigMutation();
  const [draft, setDraft] = useState<LocalConfigModel>(initial);
  const [proxiesText, setProxiesText] = useState(
    (initial.server?.trusted_proxies ?? []).join('\n'),
  );
  const [oauthSubjectsText, setOauthSubjectsText] = useState(
    (initial.auth?.oauth?.allowed_subjects ?? []).join('\n'),
  );
  const [oauthScopesText, setOauthScopesText] = useState(
    (initial.auth?.oauth?.required_scopes ?? []).join('\n'),
  );
  const [authSource, setAuthSource] = useState<'env' | 'file'>(
    initial.auth?.token_file ? 'file' : 'env',
  );
  const [restartNotice, setRestartNotice] = useState(false);

  const parseLines = (text: string): string[] =>
    text
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean);

  const handleSaveConfig = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setRestartNotice(false);
    const trustedProxies = parseLines(proxiesText);
    const allowedSubjects = parseLines(oauthSubjectsText);
    const requiredScopes = parseLines(oauthScopesText);

    const payload: LocalConfigModel = {
      mode: draft.mode ?? 'local',
      storage: { path: draft.storage?.path?.trim() || '' },
      remote: omitUndefined({ url: draft.remote?.url?.trim() || undefined }),
      server: omitUndefined({
        listen: draft.server?.listen?.trim() || '127.0.0.1:8765',
        public_url: draft.server?.public_url?.trim() || undefined,
        tls_cert_file: draft.server?.tls_cert_file?.trim() || undefined,
        tls_key_file: draft.server?.tls_key_file?.trim() || undefined,
        trusted_proxies: trustedProxies.length > 0 ? trustedProxies : undefined,
      }),
      auth: omitUndefined({
        token_env: authSource === 'env' ? draft.auth?.token_env?.trim() || undefined : undefined,
        token_file: authSource === 'file' ? draft.auth?.token_file?.trim() || undefined : undefined,
        oauth: omitUndefined({
          enabled: Boolean(draft.auth?.oauth?.enabled),
          issuer: draft.auth?.oauth?.issuer?.trim() || undefined,
          jwks_url: draft.auth?.oauth?.jwks_url?.trim() || undefined,
          allowed_subjects: allowedSubjects.length > 0 ? allowedSubjects : undefined,
          required_scopes: requiredScopes.length > 0 ? requiredScopes : undefined,
        }),
      }),
      web: omitUndefined({
        enabled: Boolean(draft.web?.enabled),
        state_path: draft.web?.state_path?.trim() || undefined,
      }),
      ...(draft.log?.level || draft.log?.format
        ? {
            log: omitUndefined({
              level: draft.log?.level,
              format: draft.log?.format,
            }),
          }
        : {}),
    };

    try {
      const saved = await saveMutation.mutateAsync(payload);
      setRestartNotice(Boolean(saved.restart_required));
    } catch {
      // 错误通过 saveMutation.error 展示
    }
  };

  return (
    <form onSubmit={handleSaveConfig} className="space-y-4">
      <Card className="space-y-5">
        <div>
          <h2 className="font-serif text-lg font-semibold text-pine">本机配置文件</h2>
          {configPath ? (
            <p className="mt-1 font-mono text-xs text-ink-muted">{configPath}</p>
          ) : null}
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-ink">运行模式</span>
            <div className="inline-flex rounded-full border border-line bg-paper p-1">
              {(['local', 'remote'] as const).map((modeOption) => (
                <button
                  key={modeOption}
                  type="button"
                  onClick={() => setDraft({ ...draft, mode: modeOption })}
                  className={
                    (draft.mode ?? 'local') === modeOption
                      ? 'rounded-full bg-pine px-3.5 py-1 text-xs font-medium text-pine-foreground cursor-pointer'
                      : 'rounded-full px-3.5 py-1 text-xs text-ink-muted hover:text-pine cursor-pointer'
                  }
                >
                  {modeOption === 'local' ? '本地数据库' : '远程服务'}
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-1.5">
            <label htmlFor="cfg-listen" className="block text-sm font-medium text-ink">
              服务监听地址
            </label>
            <Input
              id="cfg-listen"
              value={draft.server?.listen ?? ''}
              onChange={(e) =>
                setDraft({
                  ...draft,
                  server: { ...draft.server, listen: e.target.value },
                })
              }
              className="font-mono text-xs"
            />
          </div>
        </div>

        {(draft.mode ?? 'local') === 'local' ? (
          <div className="space-y-1.5">
            <label htmlFor="cfg-storage" className="block text-sm font-medium text-ink">
              本地数据库路径
            </label>
            <Input
              id="cfg-storage"
              value={draft.storage?.path ?? ''}
              onChange={(e) =>
                setDraft({ ...draft, storage: { ...draft.storage, path: e.target.value } })
              }
              className="font-mono text-xs"
            />
          </div>
        ) : (
          <div className="space-y-1.5">
            <label htmlFor="cfg-remote" className="block text-sm font-medium text-ink">
              远程服务地址
            </label>
            <Input
              id="cfg-remote"
              value={draft.remote?.url ?? ''}
              placeholder="https://wiki.example.com/mcp"
              onChange={(e) =>
                setDraft({ ...draft, remote: { ...draft.remote, url: e.target.value } })
              }
              className="font-mono text-xs"
            />
          </div>
        )}

        <div className="space-y-2 border-t border-line pt-4">
          <span className="block text-sm font-medium text-ink">密钥读取方式</span>
          <div className="inline-flex rounded-full border border-line bg-paper p-1">
            <button
              type="button"
              onClick={() => setAuthSource('env')}
              className={
                authSource === 'env'
                  ? 'rounded-full bg-pine px-3.5 py-1 text-xs font-medium text-pine-foreground cursor-pointer'
                  : 'rounded-full px-3.5 py-1 text-xs text-ink-muted hover:text-pine cursor-pointer'
              }
            >
              环境变量名
            </button>
            <button
              type="button"
              onClick={() => setAuthSource('file')}
              className={
                authSource === 'file'
                  ? 'rounded-full bg-pine px-3.5 py-1 text-xs font-medium text-pine-foreground cursor-pointer'
                  : 'rounded-full px-3.5 py-1 text-xs text-ink-muted hover:text-pine cursor-pointer'
              }
            >
              密钥文件路径
            </button>
          </div>
          {authSource === 'env' ? (
            <Input
              value={draft.auth?.token_env ?? ''}
              placeholder="LEARNINGWIKI_TOKEN"
              onChange={(e) =>
                setDraft({ ...draft, auth: { ...draft.auth, token_env: e.target.value } })
              }
              className="font-mono text-xs"
            />
          ) : (
            <Input
              value={draft.auth?.token_file ?? ''}
              placeholder="~/.config/learningwiki/token"
              onChange={(e) =>
                setDraft({ ...draft, auth: { ...draft.auth, token_file: e.target.value } })
              }
              className="font-mono text-xs"
            />
          )}
        </div>

        <div className="space-y-4 border-t border-line pt-4">
          <SettingToggleRow
            title="常驻服务同时启用网页端"
            description="启动远程 HTTP 服务时在同一端口提供网页浏览界面"
            checked={Boolean(draft.web?.enabled)}
            onCheckedChange={(checked) =>
              setDraft({ ...draft, web: { ...draft.web, enabled: checked } })
            }
          />

          <div className="space-y-1.5">
            <label htmlFor="cfg-public-url" className="block text-sm font-medium text-ink">
              对外访问地址（可选）
            </label>
            <Input
              id="cfg-public-url"
              value={draft.server?.public_url ?? ''}
              placeholder="https://wiki.example.com/mcp"
              onChange={(e) =>
                setDraft({
                  ...draft,
                  server: { ...draft.server, public_url: e.target.value },
                })
              }
              className="font-mono text-xs"
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor="cfg-proxies" className="block text-sm font-medium text-ink">
              受信任反向代理地址（每行一个，可选）
            </label>
            <Textarea
              id="cfg-proxies"
              rows={2}
              value={proxiesText}
              placeholder={'127.0.0.1/32\n::1/128'}
              onChange={(e) => setProxiesText(e.target.value)}
              className="font-mono text-xs"
            />
          </div>
        </div>

        <details className="group rounded-2xl border border-line bg-paper/60 px-4 py-3">
          <summary className="flex cursor-pointer list-none items-center justify-between text-sm font-medium text-pine select-none">
            <span>高级网络与 OAuth 选项</span>
            <ChevronDown className="h-4 w-4 transition-transform group-open:rotate-180" />
          </summary>
          <div className="mt-4 space-y-3">
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="block text-xs font-medium text-ink">TLS 证书路径</label>
                <Input
                  value={draft.server?.tls_cert_file ?? ''}
                  onChange={(e) =>
                    setDraft({
                      ...draft,
                      server: { ...draft.server, tls_cert_file: e.target.value },
                    })
                  }
                  className="bg-surface font-mono text-xs"
                />
              </div>
              <div className="space-y-1">
                <label className="block text-xs font-medium text-ink">TLS 私钥路径</label>
                <Input
                  value={draft.server?.tls_key_file ?? ''}
                  onChange={(e) =>
                    setDraft({
                      ...draft,
                      server: { ...draft.server, tls_key_file: e.target.value },
                    })
                  }
                  className="bg-surface font-mono text-xs"
                />
              </div>
            </div>

            <div className="space-y-1">
              <label className="block text-xs font-medium text-ink">自定义状态库路径</label>
              <Input
                value={draft.web?.state_path ?? ''}
                placeholder="留空则默认保存在数据库同目录"
                onChange={(e) =>
                  setDraft({ ...draft, web: { ...draft.web, state_path: e.target.value } })
                }
                className="bg-surface font-mono text-xs"
              />
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label htmlFor="local-log-level" className="block text-xs font-medium text-ink">
                  运行日志级别
                </label>
                <select
                  id="local-log-level"
                  value={draft.log?.level ?? ''}
                  onChange={(e) => {
                    const value = e.target.value as
                      | NonNullable<LocalConfigModel['log']>['level']
                      | '';
                    setDraft({
                      ...draft,
                      log: omitUndefined({
                        ...draft.log,
                        level: value || undefined,
                      }),
                    });
                  }}
                  className="h-9 w-full rounded-xl border border-line bg-surface px-3 text-xs text-ink outline-none transition-colors focus:border-pine"
                >
                  <option value="">默认（常规）</option>
                  <option value="debug">调试</option>
                  <option value="info">常规</option>
                  <option value="warn">仅警告与错误</option>
                  <option value="error">仅错误</option>
                </select>
              </div>
              <div className="space-y-1">
                <label htmlFor="local-log-format" className="block text-xs font-medium text-ink">
                  运行日志格式
                </label>
                <select
                  id="local-log-format"
                  value={draft.log?.format ?? ''}
                  onChange={(e) => {
                    const value = e.target.value as
                      | NonNullable<LocalConfigModel['log']>['format']
                      | '';
                    setDraft({
                      ...draft,
                      log: omitUndefined({
                        ...draft.log,
                        format: value || undefined,
                      }),
                    });
                  }}
                  className="h-9 w-full rounded-xl border border-line bg-surface px-3 text-xs text-ink outline-none transition-colors focus:border-pine"
                >
                  <option value="">默认（结构化 JSON）</option>
                  <option value="json">结构化 JSON</option>
                  <option value="text">可读文本</option>
                </select>
              </div>
            </div>

            <SettingToggleRow
              title="启用 MCP OAuth 鉴权"
              description="这里修改文件默认值。常驻服务优先使用 Web 管理员保存的 OAuth 配置。"
              checked={Boolean(draft.auth?.oauth?.enabled)}
              onCheckedChange={(checked) =>
                setDraft({
                  ...draft,
                  auth: {
                    ...draft.auth,
                    oauth: { ...draft.auth?.oauth, enabled: checked },
                  },
                })
              }
            />

            {draft.auth?.oauth?.enabled ? (
              <div className="space-y-3 pt-1">
                <div className="space-y-1">
                  <label className="block text-xs font-medium text-ink">Issuer 地址</label>
                  <Input
                    value={draft.auth?.oauth?.issuer ?? ''}
                    onChange={(e) =>
                      setDraft({
                        ...draft,
                        auth: {
                          ...draft.auth,
                          oauth: { ...draft.auth?.oauth, issuer: e.target.value },
                        },
                      })
                    }
                    className="bg-surface font-mono text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label className="block text-xs font-medium text-ink">
                    JWKS 地址（留空自动发现）
                  </label>
                  <Input
                    value={draft.auth?.oauth?.jwks_url ?? ''}
                    onChange={(e) =>
                      setDraft({
                        ...draft,
                        auth: {
                          ...draft.auth,
                          oauth: { ...draft.auth?.oauth, jwks_url: e.target.value },
                        },
                      })
                    }
                    className="bg-surface font-mono text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label className="block text-xs font-medium text-ink">
                    允许的账号标识（每行一个）
                  </label>
                  <Textarea
                    rows={2}
                    value={oauthSubjectsText}
                    onChange={(e) => setOauthSubjectsText(e.target.value)}
                    className="bg-surface font-mono text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label className="block text-xs font-medium text-ink">
                    必需权限范围（每行一个，可选）
                  </label>
                  <Textarea
                    rows={2}
                    value={oauthScopesText}
                    onChange={(e) => setOauthScopesText(e.target.value)}
                    className="bg-surface font-mono text-xs"
                  />
                </div>
              </div>
            ) : null}
          </div>
        </details>
      </Card>

      {saveMutation.error ? (
        <div className="rounded-2xl border border-rust/30 bg-rust-tint px-4 py-3 text-sm text-rust">
          {getErrorMessage(saveMutation.error, '保存配置文件失败')}
        </div>
      ) : null}

      {restartNotice ? (
        <div className="flex items-center gap-2 rounded-2xl border border-brass/40 bg-brass-tint px-4 py-3 text-sm text-brass-ink">
          <ShieldAlert className="h-4 w-4 shrink-0" />
          配置已写入文件，重新启动服务后生效。
        </div>
      ) : null}

      <div className="flex justify-end">
        <Button type="submit" variant="primary" disabled={saveMutation.isPending}>
          {saveMutation.isPending ? '保存中...' : '保存配置文件'}
        </Button>
      </div>
    </form>
  );
}

interface SettingToggleRowProps {
  title: string;
  description: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
}

function SettingToggleRow({ title, description, checked, onCheckedChange }: SettingToggleRowProps) {
  return (
    <div className="flex items-center justify-between gap-4 py-4 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <div className="text-sm font-medium text-ink">{title}</div>
        <div className="mt-0.5 text-xs leading-relaxed text-ink-muted">{description}</div>
      </div>
      <Switch checked={checked} onCheckedChange={onCheckedChange} aria-label={title} />
    </div>
  );
}
