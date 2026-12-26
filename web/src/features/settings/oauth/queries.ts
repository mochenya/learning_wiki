import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

/** MCP 服务的 OAuth 配置草稿。 */
export type OAuthConfig = components['schemas']['OAuthConfig'];
/** 当前服务正在使用的配置、版本与缓存状态。 */
export type Snapshot = components['schemas']['OAuthSnapshot'];

const path = '/api/v1/web/oauth';
const key = ['settings', 'oauth'] as const;

/** 状态刷新与草稿编辑独立。 */
export function oauthQuery() {
  return queryOptions({
    queryKey: key,
    queryFn: async () => unwrapApi(await apiClient.GET(path)),
    staleTime: 0,
  });
}

/** 诊断只使用草稿，不更新当前配置。 */
export function useProbe() {
  return useMutation({
    mutationFn: async (body: OAuthConfig) =>
      unwrapApi(await apiClient.POST('/api/v1/web/oauth/test', { body })),
  });
}

/** 访问密钥只随本次请求发送，不放入 mutation 缓存。 */
export function useApplyOAuth() {
  const client = useQueryClient();
  return async (revision: number, token: string, config?: OAuthConfig) => {
    const header = { 'X-Admin-Token': token };
    const result = config
      ? unwrapApi(
          await apiClient.PUT(path, {
            params: { header },
            body: { config: { ...config, enabled: Boolean(config.enabled) }, revision },
          }),
        )
      : unwrapApi(await apiClient.DELETE(path, { params: { header, query: { revision } } }));
    await client.cancelQueries({ queryKey: key });
    client.setQueryData(key, result);
  };
}
