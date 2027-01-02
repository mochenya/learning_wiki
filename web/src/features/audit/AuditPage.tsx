import { useInfiniteQuery } from '@tanstack/react-query';
import { RefreshCw, Search, X } from 'lucide-react';
import { useState, type FormEvent, type ReactNode } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge, type BadgeProps } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { ErrorNotice, LoadMoreButton } from '@/components/ui/feedback';
import { Input } from '@/components/ui/input';
import {
  ACTOR_LABELS,
  AUTH_EVENT_LABELS,
  MCP_CALL_STATUS_LABELS,
  formatActor,
  formatAuthEvent,
  formatDateTime,
  formatMCPCallStatus,
} from '@/lib/format';
import {
  accessLogsInfiniteQueryOptions,
  authEventsInfiniteQueryOptions,
  mcpCallsInfiniteQueryOptions,
  type AccessActorFilter,
  type AuthEventFilter,
  type MCPCallStatusFilter,
} from './queries';

type AuditSection = 'auth' | 'access' | 'mcp';
type AuditBadgeVariant = NonNullable<BadgeProps['variant']>;

interface FilterOption<T extends string> {
  value: T | '';
  label: string;
}

const AUDIT_SECTIONS: readonly { value: AuditSection; label: string }[] = [
  { value: 'auth', label: '安全记录' },
  { value: 'access', label: '访问记录' },
  { value: 'mcp', label: 'MCP 调用' },
];

function buildFilterOptions<T extends string>(
  allLabel: string,
  labels: Readonly<Record<T, string>>,
): FilterOption<T>[] {
  return [
    { value: '', label: allLabel },
    ...(Object.entries(labels) as [T, string][]).map(([value, label]) => ({ value, label })),
  ];
}

const AUTH_EVENT_OPTIONS = buildFilterOptions<AuthEventFilter>('全部事件', AUTH_EVENT_LABELS);
const ACTOR_OPTIONS = buildFilterOptions<AccessActorFilter>('全部身份', ACTOR_LABELS);
const MCP_STATUS_OPTIONS = buildFilterOptions<MCPCallStatusFilter>(
  '全部结果',
  MCP_CALL_STATUS_LABELS,
);

const AUTH_EVENT_BADGE_VARIANT: Record<AuthEventFilter, AuditBadgeVariant> = {
  login_ok: 'sage',
  login_fail: 'rust',
  logout: 'neutral',
  kick: 'brass',
  settings_updated: 'brass',
};

const MCP_STATUS_BADGE_VARIANT: Record<MCPCallStatusFilter, AuditBadgeVariant> = {
  success: 'sage',
  business_error: 'brass',
  internal_error: 'rust',
};

function TextFilterForm({
  applied,
  placeholder,
  inputClassName,
  showSearchIcon = false,
  clearLabel,
  onApply,
}: {
  applied: string;
  placeholder: string;
  inputClassName: string;
  showSearchIcon?: boolean;
  clearLabel: string;
  onApply: (next: string) => void;
}) {
  const [draft, setDraft] = useState(applied);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = draft.trim();
    setDraft(trimmed);
    onApply(trimmed);
  };

  const handleClear = () => {
    setDraft('');
    onApply('');
  };

  return (
    <form onSubmit={handleSubmit} className="flex items-center gap-2">
      <div className="relative">
        {showSearchIcon ? (
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-ink-muted" />
        ) : null}
        <Input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={placeholder}
          className={inputClassName}
        />
      </div>
      <Button type="submit" variant="outline" size="sm">
        筛选
      </Button>
      {applied ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-label={clearLabel}
          onClick={handleClear}
        >
          <X className="h-3.5 w-3.5" />
        </Button>
      ) : null}
    </form>
  );
}

function FilterPills<T extends string>({
  options,
  value,
  onChange,
}: {
  options: readonly FilterOption<T>[];
  value: T | '';
  onChange: (next: T | '') => void;
}) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {options.map((opt) => (
        <button
          key={opt.value || 'all'}
          type="button"
          onClick={() => onChange(opt.value)}
          className={
            value === opt.value
              ? 'cursor-pointer rounded-full border border-sage bg-sage-tint px-3 py-1 text-xs font-medium text-pine'
              : 'cursor-pointer rounded-full border border-line bg-surface px-3 py-1 text-xs text-ink-muted hover:border-sage hover:text-pine'
          }
        >
          {opt.label}
        </button>
      ))}
    </div>
  );
}

function AuditRowCard({
  header,
  subtitle,
  subtitleClassName = 'truncate font-mono text-[11px] text-ink-muted',
  metaPrimary,
  metaSecondary,
}: {
  header: ReactNode;
  subtitle?: string | undefined;
  subtitleClassName?: string;
  metaPrimary: string;
  metaSecondary: string;
}) {
  return (
    <Card className="flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0 space-y-1">
        <div className="flex flex-wrap items-center gap-2">{header}</div>
        {subtitle ? <p className={subtitleClassName}>{subtitle}</p> : null}
      </div>
      <div className="shrink-0 font-mono text-xs text-ink-muted sm:text-right">
        <div>{metaPrimary}</div>
        <div className="text-[11px]">{metaSecondary}</div>
      </div>
    </Card>
  );
}

/**
 * 独立侧边栏一级页面：安全审计、访问记录与 MCP 调用日志（/audit）。
 */
