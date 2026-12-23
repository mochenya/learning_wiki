import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { ArrowLeft, Network } from 'lucide-react';
import { useMemo } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { formatConceptLevel } from '@/lib/format';
import { ConceptDetailContent } from './ConceptDetailContent';
import { conceptDetailQueryOptions, conceptTreeQueryOptions } from './queries';

/**
 * 概念全屏详情页（/concepts/$conceptId）。
 */
export function ConceptDetailPage() {
  const { conceptId } = useParams({ from: '/_shell/concepts/$conceptId' });
  const navigate = useNavigate();

  const conceptQuery = useQuery(conceptDetailQueryOptions(conceptId));
  const treeQuery = useQuery(conceptTreeQueryOptions());

  const conceptTitleMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of treeQuery.data?.items ?? []) {
      map.set(c.id, c.title);
    }
    return map;
  }, [treeQuery.data?.items]);

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-3xl space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Button variant="ghost" size="sm" asChild className="pl-1">
            <Link to="/" search={{ node: conceptId, kind: 'concept' }}>
              <ArrowLeft className="h-4 w-4" />
              返回知识图谱
            </Link>
          </Button>
          <Button variant="outline" size="sm" asChild>
            <Link to="/" search={{ node: conceptId, kind: 'concept' }}>
              <Network className="h-3.5 w-3.5" />
              在图谱中定位
            </Link>
          </Button>
        </div>

        {conceptQuery.isLoading ? (
          <Card className="space-y-4">
            <div className="h-7 w-48 animate-pulse rounded-xl bg-paper" />
            <div className="h-24 animate-pulse rounded-2xl bg-paper" />
          </Card>
        ) : conceptQuery.error ? (
          <Card className="border-rust/30 bg-rust-tint text-sm text-rust">
            {getErrorMessage(conceptQuery.error, '未找到该概念')}
          </Card>
        ) : conceptQuery.data ? (
          <Card className="space-y-5 p-6 sm:p-7">
            <div className="border-b border-line pb-4">
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant={conceptQuery.data.level === 'domain' ? 'pine' : 'sage'}>
                  {formatConceptLevel(conceptQuery.data.level)}
                </Badge>
                {conceptQuery.data.parent_ids.length > 1 ? (
                  <Badge variant="brass">归属多个上级</Badge>
                ) : null}
              </div>
              <h1 className="mt-2 font-serif text-2xl font-semibold text-pine sm:text-3xl">
                {conceptQuery.data.title}
              </h1>
              <div className="mt-1 font-mono text-xs text-ink-muted">{conceptQuery.data.id}</div>
            </div>

            <ConceptDetailContent
              concept={conceptQuery.data}
              conceptTitleMap={conceptTitleMap}
              onSelectConcept={(id) =>
                void navigate({ to: '/concepts/$conceptId', params: { conceptId: id } })
              }
              onSelectSession={(id) =>
                void navigate({ to: '/sessions/$sessionId', params: { sessionId: id } })
              }
            />
          </Card>
        ) : null}
      </div>
    </div>
  );
}
