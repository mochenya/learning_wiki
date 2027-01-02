import { expect, it } from 'vitest';
import { DOUBT_FILTER_PRESETS, doubtsQueryKeys, mapDoubtPresetToStatuses } from './queries';

// docs/domain.md「派生视图」：AI 已答但用户没有反馈时记为 unknown，单独可查。
it('待解决只包含未解决、部分解决，未知状态单独筛选', () => {
  expect(mapDoubtPresetToStatuses('open')).toEqual(['unresolved', 'partial']);
  expect(mapDoubtPresetToStatuses('unknown')).toEqual(['unknown']);
});

it('已解决与全部预设返回完整状态列表，且预设枚举与查询键契约稳定', () => {
  expect(DOUBT_FILTER_PRESETS).toEqual(['open', 'unknown', 'resolved', 'all']);
  expect(mapDoubtPresetToStatuses('resolved')).toEqual(['resolved']);
  expect(mapDoubtPresetToStatuses('all')).toEqual(['unresolved', 'partial', 'unknown', 'resolved']);
  expect(doubtsQueryKeys.all()).toEqual(['doubts']);
  expect(doubtsQueryKeys.list({ preset: 'open', conceptId: 'k8s-pod' })).toEqual([
    'doubts',
    { preset: 'open', conceptId: 'k8s-pod' },
  ]);
});
