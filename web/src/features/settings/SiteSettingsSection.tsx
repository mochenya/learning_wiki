import { useQuery } from '@tanstack/react-query';
import { Check } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { ErrorNotice } from '@/components/ui/feedback';
import { Input } from '@/components/ui/input';
import { usePatchWebSettingsMutation, webSettingsQueryOptions, type WebSettings } from './queries';
import { SettingToggleRow } from './SettingToggleRow';

interface SiteSettingsDraft {
  site_title: string;
  site_subtitle: string;
  allow_anonymous: boolean;
  hide_source_locator: boolean;
  robots_disallow: boolean;
  session_ttl_days: string;
  access_log_enabled: boolean;
  access_log_retention_days: string;
}

function toSiteSettingsDraft(settings: WebSettings): SiteSettingsDraft {
  return {
    site_title: settings.site_title,
    site_subtitle: settings.site_subtitle,
    allow_anonymous: settings.allow_anonymous,
    hide_source_locator: settings.hide_source_locator,
    robots_disallow: settings.robots_disallow,
    session_ttl_days: String(settings.session_ttl_days),
    access_log_enabled: settings.access_log_enabled,
    access_log_retention_days: String(settings.access_log_retention_days),
  };
}

function parsePositiveInt(raw: string, fallback: number): number {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) {
    return fallback;
  }
  const parsed = Number.parseInt(trimmed, 10);
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : fallback;
}

/**
 * 站点展示、访客权限与日志保留策略（保存后立即生效）。
 */
export function SiteSettingsSection() {
  const query = useQuery(webSettingsQueryOptions());

  if (query.isLoading) {
    return (
      <Card className="space-y-4">
        <div className="h-6 w-40 animate-pulse rounded-lg bg-paper" />
        <div className="h-24 animate-pulse rounded-2xl bg-paper" />
      </Card>
    );
  }

  if (query.error || !query.data) {
    return (
      <ErrorNotice message={getErrorMessage(query.error, '加载站点设置失败')} variant="card" />
    );
  }

  return <SiteSettingsForm settings={query.data} />;
}

function SiteSettingsForm({ settings }: { settings: WebSettings }) {
  const patchMutation = usePatchWebSettingsMutation();
  // 未编辑时直接读取服务端快照，避免用 key 重建组件冲掉保存成功提示或打断后台刷新期间的编辑态。
  const [draft, setDraft] = useState<SiteSettingsDraft | null>(null);
  const [savedNotice, setSavedNotice] = useState(false);

  const current = draft ?? toSiteSettingsDraft(settings);

  const updateDraft = (patch: Partial<SiteSettingsDraft>) => {
    setSavedNotice(false);
    setDraft((prev) => ({
      ...(prev ?? toSiteSettingsDraft(settings)),
      ...patch,
    }));
  };

  const handleSave = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSavedNotice(false);
    patchMutation.mutate(
      {
        site_title: current.site_title.trim(),
        site_subtitle: current.site_subtitle.trim(),
        allow_anonymous: current.allow_anonymous,
        hide_source_locator: current.hide_source_locator,
        robots_disallow: current.robots_disallow,
        session_ttl_days: parsePositiveInt(current.session_ttl_days, settings.session_ttl_days),
        access_log_enabled: current.access_log_enabled,
        access_log_retention_days: parsePositiveInt(
          current.access_log_retention_days,
          settings.access_log_retention_days,
        ),
      },
      {
        onSuccess: () => {
          setDraft(null);
          setSavedNotice(true);
        },
      },
    );
  };

  return (
    <form onSubmit={handleSave} className="space-y-4">
      <Card className="space-y-5">
        <div>
          <h2 className="font-serif text-lg font-semibold text-pine">站点信息</h2>
          <p className="mt-0.5 text-xs text-ink-muted">修改后立即生效，无需重启服务</p>
        </div>

        <div className="space-y-4">
          <div className="space-y-1.5">
            <label htmlFor="site-title" className="block text-sm font-medium text-ink">
              站点名称
            </label>
            <Input
              id="site-title"
              value={current.site_title}
              maxLength={80}
              required
              onChange={(e) => updateDraft({ site_title: e.target.value })}
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor="site-subtitle" className="block text-sm font-medium text-ink">
              站点简介
            </label>
            <Input
              id="site-subtitle"
              value={current.site_subtitle}
              maxLength={200}
              placeholder="可选，将显示在登录页标题下方"
              onChange={(e) => updateDraft({ site_subtitle: e.target.value })}
            />
          </div>
        </div>
      </Card>

      <Card className="divide-y divide-line">
        <div className="pb-4">
          <h2 className="font-serif text-lg font-semibold text-pine">访问与隐私</h2>
        </div>

        <SettingToggleRow
          title="允许访客只读浏览"
          description="开启后，未登录访客可进入知识库查看内容，但不能修改任何设置或数据"
          checked={current.allow_anonymous}
          onCheckedChange={(checked) => updateDraft({ allow_anonymous: checked })}
        />

        <SettingToggleRow
          title="访客隐藏原始对话链接"
          description="在只读模式下隐藏外部对话地址与线程标识，仅保留来源平台名称"
          checked={current.hide_source_locator}
          onCheckedChange={(checked) => updateDraft({ hide_source_locator: checked })}
        />

        <SettingToggleRow
          title="禁止搜索引擎收录"
          description="告知搜索引擎不要抓取本站点页面"
          checked={current.robots_disallow}
          onCheckedChange={(checked) => updateDraft({ robots_disallow: checked })}
        />

        <div className="flex flex-col gap-2 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <label htmlFor="site-session-ttl" className="block text-sm font-medium text-ink">
              登录有效天数
            </label>
            <div className="text-xs text-ink-muted">新登录设备的最长保持时间（1 至 90 天）</div>
          </div>
          <Input
            id="site-session-ttl"
            type="number"
            min={1}
            max={90}
            value={current.session_ttl_days}
            onChange={(e) => updateDraft({ session_ttl_days: e.target.value })}
            className="w-28 text-center font-mono"
          />
        </div>

        <SettingToggleRow
          title="记录访问日志"
          description="记录知识库的浏览请求，便于在「日志与审计」中查看"
          checked={current.access_log_enabled}
          onCheckedChange={(checked) => updateDraft({ access_log_enabled: checked })}
        />

        <div className="flex flex-col gap-2 pt-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <label
              htmlFor="site-access-log-retention"
              className="block text-sm font-medium text-ink"
            >
              访问日志保留天数
            </label>
            <div className="text-xs text-ink-muted">
              超过期限的访问记录会自动清理（1 至 365 天）
            </div>
          </div>
          <Input
            id="site-access-log-retention"
            type="number"
            min={1}
            max={365}
            value={current.access_log_retention_days}
            disabled={!current.access_log_enabled}
            onChange={(e) => updateDraft({ access_log_retention_days: e.target.value })}
            className="w-28 text-center font-mono"
          />
        </div>
      </Card>

      {patchMutation.error ? (
        <ErrorNotice
          message={getErrorMessage(patchMutation.error, '保存设置失败')}
          variant="inline"
        />
      ) : null}

      <div className="flex items-center justify-end gap-3">
        {savedNotice ? (
          <span className="inline-flex items-center gap-1 text-sm text-sage" role="status">
            <Check className="h-4 w-4" />
            已保存并生效
          </span>
        ) : null}
        <Button type="submit" variant="primary" disabled={patchMutation.isPending}>
          {patchMutation.isPending ? '保存中...' : '保存设置'}
        </Button>
      </div>
    </form>
  );
}
