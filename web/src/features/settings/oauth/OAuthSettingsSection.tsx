import { useQuery } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card, InsetPanel } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { formatDateTime } from '@/lib/format';
import { oauthQuery, useApplyOAuth, useProbe, type OAuthConfig, type Snapshot } from './queries';

const states = {
  disabled: '已关闭',
  ready: '运行正常',
  degraded: '刷新失败，正在使用缓存',
  unavailable: '暂时无法验签',
};
const steps = {
  config: '配置格式',
  discovery: '授权服务器发现',
  jwks: '获取公钥集',
  keys: '签名公钥',
};
const outcomes = { passed: '通过', failed: '失败', skipped: '跳过' };

/** 管理常驻 MCP 服务的访问策略，独立展示当前状态和待提交的草稿。 */
export function OAuthSettingsSection() {
  const query = useQuery(oauthQuery());
  const [copy, setCopy] = useState('复制地址');
  if (!query.data)
    return <Card>{query.error ? getErrorMessage(query.error) : '正在读取鉴权配置…'}</Card>;
  const { status, public_url, source, config, static_token_enabled } = query.data;
  const url = public_url ? URL.parse(public_url) : null;
  async function copyAddress() {
    try {
      await navigator.clipboard.writeText(public_url);
      setCopy('已复制');
    } catch {
      setCopy('请手动复制');
    }
  }
  return (
    <div className="space-y-5 text-sm">
      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-serif text-xl font-semibold text-pine">MCP OAuth 鉴权</h2>
          <Button size="sm" disabled={query.isFetching} onClick={() => void query.refetch()}>
            刷新状态
          </Button>
        </div>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2 break-all text-ink-muted [&_dd]:text-ink">
          <dt>当前状态</dt>
          <dd>
            <strong>{states[status.state]}</strong>
            {static_token_enabled ? ' · 静态令牌可用' : ''}
          </dd>
          <dt>配置来源</dt>
          <dd>{source === 'file' ? '启动时的配置文件' : 'Web 管理后台'}</dd>
          <dt>MCP 地址</dt>
          <dd>
            {public_url || '请先在服务端设置公开地址并重启'}
            {public_url && (
              <Button size="sm" variant="ghost" onClick={() => void copyAddress()}>
                {copy}
              </Button>
            )}
          </dd>
          {config.enabled && (
            <>
              <dt>授权服务器</dt>
              <dd>{config.issuer}</dd>
              <dt>签名公钥</dt>
              <dd>
                {status.key_count} 个{' '}
                {status.last_refresh_at && ' · ' + formatDateTime(status.last_refresh_at) + ' 刷新'}
              </dd>
              {status.resolved_jwks_url && (
                <>
                  <dt>公钥地址</dt>
                  <dd>{status.resolved_jwks_url}</dd>
                </>
              )}
              {url && status.state !== 'unavailable' && (
                <>
                  <dt>服务发现</dt>
                  <dd>
                    <a
                      className="text-pine underline"
                      target="_blank"
                      rel="noreferrer"
                      href={
                        url.origin +
                        '/.well-known/oauth-protected-resource' +
                        url.pathname.replace(/\/$/, '')
                      }
                    >
                      查看 MCP 发现文档 ↗
                    </a>
                  </dd>
                </>
              )}
            </>
          )}
        </dl>
        {query.error && <p role="alert">{getErrorMessage(query.error)}</p>}
      </Card>
      <Editor current={query.data} />
    </div>
  );
}

