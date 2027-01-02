import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

/** 更新任务当前阶段与重启状态。 */
export type UpdateStatus = components['schemas']['UpdateStatus'];
/** 当前运行进程的构建元信息。 */
export type BuildInfo = components['schemas']['BuildInfo'];

export const systemQueryKeys = {
  update: () => ['system', 'update'] as const,
  info: () => ['system', 'info'] as const,
  auto: () => ['system', 'auto'] as const,
  dailyCheck: () => ['system', 'daily-check'] as const,
};

const ONE_DAY_MS = 86_400_000;
const AUTO_CHECK_PREFERENCE_KEY = 'learningwiki.autoCheck';

/** 判断更新流程是否正处于进行中的阶段。 */
export function isUpdateBusy(phase: UpdateStatus['phase']): boolean {
  return (
    phase === 'checking' ||
    phase === 'downloading' ||
    phase === 'verifying' ||
    phase === 'installing'
  );
}

/** 仅在任务执行期间轮询，切换页面后由侧栏继续观察。 */
export function updateStatusQueryOptions() {
  return queryOptions({
    queryKey: systemQueryKeys.update(),
    queryFn: async () => unwrapApi(await apiClient.GET('/api/v1/system/update')),
    refetchInterval: (q) => (q.state.data && isUpdateBusy(q.state.data.phase) ? 1000 : false),
    retry: false,
  });
}

/** 当前进程的构建信息。 */
export function systemInfoQueryOptions() {
  return queryOptions({
    queryKey: systemQueryKeys.info(),
    queryFn: async () => unwrapApi(await apiClient.GET('/api/v1/system/info')),
  });
}

function readAutoCheckPreference(): boolean {
  try {
    return localStorage.getItem(AUTO_CHECK_PREFERENCE_KEY) === '1';
  } catch {
    return false;
  }
}

/** 仅本浏览器主动开启后才联网。服务端负责跨标签页去重。 */
export function useAutoCheck(authenticated: boolean) {
  const queryClient = useQueryClient();
  const option = useQuery({
    queryKey: systemQueryKeys.auto(),
    queryFn: readAutoCheckPreference,
    initialData: readAutoCheckPreference,
    staleTime: Infinity,
  });
  const enabled = authenticated && option.data;

  useQuery({
    queryKey: systemQueryKeys.dailyCheck(),
    enabled,
    queryFn: async () => {
      const result = unwrapApi(
        await apiClient.POST('/api/v1/system/update/check', { params: { query: { auto: true } } }),
      );
      queryClient.setQueryData(systemQueryKeys.update(), result);
      return result.checked_at ?? null;
    },
    staleTime: ONE_DAY_MS,
    refetchInterval: ONE_DAY_MS,
    retry: false,
  });

  return {
    enabled,
    set: (value: boolean) => {
      localStorage.setItem(AUTO_CHECK_PREFERENCE_KEY, value ? '1' : '0');
      queryClient.setQueryData(systemQueryKeys.auto(), value);
    },
  };
}

/** 手动触发一次最新稳定版检查。 */
export function useCheckUpdateMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => unwrapApi(await apiClient.POST('/api/v1/system/update/check')),
    onSuccess: (state) => {
      queryClient.setQueryData(systemQueryKeys.update(), state);
    },
    onError: () => queryClient.invalidateQueries({ queryKey: systemQueryKeys.update() }),
  });
}

/** 安装参数固定为弹窗中确认的版本。 */
export function useInstallUpdateMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (version: string) =>
      unwrapApi(
        await apiClient.POST('/api/v1/system/update', { body: { expected_version: version } }),
      ),
    onSuccess: (state) => {
      queryClient.setQueryData(systemQueryKeys.update(), state);
    },
    onError: () => queryClient.invalidateQueries({ queryKey: systemQueryKeys.update() }),
  });
}

/** 旧进程仍可能响应，必须等到目标版本可用才刷新静态资源。 */
export async function restartService(target: string): Promise<void> {
  unwrapApi(await apiClient.POST('/api/v1/system/restart'));
  const deadline = Date.now() + 30_000;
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
