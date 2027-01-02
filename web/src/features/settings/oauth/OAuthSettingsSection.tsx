import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card, InsetPanel } from '@/components/ui/card';
import { ErrorNotice } from '@/components/ui/feedback';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { formatDateTime } from '@/lib/format';
import { omitUndefined } from '@/lib/omitUndefined';
import {
  oauthQueryOptions,
  useApplyOAuth,
  useProbeOAuthMutation,
  type OAuthConfig,
  type OAuthSnapshot,
} from './queries';

const OAUTH_STATES = {
  disabled: '已关闭',
  ready: '运行正常',
  degraded: '刷新失败，正在使用缓存',
  unavailable: '暂时无法验签',
};

const PROBE_STEPS = {
  config: '配置格式',
  discovery: '授权服务器发现',
  jwks: '获取公钥集',
  keys: '签名公钥',
};

const PROBE_OUTCOMES = {
  passed: '通过',
  failed: '失败',
  skipped: '跳过',
};

const COPY_FEEDBACK_MS = 2000;

function normalizeOAuthDraft(config: OAuthConfig): OAuthConfig {
  const issuer = config.issuer?.trim();
  const jwksUrl = config.jwks_url?.trim();
  const allowedSubjects = config.allowed_subjects?.map((item) => item.trim()).filter(Boolean);
  const requiredScopes = config.required_scopes?.map((item) => item.trim()).filter(Boolean);
  return omitUndefined({
    enabled: Boolean(config.enabled),
    issuer: issuer || undefined,
    jwks_url: jwksUrl || undefined,
    allowed_subjects: allowedSubjects && allowedSubjects.length > 0 ? allowedSubjects : undefined,
    required_scopes: requiredScopes && requiredScopes.length > 0 ? requiredScopes : undefined,
  });
}

function getConfirmDescription(action: 'save' | 'reset', enabled: boolean): string {
  if (action === 'reset') {
    return '将清除 Web 覆盖，恢复服务启动时读取的配置。';
  }
  return enabled ? '将立即使用以上配置验证新的 MCP 请求。' : '将关闭 OAuth，仅接受静态令牌。';
}

/** 管理常驻 MCP 服务的访问策略，独立展示当前状态和待提交的草稿。 */
export function OAuthSettingsSection() {
  const query = useQuery(oauthQueryOptions());
  const [copyLabel, setCopyLabel] = useState('复制地址');
  const copyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  if (!query.data) {
    if (query.error) {
      return (
        <ErrorNotice message={getErrorMessage(query.error, '读取鉴权配置失败')} variant="card" />
      );
    }
    return <Card className="text-sm text-ink-muted">正在读取鉴权配置…</Card>;
  }

  const { status, public_url, source, config, static_token_enabled } = query.data;
  const parsedUrl = public_url ? URL.parse(public_url) : null;

  async function copyAddress() {
    if (copyTimerRef.current !== null) {
      window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = null;
    }
    try {
      await navigator.clipboard.writeText(public_url);
      setCopyLabel('已复制');
    } catch {
      setCopyLabel('请手动复制');
    }
    copyTimerRef.current = window.setTimeout(() => {
      setCopyLabel('复制地址');
      copyTimerRef.current = null;
    }, COPY_FEEDBACK_MS);
  }

  return (
    <div className="space-y-5 text-sm">
      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-serif text-xl font-semibold text-pine">MCP OAuth 鉴权</h2>
          <Button
            type="button"
            size="sm"
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            刷新状态
          </Button>
        </div>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2 break-all text-ink-muted [&_dd]:text-ink">
          <dt>当前状态</dt>
          <dd>
            <strong>{OAUTH_STATES[status.state]}</strong>
            {static_token_enabled ? ' · 静态令牌可用' : ''}
          </dd>
          <dt>配置来源</dt>
          <dd>{source === 'file' ? '启动时的配置文件' : 'Web 管理后台'}</dd>
          <dt>MCP 地址</dt>
          <dd>
            {public_url || '请先在服务端设置公开地址并重启'}
            {public_url ? (
              <Button type="button" size="sm" variant="ghost" onClick={() => void copyAddress()}>
                {copyLabel}
              </Button>
            ) : null}
          </dd>
          {config.enabled ? (
            <>
              <dt>授权服务器</dt>
              <dd>{config.issuer}</dd>
              <dt>签名公钥</dt>
              <dd>
                {status.key_count} 个{' '}
                {status.last_refresh_at ? ` · ${formatDateTime(status.last_refresh_at)} 刷新` : ''}
              </dd>
              {status.resolved_jwks_url ? (
                <>
                  <dt>公钥地址</dt>
                  <dd>{status.resolved_jwks_url}</dd>
                </>
              ) : null}
              {parsedUrl && status.state !== 'unavailable' ? (
                <>
                  <dt>服务发现</dt>
                  <dd>
                    <a
                      className="text-pine underline"
                      target="_blank"
                      rel="noreferrer"
                      href={
                        parsedUrl.origin +
                        '/.well-known/oauth-protected-resource' +
                        parsedUrl.pathname.replace(/\/$/, '')
                      }
                    >
                      查看 MCP 发现文档 ↗
                    </a>
                  </dd>
                </>
              ) : null}
            </>
          ) : null}
        </dl>
        {query.error ? (
          <ErrorNotice
            message={getErrorMessage(query.error, '刷新鉴权状态失败')}
            variant="inline"
          />
        ) : null}
      </Card>
      <OAuthConfigEditor current={query.data} />
    </div>
  );
}