function Editor({ current }: { current: Snapshot }) {
  const [draft, setDraft] = useState<Snapshot>();
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [action, setAction] = useState<'save' | 'reset'>();
  const probe = useProbe();
  const apply = useApplyOAuth();
  const base = draft ?? current;
  const cfg = base.config;
  const busy = saving || probe.isPending;
  const conflict = base.revision !== current.revision;
  function edit(change?: OAuthConfig) {
    setDraft(change ? { ...base, config: { ...cfg, ...change } } : undefined);
    probe.reset();
    setMessage('');
    setError('');
    setAction(undefined);
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action || busy || conflict) return;
    const form = event.currentTarget;
    const token = String(new FormData(form).get('token') ?? '');
    form.reset();
    setSaving(true);
    setError('');
    try {
      await apply(base.revision, token, action === 'save' ? cfg : undefined);
      edit();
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
            checked={Boolean(cfg.enabled)}
            disabled={busy}
            onCheckedChange={(enabled) => edit({ enabled })}
          />
        </div>
        <label className="block space-y-2">
          <span>授权服务器（Issuer）</span>
          <Input
            value={cfg.issuer ?? ''}
            placeholder="https://auth.example.com"
            onChange={(e) => edit({ issuer: e.target.value.trim() })}
          />
        </label>
        <label className="block space-y-2">
          <span>公钥地址（JWKS，可选）</span>
          <Input
            value={cfg.jwks_url ?? ''}
            placeholder="留空自动发现"
            onChange={(e) => edit({ jwks_url: e.target.value.trim() })}
          />
        </label>
        <ListField
          title="允许访问的用户（Subject）"
          hint="填写令牌中的 sub，启用时至少保留一个用户。"
          items={cfg.allowed_subjects ?? []}
          change={(allowed_subjects) => edit({ allowed_subjects })}
        />
        <ListField
          title="必需权限（Scopes）"
          hint="令牌须包含全部所列权限。留空则不限制权限范围。"
          items={cfg.required_scopes ?? []}
          change={(required_scopes) => edit({ required_scopes })}
        />
        <div className="flex flex-wrap gap-2 border-t border-line pt-4">
          <Button
            variant="secondary"
            onClick={() => {
              setAction(undefined);
              setMessage('');
              setError('');
              setDraft(base);
              probe.mutate(cfg);
            }}
          >
            {probe.isPending ? '正在测试…' : '测试连接'}
          </Button>
          <Button variant="ghost" onClick={() => edit()}>
            取消修改
          </Button>
          <Button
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
        {current.source === 'web' && (
          <Button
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
        )}
      </fieldset>
      {probe.data && (
        <InsetPanel role="status" className="space-y-2">
          <p className={probe.data.ok ? 'font-semibold text-pine' : 'font-semibold text-rust'}>
            {probe.data.ok ? '草稿连接测试通过' : '草稿连接测试失败'} · {probe.data.duration_ms} ms
          </p>
          {probe.data.checks.map((check) => (
            <div key={check.name} className="grid grid-cols-[1fr_auto] gap-1">
              <span>
                {steps[check.name]} · {outcomes[check.status]}
              </span>
              <span>{check.duration_ms} ms</span>
              {check.message && (
                <p className="col-span-2 text-xs text-ink-muted">{check.message}</p>
              )}
            </div>
          ))}
          {probe.data.ok && (
            <p className="break-all">
              {probe.data.key_count} 个公钥 · {probe.data.resolved_jwks_url}
            </p>
          )}
          <p className="text-xs text-ink-muted">
            此测试只检查授权服务器和公钥，不验证实际令牌或公网反向代理。
          </p>
        </InsetPanel>
      )}
      {action && !conflict && (
        <form onSubmit={submit}>
          <InsetPanel className="space-y-3">
            <p>
              {action === 'reset'
                ? '将清除 Web 覆盖，恢复服务启动时读取的配置。'
                : cfg.enabled
                  ? '将立即使用以上配置验证新的 MCP 请求。'
                  : '将关闭 OAuth，仅接受静态令牌。'}
            </p>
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
      )}
      {conflict && <p role="alert">配置已更新，请取消修改后重新编辑。</p>}
      {(error || probe.error) && (
        <p className="text-rust" role="alert">
          {error || getErrorMessage(probe.error)}
        </p>
      )}
      {message && (
        <p className="text-pine" role="status">
          {message}
        </p>
      )}
    </Card>
  );
}

function ListField({
  title,
  hint,
  items,
  change,
}: {
  title: string;
  hint: string;
  items: string[];
  change: (items: string[]) => void;
}) {
  return (
    <fieldset className="min-w-0 space-y-2">
      <legend>{title}</legend>
      <p className="text-xs text-ink-muted">{hint}</p>
      {items.map((item, index) => (
        <div className="flex gap-2" key={index}>
          <Input
            aria-label={title + ' ' + (index + 1)}
            value={item}
            onChange={(e) => change(items.map((v, i) => (i === index ? e.target.value.trim() : v)))}
          />
          <Button variant="ghost" onClick={() => change(items.filter((_, i) => i !== index))}>
            移除
          </Button>
        </div>
      ))}
      <Button size="sm" onClick={() => change([...items, ''])}>
        添加{title.split('（')[0]}
      </Button>
    </fieldset>
  );
}
