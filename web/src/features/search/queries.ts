import { queryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';

/** 空关键词时展示概念目录，输入后按词检索。 */
export function searchConceptsOptions(query: string) {
  return queryOptions({
    queryKey: ['search', 'concepts', query],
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

/** 检索与关键词相关的会话。 */
export function searchContextOptions(query: string) {
  return queryOptions({
    queryKey: ['search', 'context', query],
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
