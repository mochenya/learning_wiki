import { infiniteQueryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';
import { omitUndefined } from '@/lib/omitUndefined';

/** 后端疑惑状态枚举。 */
export type DoubtStatus = components['schemas']['Doubt']['status'];

/** 疑惑页支持的状态筛选预设列表。 */
export const DOUBT_FILTER_PRESETS = ['open', 'unknown', 'resolved', 'all'] as const;

/** 疑惑页状态筛选预设类型。 */
export type DoubtFilterPreset = (typeof DOUBT_FILTER_PRESETS)[number];

/** 疑惑列表查询键。 */
export const doubtsQueryKeys = {
  all: () => ['doubts'] as const,
  list: (filter: { preset: DoubtFilterPreset; conceptId?: string | undefined }) =>
    ['doubts', filter] as const,
};

/**
 * 将前端状态分组映射到后端 GET /api/v1/doubts 的 status 参数数组。
 */
export function mapDoubtPresetToStatuses(preset: DoubtFilterPreset): DoubtStatus[] {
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
    queryKey: doubtsQueryKeys.list(filter),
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
