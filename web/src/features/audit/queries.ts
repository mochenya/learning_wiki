import { omitUndefined } from '@/lib/omitUndefined';
import { infiniteQueryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';

export type AuthEventFilter = components['schemas']['AuthEvent']['event'];
export type AccessActorFilter = components['schemas']['AccessLog']['actor'];
export type MCPCallStatusFilter = components['schemas']['MCPCallLog']['status'];

/**
 * 分页拉取安全审计事件。
 */
export function authEventsInfiniteQueryOptions(filter: {
  event?: AuthEventFilter | undefined;
  ip?: string | undefined;
}) {
  return infiniteQueryOptions({
    queryKey: ['audit', 'auth-events', filter] as const,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await apiClient.GET('/api/v1/web/logs/auth', {
        params: {
          query: omitUndefined({
            event: filter.event,
            ip: filter.ip || undefined,
            limit: 30,
            cursor: pageParam,
          }),
        },
      });
      return unwrapApi(res);
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor || undefined,
    staleTime: 15_000,
  });
}

/**
 * 分页拉取 API 访问记录。
 */
export function accessLogsInfiniteQueryOptions(filter: {
  actor?: AccessActorFilter | undefined;
  ip?: string | undefined;
}) {
  return infiniteQueryOptions({
    queryKey: ['audit', 'access-logs', filter] as const,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await apiClient.GET('/api/v1/web/logs/access', {
        params: {
          query: omitUndefined({
            actor: filter.actor,
            ip: filter.ip || undefined,
            limit: 30,
            cursor: pageParam,
          }),
        },
      });
      return unwrapApi(res);
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor || undefined,
    staleTime: 15_000,
  });
}

export function mcpCallsInfiniteQueryOptions(filter: {
  tool?: string | undefined;
  status?: MCPCallStatusFilter | undefined;
  ip?: string | undefined;
}) {
  return infiniteQueryOptions({
    queryKey: ['audit', 'mcp-calls', filter] as const,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await apiClient.GET('/api/v1/web/logs/mcp', {
        params: {
          query: omitUndefined({
            tool: filter.tool || undefined,
            status: filter.status,
            ip: filter.ip || undefined,
            limit: 30,
            cursor: pageParam,
          }),
        },
      });
      return unwrapApi(res);
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor || undefined,
    staleTime: 15_000,
  });
}
