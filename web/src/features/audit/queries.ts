import { infiniteQueryOptions } from '@tanstack/react-query';
import { apiClient, unwrapApi } from '@/api/client';
import type { components } from '@/api/schema';
import { omitUndefined } from '@/lib/omitUndefined';

/** 安全审计事件筛选枚举。 */
export type AuthEventFilter = components['schemas']['AuthEvent']['event'];

/** 访问记录身份筛选枚举。 */
export type AccessActorFilter = components['schemas']['AccessLog']['actor'];

/** MCP 调用结果筛选枚举。 */
export type MCPCallStatusFilter = components['schemas']['MCPCallLog']['status'];

/** 安全审计列表筛选参数。 */
export interface AuthEventsFilter {
  event?: AuthEventFilter | undefined;
  ip?: string | undefined;
}

/** 访问记录列表筛选参数。 */
export interface AccessLogsFilter {
  actor?: AccessActorFilter | undefined;
  ip?: string | undefined;
}

/** MCP 调用审计列表筛选参数。 */
export interface MCPCallsFilter {
  tool?: string | undefined;
  status?: MCPCallStatusFilter | undefined;
  ip?: string | undefined;
}

/** 安全审计、访问记录与 MCP 调用日志查询键。 */
export const auditQueryKeys = {
  all: () => ['audit'] as const,
  authEvents: (filter: AuthEventsFilter) => ['audit', 'auth-events', filter] as const,
  accessLogs: (filter: AccessLogsFilter) => ['audit', 'access-logs', filter] as const,
  mcpCalls: (filter: MCPCallsFilter) => ['audit', 'mcp-calls', filter] as const,
};

/**
 * 分页拉取安全审计事件。
 */
export function authEventsInfiniteQueryOptions(filter: AuthEventsFilter) {
  return infiniteQueryOptions({
    queryKey: auditQueryKeys.authEvents(filter),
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
export function accessLogsInfiniteQueryOptions(filter: AccessLogsFilter) {
  return infiniteQueryOptions({
    queryKey: auditQueryKeys.accessLogs(filter),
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

/**
 * 分页拉取 MCP 工具调用审计日志。
 */
export function mcpCallsInfiniteQueryOptions(filter: MCPCallsFilter) {
  return infiniteQueryOptions({
    queryKey: auditQueryKeys.mcpCalls(filter),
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
