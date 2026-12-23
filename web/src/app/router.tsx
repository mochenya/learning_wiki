import { useQuery } from '@tanstack/react-query';
import {
  createRootRoute,
  createRoute,
  createRouter,
  lazyRouteComponent,
  Link,
  Outlet,
  useNavigate,
} from '@tanstack/react-router';
import { useEffect } from 'react';
import { AppShell } from '@/app/layout/AppShell';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { metaQueryOptions, resolveAccessMode } from '@/features/auth/queries';
import type { DoubtFilterPreset } from '@/features/doubts/queries';

const AtlasPage = lazyRouteComponent(() => import('@/features/atlas/AtlasPage'), 'AtlasPage');
const AuditPage = lazyRouteComponent(() => import('@/features/audit/AuditPage'), 'AuditPage');
const LoginPage = lazyRouteComponent(() => import('@/features/auth/LoginPage'), 'LoginPage');
const ConceptDetailPage = lazyRouteComponent(
  () => import('@/features/concepts/ConceptDetailPage'),
  'ConceptDetailPage',
);
const DoubtsPage = lazyRouteComponent(() => import('@/features/doubts/DoubtsPage'), 'DoubtsPage');
const SessionDetailPage = lazyRouteComponent(
  () => import('@/features/sessions/SessionDetailPage'),
  'SessionDetailPage',
);
const SessionsPage = lazyRouteComponent(
  () => import('@/features/sessions/SessionsPage'),
  'SessionsPage',
);
const SettingsPage = lazyRouteComponent(
  () => import('@/features/settings/SettingsPage'),
  'SettingsPage',
);

/**
 * 根路由：同步浏览器标题。
 */
function RootLayout() {
  const { data: meta } = useQuery(metaQueryOptions());

  useEffect(() => {
    const title = meta?.site_title?.trim() || 'Learning Wiki';
    document.title = title;
  }, [meta?.site_title]);

  return <Outlet />;
}

/**
 * 带左侧 Sidebar 的受保护主布局；未登录且未开启访客浏览时跳转至 /login。
 */
function ShellLayout() {
  const navigate = useNavigate();
  const { data: meta, isLoading, error } = useQuery(metaQueryOptions());

  const accessMode = meta ? resolveAccessMode(meta) : null;

  useEffect(() => {
    if (accessMode === 'login_required') {
      void navigate({ to: '/login', replace: true });
    }
  }, [accessMode, navigate]);

  if (isLoading) {
    return (
      <div className="flex h-full items-center justify-center bg-paper text-sm text-ink-muted">
        正在加载...
      </div>
    );
  }

  if (error || !meta) {
    return (
      <div className="flex h-full items-center justify-center bg-paper p-6">
        <Card className="max-w-md space-y-3 text-center">
          <h1 className="font-serif text-xl font-semibold text-pine">暂时无法连接服务</h1>
          <p className="text-sm text-ink-muted">请确认本地或远程服务正在运行后重试。</p>
          <Button type="button" variant="primary" onClick={() => window.location.reload()}>
            重新加载
          </Button>
        </Card>
      </div>
    );
  }

  if (accessMode === 'login_required') {
    return null;
  }

  return (
    <AppShell meta={meta}>
      <Outlet />
    </AppShell>
  );
}

/**
 * 仅管理员可访问的管理页面守卫（保护 /audit 与 /settings）。
 */
function AdminOnlyPage({ children }: { children: React.ReactNode }) {
  const { data: meta } = useQuery(metaQueryOptions());
  if (!meta?.authenticated) {
    return (
      <div className="flex h-full items-center justify-center p-6">
        <Card className="max-w-md space-y-3 text-center">
          <h1 className="font-serif text-xl font-semibold text-pine">需要管理员登录</h1>
          <p className="text-sm text-ink-muted">当前为只读浏览模式，登录后可访问日志与设置。</p>
          <Button variant="primary" asChild>
            <Link to="/login">前往登录</Link>
          </Button>
        </Card>
      </div>
    );
  }
  return <>{children}</>;
}

/**
 * 404 兜底页面。
 */
function NotFoundPage() {
  return (
    <div className="flex h-full items-center justify-center bg-paper p-6">
      <Card className="max-w-md space-y-3 text-center">
        <h1 className="font-serif text-2xl font-semibold text-pine">页面不存在</h1>
        <p className="text-sm text-ink-muted">你访问的地址可能已变更或不存在。</p>
        <Button variant="primary" asChild>
          <Link to="/">返回知识图谱</Link>
        </Button>
      </Card>
    </div>
  );
}

const rootRoute = createRootRoute({
  component: RootLayout,
  notFoundComponent: NotFoundPage,
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  component: LoginPage,
});

const shellRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: '_shell',
  component: ShellLayout,
});

export interface AtlasSearchParams {
  node?: string | undefined;
  kind?: 'concept' | 'session' | undefined;
}

const atlasRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/',
  validateSearch: (search: Record<string, unknown>): AtlasSearchParams => {
    const node = typeof search.node === 'string' && search.node ? search.node : undefined;
    const kind =
      search.kind === 'concept' || search.kind === 'session'
        ? search.kind
        : node
          ? 'concept'
          : undefined;
    return { node, kind };
  },
  component: AtlasPage,
});

const conceptDetailRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/concepts/$conceptId',
  component: ConceptDetailPage,
});

export interface SessionsSearchParams {
  q?: string | undefined;
  concept?: string | undefined;
  provider?: string | undefined;
}

const sessionsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/sessions',
  validateSearch: (search: Record<string, unknown>): SessionsSearchParams => ({
    q: typeof search.q === 'string' && search.q ? search.q : undefined,
    concept: typeof search.concept === 'string' && search.concept ? search.concept : undefined,
    provider: typeof search.provider === 'string' && search.provider ? search.provider : undefined,
  }),
  component: SessionsPage,
});

const sessionDetailRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/sessions/$sessionId',
  component: SessionDetailPage,
});

export interface DoubtsSearchParams {
  status?: DoubtFilterPreset | undefined;
  concept?: string | undefined;
}

const doubtsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/doubts',
  validateSearch: (search: Record<string, unknown>): DoubtsSearchParams => {
    const validStatus: DoubtFilterPreset[] = ['open', 'unknown', 'resolved', 'all'];
    const status =
      typeof search.status === 'string' && validStatus.includes(search.status as DoubtFilterPreset)
        ? (search.status as DoubtFilterPreset)
        : undefined;
    return {
      status,
      concept: typeof search.concept === 'string' && search.concept ? search.concept : undefined,
    };
  },
  component: DoubtsPage,
});

const auditRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/audit',
  component: () => (
    <AdminOnlyPage>
      <AuditPage />
    </AdminOnlyPage>
  ),
});

const settingsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/settings',
  component: () => (
    <AdminOnlyPage>
      <SettingsPage />
    </AdminOnlyPage>
  ),
});

const routeTree = rootRoute.addChildren([
  loginRoute,
  shellRoute.addChildren([
    atlasRoute,
    conceptDetailRoute,
    sessionsRoute,
    sessionDetailRoute,
    doubtsRoute,
    auditRoute,
    settingsRoute,
  ]),
]);

export const router = createRouter({
  routeTree,
  defaultErrorComponent: () => (
    <div role="alert" className="p-6 text-ink">
      <p>页面加载失败，请刷新后重试。</p>
      <Button className="mt-3" onClick={() => window.location.reload()}>
        刷新页面
      </Button>
    </div>
  ),
  defaultPreload: 'intent',
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
