import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';
import { omitUndefined } from '@/lib/omitUndefined';

export type SessionSummary = components['schemas']['SessionSummary'];
export type SessionDetail = components['schemas']['Session'];

export interface SessionListFilter {
  query?: string | undefined;
  concept_id?: string | undefined;
  provider?: string | undefined;
  from?: string | undefined;
  to?: string | undefined;
  limit?: number | undefined;
}

const CONCEPT_SESSIONS_LIMIT = 30;

/** 学习记录相关查询键。 */
export const sessionQueryKeys = {
  all: () => ['sessions'] as const,
  list: (filter: SessionListFilter) => ['sessions', 'list', filter] as const,
  byConcept: (conceptId: string) => ['sessions', 'by-concept', conceptId] as const,
  detail: (id: string) => ['sessions', 'detail', id] as const,
};

/** 游标分页拉取学习记录概览列表。 */
export function sessionListInfiniteQueryOptions(filter: SessionListFilter) {
  return infiniteQueryOptions({
    queryKey: sessionQueryKeys.list(filter),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await apiClient.GET('/api/v1/sessions', {
        params: {
          query: omitUndefined({
            query: filter.query || undefined,
            concept_id: filter.concept_id || undefined,
            provider: filter.provider || undefined,
            from: filter.from || undefined,
            to: filter.to || undefined,
            limit: filter.limit ?? 20,
            cursor: pageParam,
          }),
        },
      });
      return unwrapApi(res);
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor || undefined,
    staleTime: 30_000,
  });
}

/**
 * 按指定概念拉取关联的学习记录（包含后代概念并由后端去重）。
 * 固定拉取上限以共享缓存，避免图谱截断污染详情页缓存或触发重复请求。
 */
export function conceptSessionsQueryOptions(conceptId: string) {
  return queryOptions({
    queryKey: sessionQueryKeys.byConcept(conceptId),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/sessions', {
        params: {
          query: {
            concept_id: conceptId,
            limit: CONCEPT_SESSIONS_LIMIT,
          },
        },
      });
      return unwrapApi(res);
    },
    enabled: conceptId.length > 0,
    staleTime: 30_000,
  });
}

/** 读取单条学习记录完整详情。 */
export function sessionDetailQueryOptions(id: string) {
  return queryOptions({
    queryKey: sessionQueryKeys.detail(id),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/sessions/{id}', {
        params: { path: { id } },
      });
      return unwrapApi(res);
    },
    enabled: id.length > 0,
    staleTime: 30_000,
  });
}
