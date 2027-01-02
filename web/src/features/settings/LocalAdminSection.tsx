import { useQuery } from '@tanstack/react-query';
import { ChevronDown, ShieldAlert, Stethoscope } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { ErrorNotice } from '@/components/ui/feedback';
import { Input, Textarea } from '@/components/ui/input';
import type { MetaInfo } from '@/features/auth/queries';
import { cn } from '@/lib/cn';
import { omitUndefined } from '@/lib/omitUndefined';
import {
  buildLocalConfigPayload,
  createLocalConfigDraft,
  type LocalConfigDraft,
} from './localConfigPayload';
import {
  localConfigQueryOptions,
  useCreateBackupMutation,
  useRunDoctorMutation,
  useSaveLocalConfigMutation,
  type LocalConfigModel,
} from './queries';
import { SettingToggleRow } from './SettingToggleRow';

type LocalServerConfig = NonNullable<LocalConfigModel['server']>;
type LocalAuthConfig = NonNullable<LocalConfigModel['auth']>;
type LocalOAuthConfig = NonNullable<LocalAuthConfig['oauth']>;
type LocalWebConfig = NonNullable<LocalConfigModel['web']>;
type LocalLogConfig = NonNullable<LocalConfigModel['log']>;

/**
 * 本机配置文件管理、状态诊断与数据库备份（展示权限由 meta.can_manage_config 控制）。
 */
