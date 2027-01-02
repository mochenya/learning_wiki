import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { ArrowLeft, Network } from 'lucide-react';
import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { ErrorNotice } from '@/components/ui/feedback';
import { SessionDetailContent } from './SessionDetailContent';
import { sessionDetailQueryOptions } from './queries';

/**
 * 学习记录全屏详情页（/sessions/$sessionId）。
 */
export function SessionDetailPage() {
  const { sessionId } = useParams({ from: '/_shell/sessions/$sessionId' });
  const navigate = useNavigate();

  const sessionQuery = useQuery(sessionDetailQueryOptions(sessionId));

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-3xl space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Button variant="ghost" size="sm" asChild className="pl-1">
            <Link to="/sessions">
              <ArrowLeft className="h-4 w-4" />
              返回学习记录
            </Link>
          </Button>
          <Button variant="outline" size="sm" asChild>
            <Link to="/" search={{ node: sessionId, kind: 'session' }}>
              <Network className="h-3.5 w-3.5" />
              在图谱抽屉查看
            </Link>
          </Button>
        </div>

        {sessionQuery.isLoading ? (
          <Card className="space-y-4">
            <div className="h-7 w-64 animate-pulse rounded-xl bg-paper" />
            <div className="h-32 animate-pulse rounded-2xl bg-paper" />
          </Card>
        ) : sessionQuery.error ? (
          <ErrorNotice
            variant="card"
            message={getErrorMessage(sessionQuery.error, '未找到该条学习记录')}
          />
        ) : sessionQuery.data ? (
          <Card className="space-y-5 p-6 sm:p-7">
            <div className="border-b border-line pb-4">
              <h1 className="font-serif text-2xl font-semibold text-pine sm:text-3xl">
                {sessionQuery.data.title}
              </h1>
              <div className="mt-1 font-mono text-xs text-ink-muted">{sessionQuery.data.id}</div>
            </div>

            <SessionDetailContent
              session={sessionQuery.data}
              onSelectConcept={(conceptId) =>
                void navigate({ to: '/', search: { node: conceptId, kind: 'concept' } })
              }
            />
          </Card>
        ) : null}
      </div>
    </div>
  );
}
