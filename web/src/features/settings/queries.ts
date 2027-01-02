import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query';
import { apiClient, unwrapApi, unwrapEmptyApi } from '@/api/client';
import type { components } from '@/api/schema';
import { authQueryKeys } from '@/features/auth/queries';

export type WebSettings = components['schemas']['Settings'];
export type WebSettingsPatch = components['schemas']['SettingsPatch'];
export type DeviceSession = components['schemas']['WebSession'];
export type LocalConfigModel = components['schemas']['Config'];

export const settingsQueryKeys = {
  webSettings: () => ['settings', 'web'] as const,
  authSessions: () => ['settings', 'auth-sessions'] as const,
  localConfig: () => ['settings', 'local-config'] as const,
};

/**
 * 读取站点动态设置。
 */
export function webSettingsQueryOptions() {
  return queryOptions({
    queryKey: settingsQueryKeys.webSettings(),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/web/settings');
      return unwrapApi(res);
    },
    staleTime: 15_000,
  });
}

/**
 * 局部保存站点动态设置，并同步刷新站点元信息。
 */
export function usePatchWebSettingsMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: WebSettingsPatch) => {
      const res = await apiClient.PATCH('/api/v1/web/settings', { body });
      return unwrapApi(res);
    },
    onSuccess: async (updated) => {
      queryClient.setQueryData(settingsQueryKeys.webSettings(), updated);
      await queryClient.invalidateQueries({ queryKey: authQueryKeys.meta() });
    },
  });
}

/**
 * 读取全部活跃登录设备列表。
 */
export function authSessionsQueryOptions() {
  return queryOptions({
    queryKey: settingsQueryKeys.authSessions(),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/auth/sessions');
      return unwrapApi(res);
    },
    staleTime: 15_000,
  });
}

/**
 * 修改指定登录设备的自定义名称。
 */
export function useRenameAuthSessionMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, deviceName }: { id: string; deviceName: string }) => {
      const res = await apiClient.PATCH('/api/v1/auth/sessions/{id}', {
        params: { path: { id } },
        body: { device_name: deviceName },
      });
      return unwrapApi(res);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: settingsQueryKeys.authSessions() });
    },
  });
}

/**
 * 移除指定登录设备。
 */
export function useRevokeAuthSessionMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await apiClient.DELETE('/api/v1/auth/sessions/{id}', {
        params: { path: { id } },
      });
      unwrapEmptyApi(res);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: settingsQueryKeys.authSessions() });
    },
  });
}

/**
 * 一次性移除除当前设备外的全部会话。
 */
export function useRevokeOtherSessionsMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const res = await apiClient.DELETE('/api/v1/auth/sessions', {
        params: { query: { others: true } },
      });
      return unwrapApi(res);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: settingsQueryKeys.authSessions() });
    },
  });
}

/**
 * 读取本机配置文件视图（由 can_manage_config 决定是否可用）。
 */
export function localConfigQueryOptions(enabled: boolean) {
  return queryOptions({
    queryKey: settingsQueryKeys.localConfig(),
    queryFn: async () => {
      const res = await apiClient.GET('/api/v1/local/config');
      return unwrapApi(res);
    },
    enabled,
    staleTime: 15_000,
  });
}

/**
 * 保存本机配置文件。
 */
export function useSaveLocalConfigMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: LocalConfigModel) => {
      const res = await apiClient.PUT('/api/v1/local/config', { body });
      return unwrapApi(res);
    },
    onSuccess: (saved) => {
      queryClient.setQueryData(settingsQueryKeys.localConfig(), saved);
    },
  });
}

/**
 * 执行本机数据与连接状态检查。
 */
export function useRunDoctorMutation() {
  return useMutation({
    mutationFn: async () => {
      const res = await apiClient.GET('/api/v1/local/doctor');
      return unwrapApi(res);
    },
  });
}

/**
 * 创建本地数据库一致性快照备份。
 */
export function useCreateBackupMutation() {
  return useMutation({
    mutationFn: async (path: string) => {
      const res = await apiClient.POST('/api/v1/local/backup', { body: { path } });
      return unwrapApi(res);
    },
  });
}
