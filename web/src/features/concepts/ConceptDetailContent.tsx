import { useQuery } from '@tanstack/react-query';
import { BookOpen } from 'lucide-react';
import { lazy, Suspense } from 'react';
import { Badge } from '@/components/ui/badge';
import { InsetPanel } from '@/components/ui/card';
import { conceptSessionsQueryOptions } from '@/features/sessions/queries';
import { formatDateTime, formatShortDateTime } from '@/lib/format';
import type { ConceptDetail } from './queries';

const MarkdownContent = lazy(async () => ({
  default: (await import('@/components/ui/markdown')).MarkdownContent,
}));

export interface ConceptDetailContentProps {
  concept: ConceptDetail;
  /** 全部概念标题映射，用于将 parent_ids 渲染为友好标题而非裸 ID。 */
  conceptTitleMap?: Map<string, string> | undefined;
  onSelectConcept?: ((conceptId: string) => void) | undefined;
  onSelectSession?: ((sessionId: string) => void) | undefined;
}

/** 概念详情展示组件，复用在图谱右侧抽屉与独立概念页中。 */
export function ConceptDetailContent({
  concept,
  conceptTitleMap,
  onSelectConcept,
  onSelectSession,
}: ConceptDetailContentProps) {
  const sessionsQuery = useQuery(conceptSessionsQueryOptions(concept.id));
  const sessions = sessionsQuery.data?.items ?? [];

  return (
    <div className="space-y-4">
      {concept.summary ? (
        <p className="border-l-2 border-brass pl-3.5 text-sm leading-relaxed text-ink-muted">
          {concept.summary}
        </p>
      ) : null}

      {concept.aliases.length > 0 ? (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-xs text-ink-muted">别名：</span>
          {concept.aliases.map((alias) => (
            <Badge key={alias} variant="neutral">
              {alias}
            </Badge>
          ))}
        </div>
      ) : null}

      {concept.parent_ids.length > 0 ? (
        <InsetPanel className="border-l-2 border-l-sage">
          <div className="mb-2 text-xs font-semibold text-pine">所属上级</div>
          <div className="flex flex-wrap gap-2">
            {concept.parent_ids.map((parentId) => (
              <button
                key={parentId}
                type="button"
                onClick={() => onSelectConcept?.(parentId)}
                className="rounded-full border border-sage/40 bg-surface px-3 py-1 text-xs font-medium text-pine transition-colors hover:bg-sage-tint cursor-pointer"
              >
                {conceptTitleMap?.get(parentId) ?? parentId}
              </button>
            ))}
          </div>
        </InsetPanel>
      ) : null}

      {concept.children.length > 0 ? (
        <InsetPanel className="border-l-2 border-l-pine">
          <div className="mb-2 text-xs font-semibold text-pine">
            下属专题（{concept.children.length}）
          </div>
          <div className="flex flex-wrap gap-2">
            {concept.children.map((child) => (
              <button
                key={child.id}
                type="button"
                onClick={() => onSelectConcept?.(child.id)}
                className="rounded-full border border-line-strong bg-surface px-3 py-1 text-xs font-medium text-ink transition-colors hover:border-pine hover:text-pine cursor-pointer"
              >
                {child.title}
              </button>
            ))}
          </div>
        </InsetPanel>
      ) : null}

      {concept.related.length > 0 ? (
        <InsetPanel className="border-l-2 border-l-brass">
          <div className="mb-2 flex items-center justify-between gap-2">
            <span className="text-xs font-semibold text-pine">共同出现的相关概念</span>
            <span className="text-[11px] text-brass-ink">按学习记录推导</span>
          </div>
          <div className="flex flex-wrap gap-2">
            {concept.related.map((rel) => (
              <button
                key={rel.id}
                type="button"
                onClick={() => onSelectConcept?.(rel.id)}
                className="inline-flex items-center gap-1.5 rounded-full border border-dashed border-brass bg-surface px-3 py-1 text-xs font-medium text-ink transition-colors hover:border-solid hover:bg-brass-tint cursor-pointer"
              >
                <span>{rel.title}</span>
                <span className="font-mono text-[11px] text-brass-ink">×{rel.count}</span>
              </button>
            ))}
          </div>
        </InsetPanel>
      ) : null}

      {concept.body ? (
        <InsetPanel className="border-l-2 border-l-line-strong">
          <div className="mb-2 text-xs font-semibold text-pine">专题笔记</div>
          <Suspense
            fallback={
              <p role="status" className="text-xs text-ink-muted">
                正在加载正文…
              </p>
            }
          >
            <MarkdownContent content={concept.body} />
          </Suspense>
        </InsetPanel>
      ) : null}

      <div>
        <div className="mb-2.5 flex items-center justify-between">
          <h3 className="text-xs font-semibold text-pine">
            相关学习记录（共 {concept.session_count} 条）
          </h3>
        </div>
        {sessionsQuery.isLoading ? (
          <div className="space-y-2">
            <div className="h-16 animate-pulse rounded-2xl bg-paper" />
            <div className="h-16 animate-pulse rounded-2xl bg-paper" />
          </div>
        ) : sessions.length > 0 ? (
          <div className="space-y-2">
            {sessions.map((session) => (
              <button
                key={session.id}
                type="button"
                onClick={() => onSelectSession?.(session.id)}
                className="flex w-full flex-col gap-1.5 rounded-[var(--radius-panel)] border border-line bg-paper/75 p-3.5 text-left transition-[border-color,background-color,box-shadow,transform] duration-200 hover:-translate-y-0.5 hover:border-sage hover:bg-surface hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-start justify-between gap-2">
                  <span className="flex items-center gap-2 text-sm font-medium text-ink">
                    <BookOpen className="h-3.5 w-3.5 shrink-0 text-pine" />
                    <span>{session.title}</span>
                  </span>
                  {session.open_doubts > 0 ? (
                    <Badge variant="rust">{session.open_doubts} 个待解疑惑</Badge>
                  ) : null}
                </div>
                {session.user_expressions[0] ? (
                  <p className="line-clamp-2 text-xs leading-relaxed text-ink-muted">
                    {session.user_expressions[0].statement}
                  </p>
                ) : null}
                {session.started_at ? (
                  <span className="font-mono text-[11px] text-ink-muted">
                    {formatShortDateTime(session.started_at)}
                  </span>
                ) : null}
              </button>
            ))}
          </div>
        ) : (
          <p className="rounded-2xl border border-dashed border-line px-4 py-4 text-xs text-ink-muted">
            暂无直接关联的学习记录
          </p>
        )}
      </div>

      <div className="border-t border-line-faint pt-2 font-mono text-[11px] text-ink-muted">
        更新于 {formatDateTime(concept.updated_at)}
      </div>
    </div>
  );
}
