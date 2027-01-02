import { describe, expect, it } from 'vitest';
import {
  ACTOR_LABELS,
  AUTH_EVENT_LABELS,
  DOUBT_STATUS_META,
  MCP_CALL_STATUS_LABELS,
  formatActor,
  formatAuthEvent,
  formatConceptLevel,
  formatDateTime,
  formatDoubtStatus,
  formatExpressionKind,
  formatMCPCallStatus,
  formatShortDateTime,
} from './format';

describe('format helpers', () => {
  it('疑惑状态标签与 DOUBT_STATUS_META 保持单一真源一致', () => {
    expect(DOUBT_STATUS_META.unresolved).toEqual({
      label: '未解决',
      badgeVariant: 'rust',
      borderClass: 'border-l-rust',
    });
    expect(DOUBT_STATUS_META.partial).toEqual({
      label: '部分解决',
      badgeVariant: 'brass',
      borderClass: 'border-l-brass',
    });
    expect(DOUBT_STATUS_META.resolved).toEqual({
      label: '已解决',
      badgeVariant: 'sage',
      borderClass: 'border-l-sage',
    });
    expect(DOUBT_STATUS_META.unknown).toEqual({
      label: '待确认',
      badgeVariant: 'neutral',
      borderClass: 'border-l-line-strong',
    });

    for (const [status, meta] of Object.entries(DOUBT_STATUS_META)) {
      expect(formatDoubtStatus(status as keyof typeof DOUBT_STATUS_META)).toBe(meta.label);
    }
  });

  it('映射审计事件、身份、MCP 状态、表达类型与概念层级', () => {
    expect(formatAuthEvent('login_ok')).toBe(AUTH_EVENT_LABELS.login_ok);
    expect(formatActor('admin')).toBe(ACTOR_LABELS.admin);
    expect(formatMCPCallStatus('success')).toBe(MCP_CALL_STATUS_LABELS.success);
    expect(formatMCPCallStatus('business_error')).toBe('业务错误');
    expect(formatMCPCallStatus('internal_error')).toBe('内部错误');
    expect(formatExpressionKind('reasoning')).toBe('推理');
    expect(formatConceptLevel('domain')).toBe('领域');
  });

  it('正确处理空值、合法时间与非法时间字符串', () => {
    expect(formatDateTime()).toBe('时间未知');
    expect(formatDateTime('not-a-date')).toBe('not-a-date');
    expect(formatDateTime('2026-03-15T08:30:00Z')).toMatch(/\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}/);

    expect(formatShortDateTime()).toBe('');
    expect(formatShortDateTime('not-a-date')).toBe('not-a-date');
    expect(formatShortDateTime('2026-03-15T08:30:00Z')).toMatch(/\d{2}\/\d{2} \d{2}:\d{2}/);
  });
});