export function AuditPage() {
  const [section, setSection] = useState<AuditSection>('auth');
  const [eventFilter, setEventFilter] = useState<AuthEventFilter | ''>('');
  const [actorFilter, setActorFilter] = useState<AccessActorFilter | ''>('');
  const [mcpStatusFilter, setMcpStatusFilter] = useState<MCPCallStatusFilter | ''>('');
  const [appliedTool, setAppliedTool] = useState('');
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

  const activeQuery =
    section === 'auth' ? authQuery : section === 'access' ? accessQuery : mcpQuery;

  const { emptyMessage, rows } =
    section === 'auth'
      ? {
          emptyMessage: '暂无匹配的安全记录',
          rows: (authQuery.data?.pages.flatMap((p) => p.items) ?? []).map((item) => (
            <AuditRowCard
              key={item.id}
              header={
                <>
                  <Badge variant={AUTH_EVENT_BADGE_VARIANT[item.event]}>
                    {formatAuthEvent(item.event)}
                  </Badge>
                  {item.detail ? <span className="text-sm text-ink">{item.detail}</span> : null}
                </>
              }
              subtitle={item.user_agent || undefined}
              metaPrimary={item.ip}
              metaSecondary={formatDateTime(item.created_at)}
            />
          )),
        }
      : section === 'access'
        ? {
            emptyMessage: '暂无匹配的访问记录',
            rows: (accessQuery.data?.pages.flatMap((p) => p.items) ?? []).map((item) => (
              <AuditRowCard
                key={item.id}
                header={
                  <>
                    <Badge variant={item.actor === 'admin' ? 'pine' : 'neutral'}>
                      {formatActor(item.actor)}
                    </Badge>
                    <span className="font-mono text-xs font-medium text-ink">
                      {item.method} {item.path}
                    </span>
                    <Badge
                      variant={item.status >= 500 ? 'rust' : item.status >= 400 ? 'brass' : 'sage'}
                    >
                      {item.status}
                    </Badge>
                  </>
                }
                subtitle={item.user_agent || undefined}
                metaPrimary={item.ip}
                metaSecondary={formatDateTime(item.created_at)}
              />
            )),
          }
        : {
            emptyMessage: '暂无匹配的 MCP 调用',
            rows: (mcpQuery.data?.pages.flatMap((p) => p.items) ?? []).map((item) => (
              <AuditRowCard
                key={item.id}
                header={
                  <>
                    <Badge variant="pine">MCP</Badge>
                    <span className="font-mono text-xs font-medium text-ink">{item.tool}</span>
                    <Badge variant={MCP_STATUS_BADGE_VARIANT[item.status]}>
                      {formatMCPCallStatus(item.status)}
                    </Badge>
                    {item.action ? <Badge variant="neutral">{item.action}</Badge> : null}
                  </>
                }
                subtitle={[item.client_name || '未知客户端', item.client_version, item.problem_code]
                  .filter(Boolean)
                  .join(' · ')}
                subtitleClassName="truncate text-xs text-ink-muted"
                metaPrimary={item.ip || item.transport}
                metaSecondary={`${item.duration_ms} ms · ${formatDateTime(item.created_at)}`}
              />
            )),
          };

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-4xl space-y-5">
        <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4 pl-10 md:pl-0">
          <div>
            <h1 className="font-serif text-2xl font-semibold text-pine">日志与审计</h1>
            <p className="mt-1 text-sm text-ink-muted">
              查看登录安全事件、近期访问记录与 MCP 工具调用日志
            </p>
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

        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="inline-flex self-start rounded-full border border-line bg-surface p-1">
            {AUDIT_SECTIONS.map((tab) => (
              <button
                key={tab.value}
                type="button"
                onClick={() => setSection(tab.value)}
                className={
                  section === tab.value
                    ? 'cursor-pointer rounded-full bg-pine px-4 py-1.5 text-xs font-medium text-pine-foreground'
                    : 'cursor-pointer rounded-full px-4 py-1.5 text-xs font-medium text-ink-muted hover:text-pine'
                }
              >
                {tab.label}
              </button>
            ))}
          </div>

          {section === 'mcp' ? (
            <TextFilterForm
              applied={appliedTool}
              placeholder="按工具名筛选"
              inputClassName="h-9 w-44 bg-surface font-mono text-xs"
              clearLabel="清除工具名筛选"
              onApply={setAppliedTool}
            />
          ) : null}

          <TextFilterForm
            applied={appliedIp}
            placeholder="按 IP 筛选"
            inputClassName="h-9 w-52 bg-surface pl-8 font-mono text-xs"
            showSearchIcon
            clearLabel="清除 IP 筛选"
            onApply={setAppliedIp}
          />
        </div>

        {section === 'auth' ? (
          <FilterPills options={AUTH_EVENT_OPTIONS} value={eventFilter} onChange={setEventFilter} />
        ) : section === 'access' ? (
          <FilterPills options={ACTOR_OPTIONS} value={actorFilter} onChange={setActorFilter} />
        ) : (
          <FilterPills
            options={MCP_STATUS_OPTIONS}
            value={mcpStatusFilter}
            onChange={setMcpStatusFilter}
          />
        )}

        {activeQuery.isLoading ? (
          <div className="space-y-2.5">
            <div className="h-16 animate-pulse rounded-2xl bg-surface" />
            <div className="h-16 animate-pulse rounded-2xl bg-surface" />
            <div className="h-16 animate-pulse rounded-2xl bg-surface" />
          </div>
        ) : activeQuery.error ? (
          <ErrorNotice
            variant="card"
            message={getErrorMessage(activeQuery.error, '加载日志失败')}
          />
        ) : rows.length === 0 ? (
          <Card className="py-12 text-center text-sm text-ink-muted">{emptyMessage}</Card>
        ) : (
          <div className="space-y-2.5">
            {rows}
            <LoadMoreButton
              hasNextPage={activeQuery.hasNextPage}
              isFetchingNextPage={activeQuery.isFetchingNextPage}
              onLoadMore={() => void activeQuery.fetchNextPage()}
            />
          </div>
        )}
      </div>
    </div>
  );
}
