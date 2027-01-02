import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { BookOpen, Search, X } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { ErrorNotice, LoadMoreButton } from '@/components/ui/feedback';
import { Input } from '@/components/ui/input';
import { conceptTreeQueryOptions } from '@/features/concepts/queries';
import { formatDateTime, formatExpressionKind } from '@/lib/format';
import { sessionListInfiniteQueryOptions } from './queries';

const VISIBLE_CONCEPT_LIMIT = 14;

/**
 * 学习记录时间线页面（/sessions）。
 * 支持关键词检索、按概念筛选与游标加载更多。
 */
export function SessionsPage() {
  const navigate = useNavigate();
  const search = useSearch({ from: '/_shell/sessions' });
  const urlQuery = search.q ?? '';
  const [keywordInput, setKeywordInput] = useState(urlQuery);
  const [syncedQuery, setSyncedQuery] = useState(urlQuery);
  if (urlQuery !== syncedQuery) {
    setSyncedQuery(urlQuery);
    setKeywordInput(urlQuery);
  }

  const treeQuery = useQuery(conceptTreeQueryOptions());
  const concepts = treeQuery.data?.items ?? [];

  const visibleConcepts = (() => {
    const base: Array<{ id: string; title: string }> = concepts.slice(0, VISIBLE_CONCEPT_LIMIT);
    if (!search.concept || base.some((concept) => concept.id === search.concept)) {
      return base;
    }
    const selected = concepts.find((concept) => concept.id === search.concept);
    if (selected) {
      return [...base, selected];
    }
    return treeQuery.isLoading ? base : [...base, { id: search.concept, title: search.concept }];
  })();

  const sessionsQuery = useInfiniteQuery(
    sessionListInfiniteQueryOptions({
      query: search.q,
      concept_id: search.concept,
      provider: search.provider,
    }),
  );

  const items = sessionsQuery.data?.pages.flatMap((page) => page.items) ?? [];

  const handleSubmitSearch = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = keywordInput.trim();
    setKeywordInput(trimmed);
    void navigate({
      to: '/sessions',
      search: {
        ...search,
        q: trimmed || undefined,
      },
    });
  };

  const handleSelectConcept = (conceptId: string) => {
    void navigate({
      to: '/sessions',
      search: {
        ...search,
        concept: search.concept === conceptId ? undefined : conceptId,
      },
    });
  };

  const handleClearFilters = () => {
    setKeywordInput('');
    void navigate({ to: '/sessions', search: {} });
  };

  const hasFilters = Boolean(search.q || search.concept || search.provider);

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-4xl space-y-5">
        <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4 pl-10 md:pl-0">
          <div>
            <h1 className="font-serif text-2xl font-semibold text-pine">学习记录</h1>
            <p className="mt-1 text-sm text-ink-muted">
              按时间顺序浏览历史讨论、个人表达与待解问题
            </p>
          </div>
          {items.length > 0 ? <Badge variant="sage">已加载 {items.length} 条</Badge> : null}
        </header>

        <div className="space-y-3">
          <form onSubmit={handleSubmitSearch} className="flex gap-2">
            <div className="relative flex-1">
              <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-muted" />
              <Input
                value={keywordInput}
                onChange={(e) => setKeywordInput(e.target.value)}
                placeholder="按标题、表达或关注点搜索..."
                className="bg-surface pl-10"
              />
            </div>
            <Button type="submit" variant="primary">
              搜索
            </Button>
            {hasFilters ? (
              <Button type="button" variant="ghost" onClick={handleClearFilters}>
                <X className="h-4 w-4" />
                清除
              </Button>
            ) : null}
          </form>

          {visibleConcepts.length > 0 ? (
            <div className="flex flex-wrap gap-1.5">
              {visibleConcepts.map((concept) => {
                const active = search.concept === concept.id;
                return (
                  <button
                    key={concept.id}
                    type="button"
                    onClick={() => handleSelectConcept(concept.id)}
                    className={
                      active
                        ? 'cursor-pointer rounded-full border border-pine bg-pine px-3 py-1 text-xs font-medium text-pine-foreground'
                        : 'cursor-pointer rounded-full border border-line bg-surface px-3 py-1 text-xs font-medium text-ink-muted transition-colors hover:border-sage hover:text-pine'
                    }
                  >
                    {concept.title}
                  </button>
                );
              })}
            </div>
          ) : null}
        </div>

        {sessionsQuery.isLoading ? (
          <div className="space-y-3">
            <div className="h-28 animate-pulse rounded-[var(--radius-card)] bg-surface" />
            <div className="h-28 animate-pulse rounded-[var(--radius-card)] bg-surface" />
          </div>
        ) : sessionsQuery.error ? (
          <ErrorNotice
            variant="card"
            message={getErrorMessage(sessionsQuery.error, '加载学习记录失败')}
          />
        ) : items.length === 0 ? (
          <Card className="py-12 text-center">
            <p className="font-serif text-lg font-medium text-pine">没有找到学习记录</p>
            <p className="mt-1.5 text-sm text-ink-muted">
              {hasFilters ? '可以尝试调整关键词或清除筛选条件。' : '还没有保存任何学习记录。'}
            </p>
          </Card>
        ) : (
          <div className="relative space-y-4 pl-0 sm:pl-8">
            <div className="pointer-events-none absolute bottom-4 left-3 top-4 hidden w-px bg-gradient-to-b from-brass/65 via-sage/45 to-transparent sm:block" />
            {items.map((session) => (
              <div key={session.id} className="relative">
                <span className="absolute left-[-1.58rem] top-7 hidden h-3 w-3 rounded-full border-2 border-brass bg-paper shadow-[0_0_0_3px_var(--color-paper)] sm:block" />
                <Link
                  to="/sessions/$sessionId"
                  params={{ sessionId: session.id }}
                  className="block focus:outline-none"
                >
                  <Card className="relative space-y-3 transition-[border-color,box-shadow,transform] duration-200 hover:-translate-y-0.5 hover:border-sage hover:shadow-sm">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0">
                        <h2 className="flex items-center gap-2 font-serif text-lg font-semibold text-ink">
                          <BookOpen className="h-4 w-4 shrink-0 text-pine" />
                          <span>{session.title}</span>
                        </h2>
                        {session.started_at ? (
                          <div className="mt-1 font-mono text-xs text-ink-muted">
                            {formatDateTime(session.started_at)}
                          </div>
                        ) : null}
                      </div>
                      {session.open_doubts > 0 ? (
                        <Badge variant="rust">{session.open_doubts} 个待解疑惑</Badge>
                      ) : null}
                    </div>

                    {session.user_focus_range.length > 0 ? (
                      <div className="flex flex-wrap gap-1.5">
                        {session.user_focus_range.map((focus) => (
                          <Badge key={focus} variant="sage">
                            {focus}
                          </Badge>
                        ))}
                      </div>
                    ) : null}

                    {session.user_expressions.length > 0 ? (
                      <div className="space-y-1.5 rounded-2xl border border-line bg-paper/70 px-3.5 py-2.5">
                        {session.user_expressions.map((thought, idx) => (
                          <p
                            key={`${session.id}-t-${idx}`}
                            className="text-sm leading-relaxed text-ink"
                          >
                            <span className="mr-2 inline-block rounded-full bg-sage-tint px-2 py-0.5 text-[11px] font-medium text-pine">
                              {formatExpressionKind(thought.kind)}
                            </span>
                            {thought.statement}
                          </p>
                        ))}
                      </div>
                    ) : null}
                  </Card>
                </Link>
              </div>
            ))}

            <LoadMoreButton
              hasNextPage={sessionsQuery.hasNextPage}
              isFetchingNextPage={sessionsQuery.isFetchingNextPage}
              onLoadMore={() => void sessionsQuery.fetchNextPage()}
            />
          </div>
        )}
      </div>
    </div>
  );
}
