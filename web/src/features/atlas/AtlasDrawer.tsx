import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { Maximize2, X } from 'lucide-react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { ErrorNotice } from '@/components/ui/feedback';
import { ConceptDetailContent } from '@/features/concepts/ConceptDetailContent';
import type { ConceptDetail } from '@/features/concepts/queries';
import { SessionDetailContent } from '@/features/sessions/SessionDetailContent';
import { sessionDetailQueryOptions } from '@/features/sessions/queries';
import { formatConceptLevel } from '@/lib/format';

export interface AtlasDrawerProps {
  kind: 'concept' | 'session';
  nodeId: string;
  concept: ConceptDetail | undefined;
  conceptLoading: boolean;
  conceptError: unknown;
  conceptTitleMap: Map<string, string>;
  onSelectConcept: (conceptId: string) => void;
  onSelectSession: (sessionId: string) => void;
  onClose: () => void;
}

/**
 * 图谱右侧滑出详情抽屉，仅在存在选中节点时挂载。
 */
export function AtlasDrawer({
  kind,
  nodeId,
  concept,
  conceptLoading,
  conceptError,
  conceptTitleMap,
  onSelectConcept,
  onSelectSession,
  onClose,
}: AtlasDrawerProps) {
  const sessionQuery = useQuery(sessionDetailQueryOptions(kind === 'session' ? nodeId : ''));
  const isHeaderLoading =
    (kind === 'concept' && conceptLoading) || (kind === 'session' && sessionQuery.isLoading);

  return (
    <aside
      aria-label="节点详情"
      className="atlas-drawer-enter absolute bottom-3.5 right-3.5 top-3.5 z-20 flex w-[420px] max-w-[calc(100%-28px)] flex-col rounded-[var(--radius-card)] border border-line-strong/80 bg-surface shadow-[var(--shadow-panel)]"
    >
      <div className="flex items-start justify-between gap-3 border-b border-line px-5 py-4">
        <div className="min-w-0">
          {kind === 'concept' && concept ? (
            <>
              <div className="flex flex-wrap items-center gap-1.5">
                <Badge variant={concept.level === 'domain' ? 'pine' : 'sage'}>
                  {formatConceptLevel(concept.level)}
                </Badge>
                {concept.parent_ids.length > 1 ? <Badge variant="brass">归属多个上级</Badge> : null}
              </div>
              <h2 className="mt-1.5 font-serif text-xl font-semibold leading-snug text-ink">
                {concept.title}
              </h2>
              <div className="mt-0.5 font-mono text-[11px] text-ink-muted">{concept.id}</div>
            </>
          ) : kind === 'session' && sessionQuery.data ? (
            <>
              <Badge variant="neutral">学习记录</Badge>
              <h2 className="mt-1.5 font-serif text-xl font-semibold leading-snug text-ink">
                {sessionQuery.data.title}
              </h2>
              <div className="mt-0.5 font-mono text-[11px] text-ink-muted">
                {sessionQuery.data.id}
              </div>
            </>
          ) : isHeaderLoading ? (
            <div className="h-12 w-48 animate-pulse rounded-xl bg-paper" />
          ) : (
            <>
              <h2 className="font-serif text-lg font-semibold leading-snug text-ink">
                {kind === 'concept' ? '概念详情' : '学习记录'}
              </h2>
              <div className="mt-0.5 font-mono text-[11px] text-ink-muted">{nodeId}</div>
            </>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {kind === 'concept' ? (
            <Button variant="ghost" size="icon" asChild title="全屏查看概念">
              <Link to="/concepts/$conceptId" params={{ conceptId: nodeId }}>
                <Maximize2 className="h-4 w-4" />
              </Link>
            </Button>
          ) : (
            <Button variant="ghost" size="icon" asChild title="全屏查看记录">
              <Link to="/sessions/$sessionId" params={{ sessionId: nodeId }}>
                <Maximize2 className="h-4 w-4" />
              </Link>
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={onClose}
            aria-label="关闭详情抽屉"
          >
            <X className="h-4 w-4" />
          </Button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto px-5 py-4">
        {kind === 'concept' ? (
          conceptLoading ? (
            <div className="space-y-3">
              <div className="h-14 animate-pulse rounded-2xl bg-paper" />
              <div className="h-28 animate-pulse rounded-2xl bg-paper" />
            </div>
          ) : conceptError ? (
            <ErrorNotice
              message={getErrorMessage(conceptError, '无法加载该概念详情')}
              className="p-4"
            />
          ) : concept ? (
            <ConceptDetailContent
              concept={concept}
              conceptTitleMap={conceptTitleMap}
              onSelectConcept={onSelectConcept}
              onSelectSession={onSelectSession}
            />
          ) : null
        ) : sessionQuery.isLoading ? (
          <div className="space-y-3">
            <div className="h-14 animate-pulse rounded-2xl bg-paper" />
            <div className="h-32 animate-pulse rounded-2xl bg-paper" />
          </div>
        ) : sessionQuery.error ? (
          <ErrorNotice
            message={getErrorMessage(sessionQuery.error, '无法加载该条学习记录')}
            className="p-4"
          />
        ) : sessionQuery.data ? (
          <SessionDetailContent session={sessionQuery.data} onSelectConcept={onSelectConcept} />
        ) : null}
      </div>
    </aside>
  );
}