function OAuthConfigEditor({ current }: { current: OAuthSnapshot }) {
  const [draft, setDraft] = useState<OAuthSnapshot>();
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [action, setAction] = useState<'save' | 'reset'>();
  const probeMutation = useProbeOAuthMutation();
  const applyOAuth = useApplyOAuth();

  const base = draft ?? current;
  const config = base.config;
  const busy = saving || probeMutation.isPending;
  const conflict = base.revision !== current.revision;

  function updateDraft(change: Partial<OAuthConfig>) {
    setDraft({ ...base, config: { ...config, ...change } });
    probeMutation.reset();
    setMessage('');
    setError('');
    setAction(undefined);
  }

  function resetDraft() {
    setDraft(undefined);
    probeMutation.reset();
    setMessage('');
    setError('');
    setAction(undefined);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action || busy || conflict) {
      return;
    }
    const form = event.currentTarget;
    const token = String(new FormData(form).get('token') ?? '');
    form.reset();
    setSaving(true);
    setError('');
    try {
      const nextConfig = action === 'save' ? normalizeOAuthDraft(config) : undefined;
      await applyOAuth(base.revision, token, nextConfig);
      resetDraft();
      setMessage(action === 'save' ? '配置已保存并生效' : '已恢复启动时的配置');
    } catch (e) {
      setError(getErrorMessage(e));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card className="space-y-5">
      <fieldset disabled={busy} className="min-w-0 space-y-5">
        <div className="flex items-center justify-between gap-4">
          <div>
            <h3 className="font-semibold text-pine">允许 MCP 客户端通过 OAuth 访问</h3>
            <p className="mt-1 text-xs text-ink-muted">
              在线配置仅支持公网 HTTPS 地址。关闭后保留配置，管理员登录方式不变。
            </p>
          </div>
          <Switch
            aria-label="启用 MCP OAuth"
            checked={Boolean(config.enabled)}
            disabled={busy}
            onCheckedChange={(enabled) => updateDraft({ enabled })}
          />
        </div>
        <label className="block space-y-2">
          <span>授权服务器（Issuer）</span>
          <Input
            value={config.issuer ?? ''}
            placeholder="https://auth.example.com"
            onChange={(e) => updateDraft({ issuer: e.target.value })}
          />
        </label>
        <label className="block space-y-2">
          <span>公钥地址（JWKS，可选）</span>
          <Input
            value={config.jwks_url ?? ''}
            placeholder="留空自动发现"
            onChange={(e) => updateDraft({ jwks_url: e.target.value })}
          />
        </label>
        <ListField
          title="允许访问的用户（Subject）"
          hint="填写令牌中的 sub，启用时至少保留一个用户。"
          items={config.allowed_subjects ?? []}
          onChange={(allowed_subjects) => updateDraft({ allowed_subjects })}
        />
        <ListField
          title="必需权限（Scopes）"
          hint="令牌须包含全部所列权限。留空则不限制权限范围。"
          items={config.required_scopes ?? []}
          onChange={(required_scopes) => updateDraft({ required_scopes })}
        />
        <div className="flex flex-wrap gap-2 border-t border-line pt-4">
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              setAction(undefined);
              setMessage('');
              setError('');
              setDraft(base);
              probeMutation.mutate(normalizeOAuthDraft(config));
            }}
          >
            {probeMutation.isPending ? '正在测试…' : '测试连接'}
          </Button>
          <Button type="button" variant="ghost" onClick={resetDraft}>
            取消修改
          </Button>
          <Button
            type="button"
            className="ml-auto"
            variant="primary"
            disabled={conflict}
            onClick={() => {
              setDraft(base);
              setAction('save');
              setMessage('');
              setError('');
            }}
          >
            保存并应用
          </Button>
        </div>
        {current.source === 'web' ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={conflict}
            onClick={() => {
              setDraft(base);
              setAction('reset');
              setMessage('');
              setError('');
            }}
          >
            恢复使用配置文件
          </Button>
        ) : null}
      </fieldset>
      {probeMutation.data ? (
        <InsetPanel role="status" className="space-y-2">
          <p
            className={
              probeMutation.data.ok ? 'font-semibold text-pine' : 'font-semibold text-rust'
            }
          >
            {probeMutation.data.ok ? '草稿连接测试通过' : '草稿连接测试失败'} ·{' '}
            {probeMutation.data.duration_ms} ms
          </p>
          {probeMutation.data.checks.map((check) => (
            <div key={check.name} className="grid grid-cols-[1fr_auto] gap-1">
              <span>
                {PROBE_STEPS[check.name]} · {PROBE_OUTCOMES[check.status]}
              </span>
              <span>{check.duration_ms} ms</span>
              {check.message ? (
                <p className="col-span-2 text-xs text-ink-muted">{check.message}</p>
              ) : null}
            </div>
          ))}
          {probeMutation.data.ok ? (
            <p className="break-all">
              {probeMutation.data.key_count} 个公钥 · {probeMutation.data.resolved_jwks_url}
            </p>
          ) : null}
          <p className="text-xs text-ink-muted">
            此测试只检查授权服务器和公钥，不验证实际令牌或公网反向代理。
          </p>
        </InsetPanel>
      ) : null}
      {action && !conflict ? (
        <form onSubmit={handleSubmit}>
          <InsetPanel className="space-y-3">
            <p>{getConfirmDescription(action, Boolean(config.enabled))}</p>
            <Input
              name="token"
              aria-label="管理员访问密钥"
              type="password"
              required
              autoComplete="current-password"
              placeholder="再次输入管理员访问密钥"
              disabled={saving}
            />
            <div className="flex gap-2">
              <Button type="submit" variant="primary" disabled={saving}>
                {saving ? '正在验证…' : action === 'reset' ? '确认恢复' : '确认应用'}
              </Button>
              <Button type="button" disabled={saving} onClick={() => setAction(undefined)}>
                取消
              </Button>
            </div>
          </InsetPanel>
        </form>
      ) : null}
      {conflict ? (
        <ErrorNotice message="配置已更新，请取消修改后重新编辑。" variant="inline" />
      ) : null}
      {error || probeMutation.error ? (
        <ErrorNotice message={error || getErrorMessage(probeMutation.error)} variant="inline" />
      ) : null}
      {message ? (
        <p className="text-pine" role="status">
          {message}
        </p>
      ) : null}
    </Card>
  );
}

function ListField({
  title,
  hint,
  items,
  onChange,
}: {
  title: string;
  hint: string;
  items: string[];
  onChange: (items: string[]) => void;
}) {
  return (
    <fieldset className="min-w-0 space-y-2">
      <legend>{title}</legend>
      <p className="text-xs text-ink-muted">{hint}</p>
      {items.map((item, index) => (
        <div className="flex gap-2" key={index}>
          <Input
            aria-label={`${title} ${index + 1}`}
            value={item}
            onChange={(e) => onChange(items.map((v, i) => (i === index ? e.target.value : v)))}
          />
          <Button
            type="button"
            variant="ghost"
            onClick={() => onChange(items.filter((_, i) => i !== index))}
          >
            移除
          </Button>
        </div>
      ))}
      <Button type="button" size="sm" onClick={() => onChange([...items, ''])}>
        添加{title.split('（')[0]}
      </Button>
    </fieldset>
  );
}
