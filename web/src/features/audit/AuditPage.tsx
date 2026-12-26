import { useInfiniteQuery } from '@tanstack/react-query';
import { RefreshCw, Search, X } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { formatActor, formatAuthEvent, formatDateTime } from '@/lib/format';
import {
  accessLogsInfiniteQueryOptions,
  authEventsInfiniteQueryOptions,
  mcpCallsInfiniteQueryOptions,
  type AccessActorFilter,
  type AuthEventFilter,
  type MCPCallStatusFilter,
} from './queries';

const AUTH_EVENT_OPTIONS: { value: AuthEventFilter | ''; label: string }[] = [
  { value: '', label: '全部事件' },
  { value: 'login_ok', label: '登录成功' },
  { value: 'login_fail', label: '登录失败' },
  { value: 'logout', label: '退出登录' },
  { value: 'kick', label: '移除设备' },
  { value: 'settings_updated', label: '修改设置' },
];

const ACTOR_OPTIONS: { value: AccessActorFilter | ''; label: string }[] = [
  { value: '', label: '全部身份' },
  { value: 'anonymous', label: '访客' },
  { value: 'admin', label: '管理员' },
];
const MCP_STATUS_OPTIONS: { value: MCPCallStatusFilter | ''; label: string }[] = [
  { value: '', label: '全部结果' },
  { value: 'success', label: '成功' },
  { value: 'business_error', label: '业务错误' },
  { value: 'internal_error', label: '内部错误' },
];

/**
 * 独立侧边栏一级页面：安全审计与访问记录（/audit）。
 */
