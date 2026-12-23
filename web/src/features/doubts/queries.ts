import { omitUndefined } from '@/lib/omitUndefined';
import { infiniteQueryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

export type DoubtStatus = components['schemas']['Doubt']['status'];
export type DoubtFilterPreset = 'open' | 'unknown' | 'resolved' | 'all';

/**
 * 将前端状态分组映射到后端 GET /api/v1/doubts 的 status 参数数组。
 */
export function mapDoubtPresetToStatuses(preset: DoubtFilterPreset): DoubtStatus[] | undefined {
  switch (preset) {
    case 'open':
      return ['unresolved', 'partial'];
    case 'unknown':
      return ['unknown'];
    case 'resolved':
      return ['resolved'];
    case 'all':
      return ['unresolved', 'partial', 'unknown', 'resolved'];
  }
}

/**
 * 游标分页查询疑惑列表。
 */
export function doubtsInfiniteQueryOptions(filter: {
  preset: DoubtFilterPreset;
  conceptId?: string | undefined;
}) {
  return infiniteQueryOptions({
    queryKey: ['doubts', filter] as const,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await apiClient.GET('/api/v1/doubts', {
        params: {
          query: omitUndefined({
            concept_id: filter.conceptId || undefined,
            status: mapDoubtPresetToStatuses(filter.preset),
            limit: 20,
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
