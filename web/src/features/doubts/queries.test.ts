import { expect, it } from 'vitest';
import { mapDoubtPresetToStatuses } from './queries';

// docs/domain.md「派生视图」：AI 已答但用户没有反馈时记为 unknown，单独可查。
it('待解决只包含未解决、部分解决，未知状态单独筛选', () => {
  expect(mapDoubtPresetToStatuses('open')).toEqual(['unresolved', 'partial']);
  expect(mapDoubtPresetToStatuses('unknown')).toEqual(['unknown']);
});
