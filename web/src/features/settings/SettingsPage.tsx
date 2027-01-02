import { useQuery } from '@tanstack/react-query';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { metaQueryOptions } from '@/features/auth/queries';
import { cn } from '@/lib/cn';
import { DevicesSection } from './DevicesSection';
import { LocalAdminSection } from './LocalAdminSection';
import { OAuthSettingsSection } from './oauth/OAuthSettingsSection';
import { SiteSettingsSection } from './SiteSettingsSection';
import { SystemSection } from './system/SystemSection';

type SettingsSection = 'system' | 'oauth' | 'site' | 'devices' | 'local';

/**
 * 站点与系统设置页（/settings）。
 * 左侧按功能分组切换，右侧为圆角纸面设置卡片，根据运行模式动态展示本机配置与维护能力。
 */
export function SettingsPage() {
  const { data: meta } = useQuery(metaQueryOptions());
  const hash = useRouterState({ select: (s) => s.location.hash });
  const navigate = useNavigate();
  const section: SettingsSection =
    hash === 'system' || hash === 'devices' || hash === 'oauth' || hash === 'local' ? hash : 'site';

  const canManageLocal = Boolean(meta?.can_manage_config);
  const canManageOAuth = Boolean(meta?.can_manage_oauth);
  const effectiveSection: SettingsSection =
    (section === 'local' && !canManageLocal) || (section === 'oauth' && !canManageOAuth)
      ? 'site'
      : section;

  const sections: { id: SettingsSection; label: string }[] = [
    { id: 'site', label: '站点与访问' },
    { id: 'devices', label: '登录设备' },
    ...(canManageOAuth ? [{ id: 'oauth' as const, label: 'OAuth 鉴权' }] : []),
    ...(canManageLocal ? [{ id: 'local' as const, label: '本机配置与维护' }] : []),
    { id: 'system', label: '关于与更新' },
  ];

  return (
    <div className="h-full overflow-y-auto px-5 py-7 sm:px-8">
      <div className="mx-auto max-w-4xl space-y-5">
        <header className="border-b border-line pb-4 pl-10 md:pl-0">
          <h1 className="font-serif text-2xl font-semibold text-pine">设置</h1>
          <p className="mt-1 text-sm text-ink-muted">管理站点展示、访问权限、登录设备与服务配置</p>
        </header>

        <div className="grid gap-6 md:grid-cols-[190px_minmax(0,1fr)] md:items-start">
          <nav className="flex flex-row gap-1.5 overflow-x-auto md:flex-col" aria-label="设置分类">
            {sections.map((item) => {
              const active = effectiveSection === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => void navigate({ to: '/settings', hash: item.id, replace: true })}
                  className={cn(
                    'shrink-0 rounded-xl border px-3.5 py-2.5 text-left text-sm font-medium transition-colors cursor-pointer',
                    active
                      ? 'border-sage/35 bg-sage-tint text-pine'
                      : 'border-transparent text-ink-muted hover:bg-surface hover:text-ink',
                  )}
                >
                  {item.label}
                </button>
              );
            })}
          </nav>

          <div className="min-w-0">
            {effectiveSection === 'system' ? (
              <SystemSection remote={meta?.mode === 'remote'} />
            ) : null}
            {effectiveSection === 'site' ? <SiteSettingsSection /> : null}
            {effectiveSection === 'devices' ? <DevicesSection /> : null}
            {effectiveSection === 'oauth' ? <OAuthSettingsSection /> : null}
            {effectiveSection === 'local' && meta ? <LocalAdminSection meta={meta} /> : null}
          </div>
        </div>
      </div>
    </div>
  );
}
