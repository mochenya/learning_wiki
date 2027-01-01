import { useMutation, useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card, InsetPanel } from '@/components/ui/card';
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog';
import { Switch } from '@/components/ui/switch';
import { formatDateTime } from '@/lib/format';
import { infoOptions, busy, restart, statusOptions, useAutoCheck, useUpdate } from './queries';

const titles = {
  idle: '尚未检查更新',
  checking: '正在检查更新…',
  available: '发现新版本',
  up_to_date: '当前版本无需更新',
  development: '开发构建不参与版本比较',
  downloading: '正在下载…',
  verifying: '正在校验安装包…',
  installing: '正在安装…',
  restart_pending: '更新已安装，重启后生效',
  failed: '更新未完成',
};
const repo = 'https://github.com/mochenya/learning_wiki';

/** 展示提供当前页面的 Web 服务信息，远程数据源不受更新影响。 */
export function SystemSection({ remote }: { remote: boolean }) {
  const info = useQuery(infoOptions);
  const status = useQuery(statusOptions);
  const update = useUpdate();
  const reboot = useMutation({ mutationFn: restart });
  const auto = useAutoCheck(true);
  const [target, setTarget] = useState('');
  const [feedback, setFeedback] = useState('');
  const b = info.data,
    s = status.data;
  if (info.error || status.error)
    return <Card role="alert">{getErrorMessage(info.error ?? status.error)}</Card>;
  if (!b || !s) return <Card>正在读取版本信息…</Card>;
  const rows = [
    ['运行版本', b.version],
    ['构建类型', s.development ? '开发版' : b.version.includes('-rc.') ? '候选版' : '正式版'],
    ['Git 提交', b.commit],
    ['构建时间', b.build_time ? formatDateTime(b.build_time) : '未知'],
    ['Go 版本', b.go_version],
    ['运行平台', b.os + ' / ' + b.arch],
  ];
  const error = update.error ?? reboot.error;
  const latest = s.latest_version;
  return (
    <div className="space-y-4 text-sm text-ink">
      <Card className="space-y-4">
        <h2 className="font-serif text-xl font-semibold text-pine">关于与更新</h2>
        <p className="break-all">Learning Wiki · {b.version}</p>
        {remote && (
          <p className="text-ink-muted">更新只影响本机 Web 程序，远程 MCP 服务需单独更新。</p>
        )}
        <InsetPanel className="space-y-2" aria-live="polite">
          <strong className="text-pine">
            {reboot.isPending ? '正在重启，恢复后将自动刷新…' : titles[s.phase]}
          </strong>
          {latest && <p>最新稳定版 {latest}</p>}
          {s.phase === 'downloading' && (
            <progress
              aria-label="下载进度"
              className="w-full accent-pine"
              {...(s.total_bytes && s.total_bytes > 0
                ? { value: s.downloaded_bytes ?? 0, max: s.total_bytes }
                : {})}
            />
          )}
          {s.checked_at && (
            <p className="text-xs text-ink-muted">上次检查 {formatDateTime(s.checked_at)}</p>
          )}
          {s.disabled_reason && <p>{s.disabled_reason}</p>}
          {s.restart_required && (
            <p>
              已安装 {s.installed_version}。
              {s.can_restart
                ? '重启会短暂中断访问，也可以稍后手动重启。'
                : '请通过原服务管理方式重启。'}
              其他运行中的 MCP 进程也需单独重启。
            </p>
          )}
          {(error || s.error) && (
            <p role="alert" className="text-rust">
              {error ? getErrorMessage(error) : s.error}
            </p>
          )}
          <div className="flex flex-wrap gap-2 pt-1">
            {!s.restart_required && (
              <Button
                disabled={busy(s.phase) || update.isPending}
                onClick={() => update.mutate(undefined)}
              >
                检查更新
              </Button>
            )}
            {s.can_update && latest && (
              <Button variant="primary" onClick={() => setTarget(latest)}>
                立即更新
              </Button>
            )}
            {s.can_restart && s.installed_version && (
              <Button
                variant="primary"
                disabled={reboot.isPending}
                onClick={() => reboot.mutate(s.installed_version!)}
              >
                立即重启
              </Button>
            )}
            <Button asChild variant="ghost">
              <a
                href={repo + '/releases' + (latest ? '/tag/v' + latest : '')}
                target="_blank"
                rel="noreferrer"
              >
                查看更新日志 ↗
              </a>
            </Button>
          </div>
        </InsetPanel>
        <label className="flex items-center justify-between gap-3">
          <span>
            自动检查更新
            <span className="mt-1 block text-xs text-ink-muted">
              在此浏览器使用时每天检查一次，仅检查，不自动安装。
            </span>
          </span>
          <Switch
            checked={auto.enabled}
            onCheckedChange={(v) => {
              try {
                auto.set(v);
              } catch {
                setFeedback('浏览器无法保存偏好');
              }
            }}
          />
        </label>
      </Card>
      <Card className="space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="font-medium">构建信息</h3>
          <Button
            size="sm"
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(rows.map((r) => r.join(' ')).join('\n'));
                setFeedback('已复制版本信息');
              } catch {
                setFeedback('无法访问剪贴板，请手动复制');
              }
            }}
          >
            复制版本信息
          </Button>
        </div>
        <dl>
          {rows.map(([label, value]) => (
            <div key={label} className="flex justify-between gap-4 border-b border-line py-2">
              <dt className="shrink-0 text-ink-muted">{label}</dt>
              <dd className="break-all text-right">{value}</dd>
            </div>
          ))}
        </dl>
        <p role="status">{feedback}</p>
        <a href={repo} target="_blank" rel="noreferrer" className="text-pine underline">
          GitHub 仓库 ↗
        </a>
      </Card>
      <Dialog
        open={!!target}
        onOpenChange={(open) => {
          if (!open) setTarget('');
        }}
      >
        <DialogContent>
          <DialogTitle>安装 Learning Wiki {target}？</DialogTitle>
          <DialogDescription>
            将替换当前服务所在的程序文件。请先查看更新日志，确认已按要求备份数据库和配置。安装后可自行选择重启时间。
          </DialogDescription>
          <div className="mt-5 flex justify-end gap-2">
            <Button onClick={() => setTarget('')}>取消</Button>
            <Button
              variant="primary"
              disabled={update.isPending}
              onClick={() => {
                update.mutate(target);
                setTarget('');
              }}
            >
              确认安装
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
