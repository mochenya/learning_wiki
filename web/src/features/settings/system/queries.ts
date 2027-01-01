import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

type Status = components['schemas']['UpdateStatus'];
const key = ['system', 'update'] as const;
const day = 86400000;
const preference = 'learningwiki.autoCheck';

/** 仅在任务执行期间轮询，切换页面后由侧栏继续观察。 */
export function busy(phase: Status['phase']) {
  return ['checking', 'downloading', 'verifying', 'installing'].includes(phase);
}

export const statusOptions = queryOptions({
  queryKey: key,
  queryFn: async () => unwrapApi(await apiClient.GET('/api/v1/system/update')),
  refetchInterval: (q) => (q.state.data && busy(q.state.data.phase) ? 1000 : false),
  retry: false,
});

function optedIn() {
  try {
    return localStorage.getItem(preference) === '1';
  } catch {
    return false;
  }
}

/** 仅本浏览器主动开启后才联网。服务端负责跨标签页去重。 */
export function useAutoCheck(authenticated: boolean) {
  const client = useQueryClient();
  const option = useQuery({
    queryKey: ['system', 'auto'],
    queryFn: optedIn,
    initialData: optedIn,
    staleTime: Infinity,
  });
  const enabled = authenticated && option.data;
  useQuery({
    queryKey: ['system', 'daily-check'],
    enabled,
    queryFn: async () => {
      const result = unwrapApi(
        await apiClient.POST('/api/v1/system/update/check', { params: { query: { auto: true } } }),
      );
      client.setQueryData(key, result);
      return result.checked_at ?? null;
    },
    staleTime: day,
    refetchInterval: day,
    retry: false,
  });
  return {
    enabled,
    set: (value: boolean) => {
      localStorage.setItem(preference, value ? '1' : '0');
      client.setQueryData(['system', 'auto'], value);
    },
  };
}

/** 安装参数固定为弹窗中确认的版本。 */
export function useUpdate() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (version?: string) =>
      version
        ? unwrapApi(
            await apiClient.POST('/api/v1/system/update', { body: { expected_version: version } }),
          )
        : unwrapApi(await apiClient.POST('/api/v1/system/update/check')),
    onSuccess: (state) => client.setQueryData(key, state),
    onError: () => client.invalidateQueries({ queryKey: key }),
  });
}

/** 旧进程仍可能响应，必须等到目标版本可用才刷新静态资源。 */
export async function restart(target: string) {
  unwrapApi(await apiClient.POST('/api/v1/system/restart'));
  const deadline = Date.now() + 30000;
  while (Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 1000));
    try {
      const meta = unwrapApi(
        await apiClient.GET('/api/v1/meta', {
          cache: 'no-store',
          signal: AbortSignal.timeout(2000),
        }),
      );
      if (!meta.authenticated || meta.version === target) {
        window.location.reload();
        return;
      }
    } catch {
      /* 服务切换时连接可能暂时中断。 */
    }
  }
  throw new Error('未检测到新版本。请刷新页面，或检查终端并按原参数重新启动服务。');
}

/** 当前进程的构建信息。 */
export const infoOptions = queryOptions({
  queryKey: ['system', 'info'],
  queryFn: async () => unwrapApi(await apiClient.GET('/api/v1/system/info')),
});
