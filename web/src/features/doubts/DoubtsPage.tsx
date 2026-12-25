import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { ArrowUpRight } from 'lucide-react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { conceptTreeQueryOptions } from '@/features/concepts/queries';
import { formatDoubtStatus, formatExpressionKind } from '@/lib/format';
import { cn } from '@/lib/cn';
import { doubtsInfiniteQueryOptions, type DoubtFilterPreset } from './queries';

const FILTER_OPTIONS: { value: DoubtFilterPreset; label: string }[] = [
  { value: 'open', label: '待解决' },
  { value: 'unknown', label: '待确认' },
  { value: 'resolved', label: '已解决' },
  { value: 'all', label: '全部' },
];

/**
 * 疑惑追踪页面（/doubts）。
 * 默认展示未解决与部分解决的疑惑，可按状态或概念切换查看。
 */
export function DoubtsPage() {
  const navigate = useNavigate();
  const search = useSearch({ from: '/_shell/doubts' });
  const preset: DoubtFilterPreset = search.status ?? 'open';

  const treeQuery = useQuery(conceptTreeQueryOptions());
  const concepts = treeQuery.data?.items ?? [];

  const doubtsQuery = useInfiniteQuery(
    doubtsInfiniteQueryOptions({ preset, conceptId: search.concept }),
  );
  const items = doubtsQuery.data?.pages.flatMap((page) => page.items) ?? [];

  const setPreset = (next: DoubtFilterPreset) => {
    void navigate({
      to: '/doubts',
      search: { ...search, status: next },
    });
  };

  const toggleConcept = (conceptId: string) => {
    void navigate({
      to: '/doubts',
      search: {
        ...search,
        concept: search.concept === conceptId ? undefined : conceptId,
      },
    });
  };

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-4xl space-y-5">
        <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4 pl-10 md:pl-0">
          <div>
            <h1 className="font-serif text-2xl font-semibold text-pine">疑惑</h1>
            <p className="mt-1 text-sm text-ink-muted">集中查看尚未弄清或需要后续验证的问题</p>
          </div>
          {items.length > 0 ? <Badge variant="sage">共 {items.length} 条</Badge> : null}
        </header>

        {/* 状态筛选 */}
        <div className="space-y-3">
          <div className="flex flex-wrap gap-2">
            {FILTER_OPTIONS.map((option) => {
              const active = preset === option.value;
              return (
                <button
                  key={option.value}
                  type="button"
                  onClick={() => setPreset(option.value)}
                  className={
                    active
                      ? 'rounded-full border border-pine bg-pine px-3.5 py-1.5 text-xs font-medium text-pine-foreground cursor-pointer'
                      : 'rounded-full border border-line bg-surface px-3.5 py-1.5 text-xs font-medium text-ink-muted transition-colors hover:border-sage hover:text-pine cursor-pointer'
                  }
                >
                  {option.label}
                </button>
              );
            })}
          </div>

          {concepts.length > 0 ? (
            <div className="flex flex-wrap gap-1.5">
              {concepts.slice(0, 12).map((concept) => {
                const active = search.concept === concept.id;
                return (
                  <button
                    key={concept.id}
                    type="button"
                    onClick={() => toggleConcept(concept.id)}
                    className={
                      active
                        ? 'rounded-full border border-sage bg-sage-tint px-3 py-1 text-xs font-medium text-pine cursor-pointer'
                        : 'rounded-full border border-line bg-surface px-3 py-1 text-xs text-ink-muted transition-colors hover:border-sage hover:text-pine cursor-pointer'
                    }
                  >
                    {concept.title}
                  </button>
                );
              })}
            </div>
          ) : null}
        </div>

        {/* 列表主体 */}
        {doubtsQuery.isLoading ? (
          <div className="space-y-3">
            <div className="h-28 animate-pulse rounded-[var(--radius-card)] bg-surface" />
            <div className="h-28 animate-pulse rounded-[var(--radius-card)] bg-surface" />
          </div>
        ) : doubtsQuery.error ? (
          <Card className="border-rust/30 bg-rust-tint text-sm text-rust">
            {getErrorMessage(doubtsQuery.error, '加载疑惑列表失败')}
          </Card>
        ) : items.length === 0 ? (
          <Card className="py-12 text-center">
            <p className="font-serif text-lg font-medium text-pine">当前筛选下暂无疑惑</p>
            <p className="mt-1.5 text-sm text-ink-muted">
              可以切换上方状态查看「待确认」或「已解决」条目。
            </p>
          </Card>
        ) : (
          <div className="space-y-3">
            {items.map((row) => (
              <Card
                key={`${row.session_id}-${row.doubt.id}`}
                className={cn(
                  'relative space-y-3 overflow-hidden border-l-[3px] transition-[border-color,box-shadow,transform] duration-200 hover:-translate-y-0.5 hover:shadow-sm',
                  row.doubt.status === 'unresolved' && 'border-l-rust',
                  row.doubt.status === 'partial' && 'border-l-brass',
                  row.doubt.status === 'resolved' && 'border-l-sage',
                  row.doubt.status === 'unknown' && 'border-l-line-strong',
                )}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Badge
                    variant={
                      row.doubt.status === 'unresolved'
                        ? 'rust'
                        : row.doubt.status === 'partial'
                          ? 'brass'
                          : row.doubt.status === 'resolved'
                            ? 'sage'
                            : 'neutral'
                    }
                  >
                    {formatDoubtStatus(row.doubt.status)}
                  </Badge>
                  <Link
                    to="/sessions/$sessionId"
                    params={{ sessionId: row.session_id }}
                    className="inline-flex items-center gap-1 rounded-full border border-line bg-paper px-3 py-1 text-xs font-medium text-pine transition-colors hover:border-sage hover:bg-sage-tint"
                  >
                    <span>{row.session_title}</span>
                    <ArrowUpRight className="h-3.5 w-3.5" />
                  </Link>
                </div>

                <p className="text-[15px] font-medium leading-relaxed text-ink">
                  {row.doubt.point}
                </p>

                {row.expression ? (
                  <blockquote className="rounded-[var(--radius-panel)] border-l-[3px] border-brass bg-paper/60 px-3.5 py-2.5 text-sm leading-relaxed text-ink-muted">
                    <span className="mr-2 inline-block rounded-full bg-sage-tint px-2 py-0.5 text-[11px] font-medium text-pine">
                      {formatExpressionKind(row.expression.kind)}
                    </span>
                    {row.expression.statement}
                  </blockquote>
                ) : null}

                {row.doubt.resolution ? (
                  <p className="text-xs leading-relaxed text-ink-muted">
                    进展：{row.doubt.resolution}
                  </p>
                ) : null}
              </Card>
            ))}

            {doubtsQuery.hasNextPage ? (
              <div className="flex justify-center pt-2">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void doubtsQuery.fetchNextPage()}
                  disabled={doubtsQuery.isFetchingNextPage}
                >
                  {doubtsQuery.isFetchingNextPage ? '加载中...' : '加载更多'}
                </Button>
              </div>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}
