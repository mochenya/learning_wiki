import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { BookOpen, Network, Search } from 'lucide-react';
import { useEffect, useState } from 'react';
import { apiClient, unwrapApi } from '@/api/client';
import { Badge } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { formatConceptLevel, formatShortDateTime } from '@/lib/format';

export interface CommandSearchDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * 全局快捷搜索弹窗（⌘K / Ctrl+K）。
 * 同时检索概念目录与相关学习记录，点击条目即可跳转到图谱节点或记录详情。
 */
export function CommandSearchDialog({ open, onOpenChange }: CommandSearchDialogProps) {
  const navigate = useNavigate();
  const [rawQuery, setRawQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedQuery(rawQuery.trim());
    }, 180);
    return () => window.clearTimeout(timer);
  }, [rawQuery]);

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      setRawQuery('');
      setDebouncedQuery('');
    }
    onOpenChange(nextOpen);
  };

  const conceptsQuery = useQuery({
    queryKey: ['search', 'concepts', debouncedQuery],
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/concepts', {
        params: {
          query: debouncedQuery ? { query: debouncedQuery, limit: 8 } : { limit: 8 },
        },
      });
      return unwrapApi(res);
    },
    enabled: open,
    staleTime: 15_000,
  });

  const contextQuery = useQuery({
    queryKey: ['search', 'context', debouncedQuery],
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/context', {
        params: { query: { query: debouncedQuery, limit: 5 } },
      });
      return unwrapApi(res);
    },
    enabled: open && debouncedQuery.length > 0,
    staleTime: 15_000,
  });

  const concepts = conceptsQuery.data?.items ?? [];
  const sessions = contextQuery.data?.sessions ?? [];
  const isSearching =
    conceptsQuery.isFetching || (debouncedQuery.length > 0 && contextQuery.isFetching);

  const handleOpenConcept = (conceptId: string) => {
    handleOpenChange(false);
    void navigate({ to: '/', search: { node: conceptId, kind: 'concept' } });
  };

  const handleOpenSession = (sessionId: string) => {
    handleOpenChange(false);
    void navigate({ to: '/sessions/$sessionId', params: { sessionId } });
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="top-[14%] translate-y-0 overflow-hidden p-0">
        <DialogTitle className="sr-only">搜索知识库</DialogTitle>
        <div className="flex items-center gap-2.5 border-b border-line px-4 py-3.5">
          <Search className="h-4 w-4 shrink-0 text-ink-muted" />
          <input
            autoFocus
            type="text"
            value={rawQuery}
            onChange={(e) => setRawQuery(e.target.value)}
            placeholder="搜索概念、关键词或学习问题..."
            className="w-full bg-transparent text-sm text-ink placeholder:text-ink-muted/75 focus:outline-none"
          />
          {isSearching ? (
            <span className="shrink-0 text-xs text-ink-muted">搜索中</span>
          ) : (
            <kbd className="hidden shrink-0 rounded-md border border-line bg-paper px-1.5 py-0.5 font-mono text-[11px] text-ink-muted sm:inline">
              ESC
            </kbd>
          )}
        </div>

        <div className="max-h-[60vh] overflow-y-auto p-3">
          {concepts.length > 0 ? (
            <div className="mb-3">
              <div className="px-2.5 pb-1.5 text-xs font-medium text-ink-muted">
                {debouncedQuery ? '匹配的概念' : '概念目录'}
              </div>
              <div className="space-y-1">
                {concepts.map((concept) => (
                  <button
                    key={concept.id}
                    type="button"
                    onClick={() => handleOpenConcept(concept.id)}
                    className="flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2 text-left text-sm transition-colors hover:bg-sage-tint cursor-pointer"
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <Network className="h-4 w-4 shrink-0 text-sage" />
                      <span className="truncate font-medium text-ink">{concept.title}</span>
                    </span>
                    <Badge variant={concept.level === 'domain' ? 'pine' : 'sage'}>
                      {formatConceptLevel(concept.level)}
                    </Badge>
                  </button>
                ))}
              </div>
            </div>
          ) : null}

          {debouncedQuery && sessions.length > 0 ? (
            <div>
              <div className="px-2.5 pb-1.5 text-xs font-medium text-ink-muted">相关学习记录</div>
              <div className="space-y-1">
                {sessions.map((session) => (
                  <button
                    key={session.id}
                    type="button"
                    onClick={() => handleOpenSession(session.id)}
                    className="flex w-full flex-col gap-1 rounded-xl px-3 py-2.5 text-left transition-colors hover:bg-sage-tint cursor-pointer"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="flex min-w-0 items-center gap-2 text-sm font-medium text-ink">
                        <BookOpen className="h-4 w-4 shrink-0 text-pine" />
                        <span className="truncate">{session.title}</span>
                      </span>
                      {session.started_at ? (
                        <span className="shrink-0 font-mono text-[11px] text-ink-muted">
                          {formatShortDateTime(session.started_at)}
                        </span>
                      ) : null}
                    </div>
                    {session.user_expressions[0] ? (
                      <p className="line-clamp-1 pl-6 text-xs text-ink-muted">
                        {session.user_expressions[0].statement}
                      </p>
                    ) : null}
                  </button>
                ))}
              </div>
            </div>
          ) : null}

          {!isSearching && concepts.length === 0 && sessions.length === 0 ? (
            <div className="py-10 text-center text-sm text-ink-muted">
              {debouncedQuery ? '没有找到相关内容，换个关键词试试' : '暂无可浏览的概念'}
            </div>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
