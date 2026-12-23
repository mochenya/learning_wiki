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
 *
 * @param result openapi-fetch 返回的 { data, error, response } 对象
 * @param options 可选行为控制（如登录表单自身处理 401 时跳过全局跳转）
 */
export function unwrapApi<T>(
  result: { data?: T; error?: unknown; response: Response },
  options?: { ignoreUnauthorizedCallback?: boolean },
): T {
  if (result.error !== undefined || !result.response.ok) {
    const retryAfter = parseRetryAfter(result.response.headers.get('Retry-After'));
    const err = toApiProblemError(result.response.status, result.error, retryAfter);
    if (err.status === 401 && !options?.ignoreUnauthorizedCallback) {
      unauthorizedHandler?.();
    }
    throw err;
  }
  return result.data as T;
}

/**
 * 处理无响应体（204 No Content）的写操作响应。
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
