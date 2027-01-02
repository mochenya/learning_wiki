import { describe, expect, it } from 'vitest';
import { getErrorMessage, parseRetryAfter, toApiProblemError } from './problem';

describe('problem helpers', () => {
  it('正确解析 Retry-After 并在限流文案中提示等待秒数', () => {
    expect(parseRetryAfter('60')).toBe(60);
    expect(parseRetryAfter('0')).toBeUndefined();
    expect(parseRetryAfter('invalid')).toBeUndefined();

    const err = toApiProblemError(
      429,
      { code: 'RATE_LIMITED', message: '登录尝试过于频繁' },
      parseRetryAfter('60'),
    );
    expect(err.code).toBe('RATE_LIMITED');
    expect(getErrorMessage(err)).toContain('60 秒');
  });

  it('非结构化响应回退到友好的默认错误', () => {
    const err = toApiProblemError(401, null);
    expect(err.code).toBe('UNAUTHORIZED');
    expect(getErrorMessage(err)).toContain('重新登录');
  });

  it('拼接修复提示并处理非 ApiProblemError 回退', () => {
    const withHint = toApiProblemError(400, {
      code: 'INVALID_INPUT',
      message: '参数不合法',
      hint: '请检查格式',
    });
    expect(getErrorMessage(withHint)).toBe('参数不合法 请检查格式');
    expect(getErrorMessage(new Error('网络中断'))).toBe('网络中断');
    expect(getErrorMessage(null, '自定义兜底')).toBe('自定义兜底');
  });
});
