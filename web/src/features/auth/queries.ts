import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query';
import { apiClient, unwrapApi, unwrapEmptyApi } from '@/api/client';
import type { components } from '@/api/schema';

export type MetaInfo = components['schemas']['MetaBody'];
export type LoginPayload = components['schemas']['LoginBody'];

/** 站点元信息与认证态的统一查询键。 */
export const authQueryKeys = {
  meta: () => ['auth', 'meta'] as const,
};

/**
 * 根据服务端能力矩阵判定当前访问态。
 *
 * @param meta GET /api/v1/meta 返回的能力声明
 */
export function resolveAccessMode(
  meta: MetaInfo,
): 'authenticated' | 'anonymous' | 'login_required' {
  if (meta.authenticated) {
    return 'authenticated';
  }
  if (meta.allow_anonymous) {
    return 'anonymous';
  }
  return 'login_required';
}

/**
 * 查询站点元信息、登录状态与权限开关。
 */
export function metaQueryOptions() {
  return queryOptions({
    queryKey: authQueryKeys.meta(),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/meta');
      return unwrapApi(res, { ignoreUnauthorizedCallback: true });
    },
    staleTime: 30_000,
    retry: false,
  });
}

/**
 * 静态密钥登录变更，成功后刷新全局元信息与受保护缓存。
 */
export function useLoginMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: LoginPayload) => {
      const res = await apiClient.POST('/api/v1/auth/login', { body });
      return unwrapApi(res, { ignoreUnauthorizedCallback: true });
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries();
    },
  });
}

/**
 * 退出当前设备登录，清空缓存并重新拉取公开元信息。
 */
export function useLogoutMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const res = await apiClient.POST('/api/v1/auth/logout');
      unwrapEmptyApi(res, { ignoreUnauthorizedCallback: true });
    },
    onSuccess: async () => {
      queryClient.clear();
      await queryClient.fetchQuery(metaQueryOptions());
    },
  });
}
