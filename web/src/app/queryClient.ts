import { QueryClient } from '@tanstack/react-query';
import { ApiProblemError, setUnauthorizedHandler } from '@/api/client';
import { authQueryKeys } from '@/features/auth/queries';

/**
 * 创建全局 TanStack Query 客户端实例。
 * 对 4xx 客户端错误关闭重试，并统一订阅 401 未鉴权回调以刷新登录态。
 */
export function createAppQueryClient(): QueryClient {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        refetchOnWindowFocus: false,
        retry: (failureCount, error) => {
          if (error instanceof ApiProblemError && error.status >= 400 && error.status < 500) {
            return false;
          }
          return failureCount < 1;
        },
      },
    },
  });

  setUnauthorizedHandler(() => {
    void queryClient.invalidateQueries({ queryKey: authQueryKeys.meta() });
  });

  return queryClient;
}
