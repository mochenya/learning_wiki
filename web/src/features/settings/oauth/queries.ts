import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

/** MCP 服务的 OAuth 配置草稿。 */
export type OAuthConfig = components['schemas']['OAuthConfig'];
/** 当前服务正在使用的 OAuth 配置、版本与缓存状态。 */
export type OAuthSnapshot = components['schemas']['OAuthSnapshot'];

const OAUTH_ENDPOINT = '/api/v1/web/oauth';

export const oauthQueryKeys = {
  snapshot: () => ['settings', 'oauth'] as const,
};

/**
 * 读取当前 OAuth 状态与配置快照。
 * 设置 staleTime 为 0 以确保每次刷新都拉取最新服务端快照，不依赖旧缓存。
 */
export function oauthQueryOptions() {
  return queryOptions({
    queryKey: oauthQueryKeys.snapshot(),
    queryFn: async () => unwrapApi(await apiClient.GET(OAUTH_ENDPOINT)),
    staleTime: 0,
  });
}

/** 诊断只使用草稿，不更新当前配置。 */
export function useProbeOAuthMutation() {
  return useMutation({
    mutationFn: async (body: OAuthConfig) =>
      unwrapApi(await apiClient.POST('/api/v1/web/oauth/test', { body })),
  });
}

/** 访问密钥只随本次请求发送，不放入 mutation 缓存。 */
export function useApplyOAuth() {
  const queryClient = useQueryClient();
  return async (revision: number, token: string, config?: OAuthConfig) => {
    const header = { 'X-Admin-Token': token };
    const result = config
      ? unwrapApi(
          await apiClient.PUT(OAUTH_ENDPOINT, {
            params: { header },
            body: { config: { ...config, enabled: Boolean(config.enabled) }, revision },
          }),
        )
      : unwrapApi(
          await apiClient.DELETE(OAUTH_ENDPOINT, {
            params: { header, query: { revision } },
          }),
        );
    const queryKey = oauthQueryKeys.snapshot();
    await queryClient.cancelQueries({ queryKey });
    queryClient.setQueryData(queryKey, result);
  };
}
