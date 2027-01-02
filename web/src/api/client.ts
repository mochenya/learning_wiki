import createClient from 'openapi-fetch';
import { ApiProblemError, parseRetryAfter, toApiProblemError } from './problem';
import type { paths } from './schema';

/**
 * 强类型 OpenAPI 请求客户端单例。
 * 前后端同源部署并由 Vite 代理本地开发，直接复用 HttpOnly Cookie，不将凭据存入本地存储。
 */
export const apiClient = createClient<paths>({
  baseUrl: '',
  credentials: 'same-origin',
});

let unauthorizedHandler: (() => void) | null = null;

/**
 * 注册全局 401 未鉴权回调，用于在会话过期或被踢下线时同步刷新登录态。
 */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

/**
 * 统一解包 openapi-fetch 响应；出现 HTTP 错误时抛出 ApiProblemError。
 * 可通过 `options.ignoreUnauthorizedCallback` 跳过全局 401 回调（刷新 meta 认证缓存）。
 */
export function unwrapApi<T>(
  result: { data?: T; error?: unknown; response: Response },
  options?: { ignoreUnauthorizedCallback?: boolean },
): T {
  unwrapEmptyApi(result, options);
  return result.data as T;
}

/**
 * 校验无响应体（204 No Content）的写操作响应；失败时抛出 ApiProblemError。
 */
export function unwrapEmptyApi(
  result: { error?: unknown; response: Response },
  options?: { ignoreUnauthorizedCallback?: boolean },
): void {
  if (result.error !== undefined || !result.response.ok) {
    const retryAfter = parseRetryAfter(result.response.headers.get('Retry-After'));
    const err = toApiProblemError(result.response.status, result.error, retryAfter);
    if (err.status === 401 && !options?.ignoreUnauthorizedCallback) {
      unauthorizedHandler?.();
    }
    throw err;
  }
}

export { ApiProblemError };
