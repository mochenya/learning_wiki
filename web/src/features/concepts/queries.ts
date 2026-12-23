import { queryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

export type ConceptSummary = components['schemas']['ConceptSummary'];
export type ConceptDetail = components['schemas']['ConceptDetail'];

/** 概念相关查询键。 */
export const conceptQueryKeys = {
  all: () => ['concepts'] as const,
  tree: () => ['concepts', 'tree'] as const,
  detail: (id: string) => ['concepts', 'detail', id] as const,
};

/**
 * 获取全量去重概念数组，用于构建多父级知识图谱。
 */
export function conceptTreeQueryOptions() {
  return queryOptions({
    queryKey: conceptQueryKeys.tree(),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/concepts/tree');
      return unwrapApi(res);
    },
    staleTime: 60_000,
  });
}

/**
 * 获取单个概念的完整正文、子概念、关联会话总数与共同出现概念。
 */
export function conceptDetailQueryOptions(id: string) {
  return queryOptions({
    queryKey: conceptQueryKeys.detail(id),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/concepts/{id}', {
        params: { path: { id } },
      });
      return unwrapApi(res);
    },
    enabled: id.length > 0,
    staleTime: 30_000,
  });
}
