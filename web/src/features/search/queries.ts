import { queryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';

/** 全局快捷搜索的统一查询键。 */
export const searchQueryKeys = {
  all: ['search'] as const,
  concepts: (query: string) => ['search', 'concepts', query] as const,
  context: (query: string) => ['search', 'context', query] as const,
};

/** 空关键词时展示概念目录，输入后按词检索。 */
export function searchConceptsQueryOptions(query: string) {
  return queryOptions({
    queryKey: searchQueryKeys.concepts(query),
    queryFn: async ({ signal }) => {
      const res = await apiClient.GET('/api/v1/concepts', {
        signal,
        params: {
          query: query ? { query, limit: 8 } : { limit: 8 },
        },
      });
      return unwrapApi(res);
    },
    staleTime: 15_000,
  });
}

/** 检索与关键词相关的学习记录。 */
export function searchContextQueryOptions(query: string) {
  return queryOptions({
    queryKey: searchQueryKeys.context(query),
    queryFn: async ({ signal }) => {
      const res = await apiClient.GET('/api/v1/context', {
        signal,
        params: { query: { query, limit: 5 } },
      });
      return unwrapApi(res);
    },
    staleTime: 15_000,
  });
}
