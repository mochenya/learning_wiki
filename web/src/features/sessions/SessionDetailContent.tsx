import { ExternalLink, Link2 } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/badge';
import { InsetPanel } from '@/components/ui/card';
import { cn } from '@/lib/cn';
import { formatDateTime, formatDoubtStatus, formatExpressionKind } from '@/lib/format';
import type { SessionDetail } from './queries';

export interface SessionDetailContentProps {
  session: SessionDetail;
  /** 点击关联概念时的回调，便于在图谱抽屉或独立页复用。 */
  onSelectConcept?: (conceptId: string) => void;
}

/**
 * 学习记录四层详情展示组件。
 * 严格区分「AI 讲解范围」「我的关注」「我的表达」「疑惑」，支持从疑惑一键定位对应表达。
 */
export function SessionDetailContent({ session, onSelectConcept }: SessionDetailContentProps) {
  const [highlightedExprId, setHighlightedExprId] = useState<string | null>(null);

  const handleLocateExpression = (exprId: string) => {
    setHighlightedExprId(exprId);
    const element = document.getElementById(`session-expr-${session.id}-${exprId}`);
    if (element) {
      element.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
    window.setTimeout(() => {
      setHighlightedExprId((current) => (current === exprId ? null : current));
    }, 1400);
  };

  return (
    <div className="space-y-4">
      {/* 元信息与来源 */}
      <div className="flex flex-wrap items-center gap-2 border-b border-line-faint pb-3 text-xs text-ink-muted">
        <Badge variant="sage">{session.source.provider}</Badge>
        {session.started_at ? (
          <span className="font-mono">{formatDateTime(session.started_at)}</span>
        ) : (
          <span className="font-mono">记录于 {formatDateTime(session.created_at)}</span>
        )}
        {session.source.url ? (
          <a
            href={session.source.url}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 text-pine underline decoration-brass underline-offset-2 hover:text-pine-hover"
          >
            原始对话
            <ExternalLink className="h-3 w-3" />
          </a>
        ) : null}
        {session.source.session_id ? (
          <span className="rounded-md border border-line bg-paper px-1.5 py-0.5 font-mono text-[11px]">
            {session.source.session_id}
          </span>
        ) : null}
      </div>

      {/* 概述 */}
      {session.recap ? (
        <p className="border-l-2 border-brass pl-3.5 text-sm leading-relaxed text-ink-muted">
          {session.recap}
        </p>
      ) : null}

      {/* 关联概念 */}
      {session.concepts.length > 0 ? (
        <div className="flex flex-wrap gap-2">
          {session.concepts.map((link) => (
            <button
              key={link.id}
              type="button"
              onClick={() => onSelectConcept?.(link.id)}
              className="inline-flex items-center gap-1.5 rounded-full border border-sage/35 bg-sage-tint px-3 py-1 text-xs font-medium text-pine transition-colors hover:border-pine cursor-pointer"
              title={link.note || link.id}
            >
              <span>{link.id}</span>
              {link.note ? <span className="text-ink-muted">· {link.note}</span> : null}
            </button>
          ))}
        </div>
      ) : null}

      {/* 第一层：AI 讲解范围 */}
      <InsetPanel className="border-l-2 border-l-sage">
        <div className="mb-2 flex items-center justify-between gap-2">
          <h3 className="text-xs font-semibold text-pine">AI 讲解范围</h3>
          <span className="text-[11px] text-ink-muted">仅记录对话中涉及的内容</span>
        </div>
        {session.ai_covered_range.length > 0 ? (
          <ul className="list-disc space-y-1.5 pl-4 text-sm leading-relaxed text-ink">
            {session.ai_covered_range.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-ink-muted">未记录</p>
        )}
      </InsetPanel>

      {/* 第二层：我的关注 */}
      <InsetPanel className="border-l-2 border-l-pine">
        <h3 className="mb-2 text-xs font-semibold text-pine">我的关注</h3>
        {session.user_focus_range.length > 0 ? (
          <ul className="list-disc space-y-1.5 pl-4 text-sm leading-relaxed text-ink">
            {session.user_focus_range.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-ink-muted">未记录</p>
        )}
      </InsetPanel>

      {/* 第三层：我的表达 */}
      <InsetPanel className="border-l-2 border-l-brass">
        <div className="mb-2.5 flex items-center justify-between gap-2">
          <h3 className="text-xs font-semibold text-pine">我的表达（经整理）</h3>
          <span className="text-[11px] text-ink-muted">按发生顺序保留原意</span>
        </div>
        {session.user_expressions.length > 0 ? (
          <div className="space-y-2.5">
            {session.user_expressions.map((expr) => (
              <div
                key={expr.id}
                id={`session-expr-${session.id}-${expr.id}`}
                className={cn(
                  'rounded-[var(--radius-panel)] border border-line bg-surface/80 p-3 text-sm leading-relaxed transition-colors duration-300',
                  highlightedExprId === expr.id && 'border-brass bg-brass-tint',
                )}
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <span className="font-mono text-[11px] text-ink-muted">{expr.id}</span>
                  <Badge variant="sage">{formatExpressionKind(expr.kind)}</Badge>
                </div>
                <p className="text-ink">{expr.statement}</p>
              </div>
            ))}
          </div>
        ) : (
          <p className="text-xs text-ink-muted">本次未记录关键表达</p>
        )}
      </InsetPanel>

      {/* 第四层：疑惑 */}
      <InsetPanel className="border-l-2 border-l-rust">
        <h3 className="mb-2.5 text-xs font-semibold text-pine">疑惑</h3>
        {session.doubts.length > 0 ? (
          <div className="space-y-2.5">
            {session.doubts.map((doubt) => (
              <div
                key={doubt.id}
                className={cn(
                  'rounded-[var(--radius-panel)] border border-line bg-surface/80 p-3 text-sm leading-relaxed transition-[border-color,background-color] duration-200',
                  doubt.status === 'unresolved' && 'border-l-2 border-l-rust',
                  doubt.status === 'partial' && 'border-l-2 border-l-brass',
                  doubt.status === 'resolved' && 'border-l-2 border-l-sage',
                )}
              >
                <div className="mb-1.5 flex flex-wrap items-center gap-2">
                  <Badge
                    variant={
                      doubt.status === 'unresolved'
                        ? 'rust'
                        : doubt.status === 'partial'
                          ? 'brass'
                          : doubt.status === 'resolved'
                            ? 'sage'
                            : 'neutral'
                    }
                  >
                    {formatDoubtStatus(doubt.status)}
                  </Badge>
                  {doubt.ref ? (
                    <button
                      type="button"
                      onClick={() => handleLocateExpression(doubt.ref!)}
                      className="inline-flex items-center gap-1 rounded-full border border-dashed border-brass px-2 py-0.5 text-[11px] font-medium text-brass-ink transition-colors hover:border-solid hover:bg-brass-tint cursor-pointer"
                    >
                      <Link2 className="h-3 w-3" />
                      查看对应表达 ({doubt.ref})
                    </button>
                  ) : null}
                </div>
                <p className="font-medium text-ink">{doubt.point}</p>
                {doubt.resolution ? (
                  <p className="mt-1.5 text-xs leading-relaxed text-ink-muted">
                    进展：{doubt.resolution}
                  </p>
                ) : null}
              </div>
            ))}
          </div>
        ) : (
          <p className="text-xs text-ink-muted">暂无记录疑惑</p>
        )}
      </InsetPanel>
    </div>
  );
}