export function LocalAdminSection({ meta }: { meta: MetaInfo }) {
  const configQuery = useQuery(localConfigQueryOptions(true));
  const doctorMutation = useRunDoctorMutation();
  const backupMutation = useCreateBackupMutation();
  const [backupPath, setBackupPath] = useState('');

  const handleBackup = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const target = backupPath.trim();
    if (!target) {
      return;
    }
    backupMutation.mutate(target, {
      onSuccess: () => {
        setBackupPath('');
      },
    });
  };

  return (
    <div className="space-y-4">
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
            onClick={() => doctorMutation.mutate()}
            disabled={doctorMutation.isPending}
          >
            <Stethoscope className="h-3.5 w-3.5" />
            {doctorMutation.isPending ? '正在检查...' : '运行诊断'}
          </Button>
        </div>

        {doctorMutation.data ? (
          <div
            role="status"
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
          <ErrorNotice
            message={getErrorMessage(doctorMutation.error, '运行诊断失败')}
            variant="inline"
          />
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
              <p role="status" className="text-xs text-sage">
                已成功备份至：{backupMutation.data.path}
              </p>
            ) : null}
            {backupMutation.error ? (
              <ErrorNotice
                message={getErrorMessage(backupMutation.error, '备份失败')}
                variant="inline"
              />
            ) : null}
          </form>
        ) : null}
      </Card>

      {configQuery.isLoading ? (
        <Card className="h-44 animate-pulse bg-surface" />
      ) : configQuery.error || !configQuery.data ? (
        <ErrorNotice
          message={getErrorMessage(configQuery.error, '读取本机配置失败')}
          variant="card"
        />
      ) : (
        <LocalConfigForm configPath={configQuery.data.path} initial={configQuery.data.config} />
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
  // 未编辑时直接由服务端配置派生，避免用 key 重建表单冲掉重启生效提示或打断编辑态。
  const [draft, setDraft] = useState<LocalConfigDraft | null>(null);
  const [restartNotice, setRestartNotice] = useState(false);

  const current = draft ?? createLocalConfigDraft(initial);
  const { config, proxiesText, oauthSubjectsText, oauthScopesText, authSource } = current;

  const updateDraft = (updater: (prev: LocalConfigDraft) => LocalConfigDraft) => {
    setRestartNotice(false);
    setDraft((prev) => updater(prev ?? createLocalConfigDraft(initial)));
  };

  const updateConfig = (patch: Partial<LocalConfigModel>) => {
    updateDraft((prev) => ({ ...prev, config: { ...prev.config, ...patch } }));
  };

  const updateServer = (patch: Partial<LocalServerConfig>) => {
    updateDraft((prev) => ({
      ...prev,
      config: { ...prev.config, server: { ...prev.config.server, ...patch } },
    }));
  };

  const updateAuth = (patch: Partial<LocalAuthConfig>) => {
    updateDraft((prev) => ({
      ...prev,
      config: { ...prev.config, auth: { ...prev.config.auth, ...patch } },
    }));
  };

  const updateOAuth = (patch: Partial<LocalOAuthConfig>) => {
    updateDraft((prev) => ({
      ...prev,
      config: {
        ...prev.config,
        auth: {
          ...prev.config.auth,
          oauth: { ...prev.config.auth?.oauth, ...patch },
        },
      },
    }));
  };

  const updateWeb = (patch: Partial<LocalWebConfig>) => {
    updateDraft((prev) => ({
      ...prev,
      config: { ...prev.config, web: { ...prev.config.web, ...patch } },
    }));
  };

  const updateLog = (patch: {
    level?: LocalLogConfig['level'] | undefined;
    format?: LocalLogConfig['format'] | undefined;
  }) => {
    updateDraft((prev) => ({
      ...prev,
      config: {
        ...prev.config,
        log: omitUndefined({ ...prev.config.log, ...patch }),
      },
    }));
  };

  const handleSaveConfig = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setRestartNotice(false);
    const payload = buildLocalConfigPayload(current);
    saveMutation.mutate(payload, {
      onSuccess: (saved) => {
        setDraft(null);
        setRestartNotice(Boolean(saved.restart_required));
      },
    });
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
                  onClick={() => updateConfig({ mode: modeOption })}
                  className={
                    (config.mode ?? 'local') === modeOption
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
              value={config.server?.listen ?? ''}
              onChange={(e) => updateServer({ listen: e.target.value })}
              className="font-mono text-xs"
            />
          </div>
        </div>

        {(config.mode ?? 'local') === 'local' ? (
          <div className="space-y-1.5">
            <label htmlFor="cfg-storage" className="block text-sm font-medium text-ink">
              本地数据库路径
            </label>
            <Input
              id="cfg-storage"
              value={config.storage?.path ?? ''}
              onChange={(e) =>
                updateConfig({ storage: { ...config.storage, path: e.target.value } })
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
              value={config.remote?.url ?? ''}
              placeholder="https://wiki.example.com/mcp"
              onChange={(e) => updateConfig({ remote: { ...config.remote, url: e.target.value } })}
              className="font-mono text-xs"
            />
          </div>
        )}

        <div className="space-y-2 border-t border-line pt-4">
          <span className="block text-sm font-medium text-ink">密钥读取方式</span>
          <div className="inline-flex rounded-full border border-line bg-paper p-1">
            <button
              type="button"
              onClick={() => updateDraft((prev) => ({ ...prev, authSource: 'env' }))}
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
              onClick={() => updateDraft((prev) => ({ ...prev, authSource: 'file' }))}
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
              aria-label="环境变量名"
              value={config.auth?.token_env ?? ''}
              placeholder="LEARNINGWIKI_TOKEN"
              onChange={(e) => updateAuth({ token_env: e.target.value })}
              className="font-mono text-xs"
            />
          ) : (
            <Input
              aria-label="密钥文件路径"
              value={config.auth?.token_file ?? ''}
              placeholder="~/.config/learningwiki/token"
              onChange={(e) => updateAuth({ token_file: e.target.value })}
              className="font-mono text-xs"
            />
          )}
        </div>

        <div className="space-y-4 border-t border-line pt-4">
          <SettingToggleRow
            title="常驻服务同时启用网页端"
            description="启动远程 HTTP 服务时在同一端口提供网页浏览界面"
            checked={Boolean(config.web?.enabled)}
            onCheckedChange={(checked) => updateWeb({ enabled: checked })}
          />

          <div className="space-y-1.5">
            <label htmlFor="cfg-public-url" className="block text-sm font-medium text-ink">
              对外访问地址（可选）
            </label>
            <Input
              id="cfg-public-url"
              value={config.server?.public_url ?? ''}
              placeholder="https://wiki.example.com/mcp"
              onChange={(e) => updateServer({ public_url: e.target.value })}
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
              onChange={(e) => updateDraft((prev) => ({ ...prev, proxiesText: e.target.value }))}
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
                <label htmlFor="cfg-tls-cert" className="block text-xs font-medium text-ink">
                  TLS 证书路径
                </label>
                <Input
                  id="cfg-tls-cert"
                  value={config.server?.tls_cert_file ?? ''}
                  onChange={(e) => updateServer({ tls_cert_file: e.target.value })}
                  className="bg-surface font-mono text-xs"
                />
              </div>
              <div className="space-y-1">
                <label htmlFor="cfg-tls-key" className="block text-xs font-medium text-ink">
                  TLS 私钥路径
                </label>
                <Input
                  id="cfg-tls-key"
                  value={config.server?.tls_key_file ?? ''}
                  onChange={(e) => updateServer({ tls_key_file: e.target.value })}
                  className="bg-surface font-mono text-xs"
                />
              </div>
            </div>

            <div className="space-y-1">
              <label htmlFor="cfg-web-state-path" className="block text-xs font-medium text-ink">
                自定义状态库路径
              </label>
              <Input
                id="cfg-web-state-path"
                value={config.web?.state_path ?? ''}
                placeholder="留空则默认保存在数据库同目录"
                onChange={(e) => updateWeb({ state_path: e.target.value })}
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
                  value={config.log?.level ?? ''}
                  onChange={(e) => {
                    const value = e.target.value as LocalLogConfig['level'] | '';
                    updateLog({ level: value || undefined });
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
                  value={config.log?.format ?? ''}
                  onChange={(e) => {
                    const value = e.target.value as LocalLogConfig['format'] | '';
                    updateLog({ format: value || undefined });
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
              checked={Boolean(config.auth?.oauth?.enabled)}
              onCheckedChange={(checked) => updateOAuth({ enabled: checked })}
            />

            {config.auth?.oauth?.enabled ? (
              <div className="space-y-3 pt-1">
                <div className="space-y-1">
                  <label htmlFor="cfg-oauth-issuer" className="block text-xs font-medium text-ink">
                    Issuer 地址
                  </label>
                  <Input
                    id="cfg-oauth-issuer"
                    value={config.auth?.oauth?.issuer ?? ''}
                    onChange={(e) => updateOAuth({ issuer: e.target.value })}
                    className="bg-surface font-mono text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="cfg-oauth-jwks" className="block text-xs font-medium text-ink">
                    JWKS 地址（留空自动发现）
                  </label>
                  <Input
                    id="cfg-oauth-jwks"
                    value={config.auth?.oauth?.jwks_url ?? ''}
                    onChange={(e) => updateOAuth({ jwks_url: e.target.value })}
                    className="bg-surface font-mono text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label
                    htmlFor="cfg-oauth-subjects"
                    className="block text-xs font-medium text-ink"
                  >
                    允许的账号标识（每行一个）
                  </label>
                  <Textarea
                    id="cfg-oauth-subjects"
                    rows={2}
                    value={oauthSubjectsText}
                    onChange={(e) =>
                      updateDraft((prev) => ({ ...prev, oauthSubjectsText: e.target.value }))
                    }
                    className="bg-surface font-mono text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="cfg-oauth-scopes" className="block text-xs font-medium text-ink">
                    必需权限范围（每行一个，可选）
                  </label>
                  <Textarea
                    id="cfg-oauth-scopes"
                    rows={2}
                    value={oauthScopesText}
                    onChange={(e) =>
                      updateDraft((prev) => ({ ...prev, oauthScopesText: e.target.value }))
                    }
                    className="bg-surface font-mono text-xs"
                  />
                </div>
              </div>
            ) : null}
          </div>
        </details>
      </Card>

      {saveMutation.error ? (
        <ErrorNotice
          message={getErrorMessage(saveMutation.error, '保存配置文件失败')}
          variant="inline"
        />
      ) : null}

      {restartNotice ? (
        <div
          role="status"
          className="flex items-center gap-2 rounded-2xl border border-brass/40 bg-brass-tint px-4 py-3 text-sm text-brass-ink"
        >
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
