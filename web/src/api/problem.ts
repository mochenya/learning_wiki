import { omitUndefined } from '@/lib/omitUndefined';
import type { components } from './schema';

/** 后端统一错误响应结构。 */
export type ProblemBody = components['schemas']['ProblemError'];

/**
 * 封装后端返回的业务与协议错误，携带字段定位、修复提示与限流等待时间。
 */
export class ApiProblemError extends Error {
  readonly status: number;
  readonly code: string;
  readonly field: string | undefined;
  readonly hint: string | undefined;
  readonly retryAfterSeconds: number | undefined;

  constructor(status: number, problem: ProblemBody, retryAfterSeconds?: number) {
    super(problem.message);
    this.name = 'ApiProblemError';
    this.status = status;
    this.code = problem.code;
    this.field = problem.field;
    this.hint = problem.hint;
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

/**
 * 从响应头解析 Retry-After 秒数。
 *
 * @param headerValue Retry-After 原始响应头
 * @returns 正整数秒数；无法解析时返回 undefined
 */
export function parseRetryAfter(headerValue: string | null): number | undefined {
  if (!headerValue) {
    return undefined;
  }
  const parsed = Number.parseInt(headerValue.trim(), 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

/**
 * 将任意错误体安全规范化为 ApiProblemError。
 *
 * @param status HTTP 状态码
 * @param errorBody 接口返回的错误载荷
 * @param retryAfterSeconds 可选限流等待秒数
 */
export function toApiProblemError(
  status: number,
  errorBody: unknown,
  retryAfterSeconds?: number,
): ApiProblemError {
  if (errorBody && typeof errorBody === 'object') {
    const record = errorBody as Record<string, unknown>;
    const code = typeof record.code === 'string' && record.code ? record.code : 'INTERNAL_ERROR';
    const message =
      typeof record.message === 'string' && record.message ? record.message : '请求未能完成';
    const field = typeof record.field === 'string' && record.field ? record.field : undefined;
    const hint = typeof record.hint === 'string' && record.hint ? record.hint : undefined;
    return new ApiProblemError(
      status,
      omitUndefined({ code, field, message, hint }),
      retryAfterSeconds,
    );
  }
  return new ApiProblemError(
    status,
    {
      code: status === 401 ? 'UNAUTHORIZED' : 'INTERNAL_ERROR',
      message: status === 401 ? '登录已失效，请重新登录' : '请求未能完成，请稍后重试',
    },
    retryAfterSeconds,
  );
}

/**
 * 提取适合展示给用户的错误提示文案。
 */
export function getErrorMessage(error: unknown, fallback = '操作未能完成，请稍后重试'): string {
  if (error instanceof ApiProblemError) {
    if (error.code === 'RATE_LIMITED' && error.retryAfterSeconds) {
      return `${error.message}（约 ${error.retryAfterSeconds} 秒后再试）`;
    }
    return error.hint ? `${error.message} ${error.hint}` : error.message;
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return fallback;
}