export function AuditPage() {
  const [section, setSection] = useState<'auth' | 'access' | 'mcp'>('auth');
  const [eventFilter, setEventFilter] = useState<AuthEventFilter | ''>('');
  const [actorFilter, setActorFilter] = useState<AccessActorFilter | ''>('');
  const [mcpStatusFilter, setMcpStatusFilter] = useState<MCPCallStatusFilter | ''>('');
  const [toolInput, setToolInput] = useState('');
  const [appliedTool, setAppliedTool] = useState('');
  const [ipInput, setIpInput] = useState('');
  const [appliedIp, setAppliedIp] = useState('');

  const authQuery = useInfiniteQuery({
    ...authEventsInfiniteQueryOptions({
      event: eventFilter || undefined,
      ip: appliedIp || undefined,
    }),
    enabled: section === 'auth',
  });

  const accessQuery = useInfiniteQuery({
    ...accessLogsInfiniteQueryOptions({
      actor: actorFilter || undefined,
      ip: appliedIp || undefined,
    }),
    enabled: section === 'access',
  });

  const mcpQuery = useInfiniteQuery({
    ...mcpCallsInfiniteQueryOptions({
      tool: appliedTool || undefined,
      status: mcpStatusFilter || undefined,
      ip: appliedIp || undefined,
    }),
    enabled: section === 'mcp',
  });

  const handleIpSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setAppliedIp(ipInput.trim());
  };

  const handleToolSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setAppliedTool(toolInput.trim());
  };

  const authItems = authQuery.data?.pages.flatMap((p) => p.items) ?? [];
  const accessItems = accessQuery.data?.pages.flatMap((p) => p.items) ?? [];
  const mcpItems = mcpQuery.data?.pages.flatMap((p) => p.items) ?? [];

  const activeQuery =
    section === 'auth' ? authQuery : section === 'access' ? accessQuery : mcpQuery;

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-4xl space-y-5">
        <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4 pl-10 md:pl-0">
          <div>
            <h1 className="font-serif text-2xl font-semibold text-pine">日志与审计</h1>
            <p className="mt-1 text-sm text-ink-muted">查看登录安全事件与近期访问记录</p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void activeQuery.refetch()}
            disabled={activeQuery.isFetching}
          >
            <RefreshCw className="h-3.5 w-3.5" />
            刷新
          </Button>
        </header>

        {/* 分组切换与筛选 */}
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="inline-flex self-start rounded-full border border-line bg-surface p-1">
            <button
              type="button"
              onClick={() => setSection('auth')}
              className={
                section === 'auth'
                  ? 'rounded-full bg-pine px-4 py-1.5 text-xs font-medium text-pine-foreground cursor-pointer'
                  : 'rounded-full px-4 py-1.5 text-xs font-medium text-ink-muted hover:text-pine cursor-pointer'
              }
            >
              安全记录
            </button>
            <button
              type="button"
              onClick={() => setSection('access')}
              className={
                section === 'access'
                  ? 'rounded-full bg-pine px-4 py-1.5 text-xs font-medium text-pine-foreground cursor-pointer'
                  : 'rounded-full px-4 py-1.5 text-xs font-medium text-ink-muted hover:text-pine cursor-pointer'
              }
            >
              访问记录
            </button>
            <button
              type="button"
              onClick={() => setSection('mcp')}
              className={
                section === 'mcp'
                  ? 'rounded-full bg-pine px-4 py-1.5 text-xs font-medium text-pine-foreground cursor-pointer'
                  : 'rounded-full px-4 py-1.5 text-xs font-medium text-ink-muted hover:text-pine cursor-pointer'
              }
            >
              MCP 调用
            </button>
          </div>

          {section === 'mcp' ? (
            <form onSubmit={handleToolSubmit} className="flex items-center gap-2">
              <Input
                value={toolInput}
                onChange={(e) => setToolInput(e.target.value)}
                placeholder="按工具名筛选"
                className="h-9 w-44 bg-surface font-mono text-xs"
              />
              <Button type="submit" variant="outline" size="sm">
                筛选
              </Button>
            </form>
          ) : null}

          <form onSubmit={handleIpSubmit} className="flex items-center gap-2">
            <div className="relative w-52">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-ink-muted" />
              <Input
                value={ipInput}
                onChange={(e) => setIpInput(e.target.value)}
                placeholder="按 IP 筛选"
                className="h-9 bg-surface pl-8 font-mono text-xs"
              />
            </div>
            <Button type="submit" variant="outline" size="sm">
              筛选
            </Button>
            {appliedIp ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  setIpInput('');
                  setAppliedIp('');
                }}
              >
                <X className="h-3.5 w-3.5" />
              </Button>
            ) : null}
          </form>
        </div>

        {/* 二级筛选标签 */}
        <div className="flex flex-wrap gap-1.5">
          {section === 'auth'
            ? AUTH_EVENT_OPTIONS.map((opt) => (
                <button
                  key={opt.label}
                  type="button"
                  onClick={() => setEventFilter(opt.value)}
                  className={
                    eventFilter === opt.value
                      ? 'rounded-full border border-sage bg-sage-tint px-3 py-1 text-xs font-medium text-pine cursor-pointer'
                      : 'rounded-full border border-line bg-surface px-3 py-1 text-xs text-ink-muted hover:border-sage hover:text-pine cursor-pointer'
                  }
                >
                  {opt.label}
                </button>
              ))
            : section === 'access'
              ? ACTOR_OPTIONS.map((opt) => (
                  <button
                    key={opt.label}
                    type="button"
                    onClick={() => setActorFilter(opt.value)}
                    className={
                      actorFilter === opt.value
                        ? 'rounded-full border border-sage bg-sage-tint px-3 py-1 text-xs font-medium text-pine cursor-pointer'
                        : 'rounded-full border border-line bg-surface px-3 py-1 text-xs text-ink-muted hover:border-sage hover:text-pine cursor-pointer'
                    }
                  >
                    {opt.label}
                  </button>
                ))
              : MCP_STATUS_OPTIONS.map((opt) => (
                  <button
                    key={opt.label}
                    type="button"
                    onClick={() => setMcpStatusFilter(opt.value)}
                    className={
                      mcpStatusFilter === opt.value
                        ? 'rounded-full border border-sage bg-sage-tint bg-sage-tint px-3 py-1 text-xs font-medium text-pine cursor-pointer'
                        : 'rounded-full border border-line bg-surface px-3 py-1 text-xs text-ink-muted hover:border-sage hover:text-pine cursor-pointer'
                    }
                  >
                    {opt.label}
                  </button>
                ))}
        </div>

        {/* 记录列表 */}
        {activeQuery.isLoading ? (
          <div className="space-y-2.5">
            <div className="h-16 animate-pulse rounded-2xl bg-surface" />
            <div className="h-16 animate-pulse rounded-2xl bg-surface" />
            <div className="h-16 animate-pulse rounded-2xl bg-surface" />
          </div>
        ) : activeQuery.error ? (
          <Card className="border-rust/30 bg-rust-tint text-sm text-rust">
            {getErrorMessage(activeQuery.error, '加载日志失败')}
          </Card>
        ) : section === 'auth' ? (
          authItems.length === 0 ? (
            <Card className="py-12 text-center text-sm text-ink-muted">暂无匹配的安全记录</Card>
          ) : (
            <div className="space-y-2.5">
              {authItems.map((item) => (
                <Card
                  key={item.id}
                  className="flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge
                        variant={
                          item.event === 'login_fail'
                            ? 'rust'
                            : item.event === 'settings_updated' || item.event === 'kick'
                              ? 'brass'
                              : item.event === 'login_ok'
                                ? 'sage'
                                : 'neutral'
                        }
                      >
                        {formatAuthEvent(item.event)}
                      </Badge>
                      {item.detail ? <span className="text-sm text-ink">{item.detail}</span> : null}
                    </div>
                    {item.user_agent ? (
                      <p className="truncate font-mono text-[11px] text-ink-muted">
                        {item.user_agent}
                      </p>
                    ) : null}
                  </div>
                  <div className="shrink-0 font-mono text-xs text-ink-muted sm:text-right">
                    <div>{item.ip}</div>
                    <div className="text-[11px]">{formatDateTime(item.created_at)}</div>
                  </div>
                </Card>
              ))}
              {authQuery.hasNextPage ? (
                <div className="flex justify-center pt-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => void authQuery.fetchNextPage()}
                    disabled={authQuery.isFetchingNextPage}
                  >
                    {authQuery.isFetchingNextPage ? '加载中...' : '加载更多'}
                  </Button>
                </div>
              ) : null}
            </div>
          )
        ) : section === 'access' ? (
          accessItems.length === 0 ? (
            <Card className="py-12 text-center text-sm text-ink-muted">暂无匹配的访问记录</Card>
          ) : (
            <div className="space-y-2.5">
              {accessItems.map((item) => (
                <Card
                  key={item.id}
                  className="flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge variant={item.actor === 'admin' ? 'pine' : 'neutral'}>
                        {formatActor(item.actor)}
                      </Badge>
                      <span className="font-mono text-xs font-medium text-ink">
                        {item.method} {item.path}
                      </span>
                      <Badge
                        variant={
                          item.status >= 500 ? 'rust' : item.status >= 400 ? 'brass' : 'sage'
                        }
                      >
                        {item.status}
                      </Badge>
                    </div>
                    {item.user_agent ? (
                      <p className="truncate font-mono text-[11px] text-ink-muted">
                        {item.user_agent}
                      </p>
                    ) : null}
                  </div>
                  <div className="shrink-0 font-mono text-xs text-ink-muted sm:text-right">
                    <div>{item.ip}</div>
                    <div className="text-[11px]">{formatDateTime(item.created_at)}</div>
                  </div>
                </Card>
              ))}
              {accessQuery.hasNextPage ? (
                <div className="flex justify-center pt-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => void accessQuery.fetchNextPage()}
                    disabled={accessQuery.isFetchingNextPage}
                  >
                    {accessQuery.isFetchingNextPage ? '加载中...' : '加载更多'}
                  </Button>
                </div>
              ) : null}
            </div>
          )
        ) : mcpItems.length === 0 ? (
          <Card className="py-12 text-center text-sm text-ink-muted">暂无匹配的 MCP 调用</Card>
        ) : (
          <div className="space-y-2.5">
            {mcpItems.map((item) => (
              <Card
                key={item.id}
                className="flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant="pine">MCP</Badge>
                    <span className="font-mono text-xs font-medium text-ink">{item.tool}</span>
                    <Badge
                      variant={
                        item.status === 'success'
                          ? 'sage'
                          : item.status === 'internal_error'
                            ? 'rust'
                            : 'brass'
                      }
                    >
                      {item.status === 'success'
                        ? '成功'
                        : item.status === 'internal_error'
                          ? '内部错误'
                          : '业务错误'}
                    </Badge>
                    {item.action ? <Badge variant="neutral">{item.action}</Badge> : null}
                  </div>
                  <p className="truncate text-xs text-ink-muted">
                    {item.client_name || '未知客户端'}
                    {item.client_version ? ` · ${item.client_version}` : ''}
                    {item.problem_code ? ` · ${item.problem_code}` : ''}
                  </p>
                </div>
                <div className="shrink-0 font-mono text-xs text-ink-muted sm:text-right">
                  <div>{item.ip || item.transport}</div>
                  <div>
                    {item.duration_ms} ms · {formatDateTime(item.created_at)}
                  </div>
                </div>
              </Card>
            ))}
            {mcpQuery.hasNextPage ? (
              <div className="flex justify-center pt-2">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void mcpQuery.fetchNextPage()}
                  disabled={mcpQuery.isFetchingNextPage}
                >
                  {mcpQuery.isFetchingNextPage ? '加载中...' : '加载更多'}
                </Button>
              </div>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}
