import { useQuery } from '@tanstack/react-query';
import { statusOptions, useAutoCheck } from '@/features/settings/system/queries';
import { Link, useNavigate, useRouterState } from '@tanstack/react-router';
import {
  BookOpen,
  HelpCircle,
  LogIn,
  LogOut,
  Menu,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  ShieldCheck,
  X,
} from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { BrandMark } from '@/components/brand/BrandMark';
import { Button } from '@/components/ui/button';
import type { MetaInfo } from '@/features/auth/queries';
import { useLogoutMutation } from '@/features/auth/queries';
import { CommandSearchDialog } from '@/features/search/CommandSearchDialog';
import { cn } from '@/lib/cn';

const SIDEBAR_STORAGE_KEY = 'learningwiki.sidebar.collapsed';

interface NavItem {
  to: '/' | '/sessions' | '/doubts' | '/audit' | '/settings';
  label: string;
  icon: typeof Network;
  adminOnly?: boolean;
}

const PRIMARY_NAV: NavItem[] = [
  { to: '/', label: '知识图谱', icon: Network },
  { to: '/sessions', label: '学习记录', icon: BookOpen },
  { to: '/doubts', label: '疑惑', icon: HelpCircle },
];

const ADMIN_NAV: NavItem[] = [
  { to: '/audit', label: '日志与审计', icon: ShieldCheck, adminOnly: true },
  { to: '/settings', label: '设置', icon: Settings, adminOnly: true },
];

export interface AppShellProps {
  meta: MetaInfo;
  children: ReactNode;
}

/**
 * 应用主框架：仅采用左侧 Sidebar 切换页面，不设顶部切页栏。
 * 支持桌面端折叠收起、移动端抽屉展开，以及全局 ⌘K / Ctrl+K 搜索。
 */
