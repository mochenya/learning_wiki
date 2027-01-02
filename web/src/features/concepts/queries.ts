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

/** 将概念列表构建为 ID -> 标题映射，用于将上级 ID 展示为友好标题。 */
export function buildConceptTitleMap(
  concepts: readonly ConceptSummary[] | undefined,
): Map<string, string> {
  const map = new Map<string, string>();
  if (!concepts) {
    return map;
  }
  for (const concept of concepts) {
    map.set(concept.id, concept.title);
  }
  return map;
}

/** 获取全量去重概念数组，用于构建多父级知识图谱。 */
export function conceptTreeQueryOptions() {
  return queryOptions({
    queryKey: conceptQueryKeys.tree(),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/concept-tree');
      return unwrapApi(res);
    },
    staleTime: 60_000,
  });
}

/** 获取单个概念的完整正文、子概念、关联会话总数与共同出现概念。 */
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