export function AppShell({ meta, children }: AppShellProps) {
  const navigate = useNavigate();
  useAutoCheck(meta.authenticated);
  const { data: system } = useQuery({ ...statusOptions, enabled: meta.authenticated });
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const logoutMutation = useLogoutMutation();

  const [collapsed, setCollapsed] = useState<boolean>(() => {
    try {
      return window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === '1';
    } catch {
      return false;
    }
  });
  const [mobileMenuPath, setMobileMenuPath] = useState<string | null>(null);
  const [searchOpen, setSearchOpen] = useState(false);
  const mobileOpen = mobileMenuPath === pathname;

  const toggleCollapsed = () => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        window.localStorage.setItem(SIDEBAR_STORAGE_KEY, next ? '1' : '0');
      } catch {
        // 忽略受限环境下的本地存储错误
      }
      return next;
    });
  };

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setSearchOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const isRouteActive = (to: NavItem['to']): boolean => {
    if (to === '/') {
      return pathname === '/' || pathname.startsWith('/concepts');
    }
    return pathname === to || pathname.startsWith(`${to}/`);
  };

  const handleLogout = async () => {
    try {
      await logoutMutation.mutateAsync();
      await navigate({ to: '/login', replace: true });
    } catch {
      // 忽略异常并回到登录页
      await navigate({ to: '/login', replace: true });
    }
  };

  const siteTitle = meta.site_title?.trim() || 'Learning Wiki';

  const renderSidebarContent = (isCompact: boolean) => (
    <div className="flex h-full flex-col gap-4 px-3 py-4">
      <div
        className={cn(
          'flex items-center gap-2 px-1',
          isCompact ? 'flex-col justify-center' : 'justify-between',
        )}
      >
        <Link to="/" className="min-w-0 focus:outline-none">
          <BrandMark title={siteTitle} variant={isCompact ? 'compact' : 'sidebar'} />
        </Link>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          onClick={toggleCollapsed}
          className="hidden md:inline-flex"
          aria-label={isCompact ? '展开侧边栏' : '收起侧边栏'}
          title={isCompact ? '展开侧边栏' : '收起侧边栏'}
        >
          {isCompact ? (
            <PanelLeftOpen className="h-4 w-4" />
          ) : (
            <PanelLeftClose className="h-4 w-4" />
          )}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          onClick={() => setMobileMenuPath(null)}
          className="md:hidden"
          aria-label="关闭导航菜单"
        >
          <X className="h-4 w-4" />
        </Button>
      </div>

      <button
        type="button"
        onClick={() => setSearchOpen(true)}
        className={cn(
          'flex items-center gap-2 rounded-[var(--radius-control)] border border-line bg-surface text-sm text-ink-muted transition-[color,border-color,background-color,box-shadow] duration-200 hover:border-sage hover:text-pine cursor-pointer',
          isCompact ? 'h-10 w-10 justify-center self-center p-0' : 'w-full px-3 py-2.5',
        )}
        title="搜索（⌘K）"
      >
        <Search className="h-4 w-4 shrink-0" />
        {!isCompact ? (
          <>
            <span className="truncate">搜索</span>
            <kbd className="ml-auto rounded-md border border-line bg-paper px-1.5 py-0.5 font-mono text-[11px] text-ink-muted">
              ⌘K
            </kbd>
          </>
        ) : null}
      </button>

      <nav className="flex flex-1 flex-col gap-5 overflow-y-auto" aria-label="主导航">
        <div className="space-y-1">
          {!isCompact ? (
            <div className="px-2.5 pb-1 text-xs font-medium text-ink-muted/85">知识库</div>
          ) : null}
          {PRIMARY_NAV.map((item) => {
            const Icon = item.icon;
            const active = isRouteActive(item.to);
            return (
              <Link
                key={item.to}
                to={item.to}
                title={isCompact ? item.label : undefined}
                className={cn(
                  'relative flex items-center gap-2.5 rounded-[var(--radius-control)] text-sm font-medium transition-[color,background-color] duration-200 before:absolute before:left-0 before:top-2 before:bottom-2 before:w-0.5 before:rounded-full before:bg-brass before:opacity-0',
                  isCompact ? 'h-10 w-10 justify-center self-center' : 'px-3 py-2.5',
                  active
                    ? 'bg-sage-tint text-pine before:opacity-100'
                    : 'text-ink-muted hover:bg-surface/80 hover:text-ink',
                )}
              >
                <Icon className="h-4 w-4 shrink-0" />
                {!isCompact ? <span className="truncate">{item.label}</span> : null}
              </Link>
            );
          })}
        </div>

        {meta.authenticated ? (
          <div className="space-y-1">
            {!isCompact ? (
              <div className="px-2.5 pb-1 text-xs font-medium text-ink-muted/85">管理</div>
            ) : null}
            {ADMIN_NAV.map((item) => {
              const Icon = item.icon;
              const active = isRouteActive(item.to);
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  title={isCompact ? item.label : undefined}
                  className={cn(
                    'relative flex items-center gap-2.5 rounded-[var(--radius-control)] text-sm font-medium transition-[color,background-color] duration-200 before:absolute before:left-0 before:top-2 before:bottom-2 before:w-0.5 before:rounded-full before:bg-brass before:opacity-0',
                    isCompact ? 'h-10 w-10 justify-center self-center' : 'px-3 py-2.5',
                    active
                      ? 'bg-sage-tint text-pine before:opacity-100'
                      : 'text-ink-muted hover:bg-surface/80 hover:text-ink',
                  )}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  {!isCompact ? <span className="truncate">{item.label}</span> : null}
                </Link>
              );
            })}
          </div>
        ) : null}
      </nav>

      <div className="space-y-2 border-t border-line/80 pt-3">
        {!isCompact && meta.authenticated && meta.version && (
          <Link
            to="/settings"
            hash="system"
            className="block truncate px-2 text-xs text-ink-muted hover:text-pine"
            title={meta.version}
          >
            版本 {meta.version}{' '}
            {system?.restart_required
              ? ' · 待重启'
              : system?.phase === 'available'
                ? ' · 有更新'
                : ''}
          </Link>
        )}
        {!isCompact ? (
          <div className="flex items-center justify-between rounded-[var(--radius-panel)] border border-line/80 bg-surface px-3 py-2 text-xs text-ink-muted">
            <span className="flex items-center gap-2">
              <span
                className={cn(
                  'inline-block h-2 w-2 rounded-full',
                  meta.authenticated ? 'bg-sage' : 'bg-brass',
                )}
              />
              {meta.authenticated ? (meta.can_manage_config ? '本地管理' : '管理员') : '只读模式'}
            </span>
            {meta.mode ? (
              <span className="font-mono text-[11px] text-ink-muted/80">
                {meta.mode === 'local' ? '本地库' : '远程'}
              </span>
            ) : null}
          </div>
        ) : null}

        {meta.authenticated ? (
          <button
            type="button"
            onClick={handleLogout}
            disabled={logoutMutation.isPending}
            title={isCompact ? '退出登录' : undefined}
            className={cn(
              'flex items-center gap-2.5 rounded-xl text-sm font-medium text-ink-muted transition-colors hover:bg-rust-tint hover:text-rust cursor-pointer',
              isCompact ? 'h-10 w-10 justify-center self-center' : 'w-full px-3 py-2',
            )}
          >
            <LogOut className="h-4 w-4 shrink-0" />
            {!isCompact ? <span>退出登录</span> : null}
          </button>
        ) : (
          <Link
            to="/login"
            title={isCompact ? '管理员登录' : undefined}
            className={cn(
              'flex items-center gap-2.5 rounded-xl text-sm font-medium text-pine transition-colors hover:bg-sage-tint',
              isCompact ? 'h-10 w-10 justify-center self-center' : 'w-full px-3 py-2',
            )}
          >
            <LogIn className="h-4 w-4 shrink-0" />
            {!isCompact ? <span>管理员登录</span> : null}
          </Link>
        )}
      </div>
    </div>
  );

  return (
    <div className="flex h-full w-full overflow-hidden bg-paper">
      {/* 桌面端左侧 Sidebar */}
      <aside
        className={cn(
          'hidden shrink-0 border-r border-line bg-sidebar transition-[width] duration-200 md:block',
          collapsed ? 'w-[72px]' : 'w-[236px]',
        )}
      >
        {renderSidebarContent(collapsed)}
      </aside>

      {/* 移动端浮起菜单入口（不占整行顶栏高度） */}
      <Button
        type="button"
        variant="outline"
        size="icon"
        onClick={() => setMobileMenuPath(pathname)}
        className="fixed left-3 top-3 z-30 shadow-sm md:hidden"
        aria-label="打开导航菜单"
      >
        <Menu className="h-4 w-4" />
      </Button>

      {/* 移动端侧栏抽屉 */}
      {mobileOpen ? (
        <div className="fixed inset-0 z-40 flex md:hidden">
          <div
            className="fixed inset-0 bg-ink/25 backdrop-blur-[2px]"
            onClick={() => setMobileMenuPath(null)}
          />
          <aside className="relative z-10 h-full w-[256px] border-r border-line bg-sidebar shadow-xl">
            {renderSidebarContent(false)}
          </aside>
        </div>
      ) : null}

      {/* 右侧主内容区 */}
      <main className="relative flex min-w-0 flex-1 flex-col overflow-hidden">{children}</main>

      <CommandSearchDialog open={searchOpen} onOpenChange={setSearchOpen} />
    </div>
  );
}
