import { useMutation, useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Button } from '@/components/ui/button';
import { Card, InsetPanel } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { ErrorNotice } from '@/components/ui/feedback';
import { Switch } from '@/components/ui/switch';
import { formatDateTime } from '@/lib/format';
import {
  isUpdateBusy,
  restartService,
  systemInfoQueryOptions,
  updateStatusQueryOptions,
  useAutoCheck,
  useCheckUpdateMutation,
  useInstallUpdateMutation,
} from './queries';

const UPDATE_PHASE_TITLES = {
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

const REPO_URL = 'https://github.com/mochenya/learning_wiki';
const COPY_FEEDBACK_MS = 2000;

function getBuildTypeLabel(development: boolean, version: string): string {
  if (development) {
    return '开发版';
  }
  return version.includes('-rc.') ? '候选版' : '正式版';
}

/** 展示提供当前页面的 Web 服务信息，远程数据源不受更新影响。 */
export function SystemSection({ remote }: { remote: boolean }) {
  const infoQuery = useQuery(systemInfoQueryOptions());
  const statusQuery = useQuery(updateStatusQueryOptions());
  const checkUpdateMutation = useCheckUpdateMutation();
  const installUpdateMutation = useInstallUpdateMutation();
  const restartMutation = useMutation({ mutationFn: restartService });
  const autoCheck = useAutoCheck(true);

  const [targetVersion, setTargetVersion] = useState('');
  const [autoCheckError, setAutoCheckError] = useState('');
  const [copyFeedback, setCopyFeedback] = useState('');
  const copyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  if (infoQuery.error || statusQuery.error) {
    return (
      <ErrorNotice
        message={getErrorMessage(infoQuery.error ?? statusQuery.error, '读取版本信息失败')}
        variant="card"
      />
    );
  }

  const buildInfo = infoQuery.data;
  const updateStatus = statusQuery.data;
  if (!buildInfo || !updateStatus) {
    return <Card className="text-sm text-ink-muted">正在读取版本信息…</Card>;
  }

  const rows: readonly [string, string][] = [
    ['运行版本', buildInfo.version],
    ['构建类型', getBuildTypeLabel(updateStatus.development, buildInfo.version)],
    ['Git 提交', buildInfo.commit],
    ['构建时间', buildInfo.build_time ? formatDateTime(buildInfo.build_time) : '未知'],
    ['Go 版本', buildInfo.go_version],
    ['运行平台', `${buildInfo.os} / ${buildInfo.arch}`],
  ];

  const actionError =
    checkUpdateMutation.error ?? installUpdateMutation.error ?? restartMutation.error;
  const updateErrorMessage = actionError ? getErrorMessage(actionError) : updateStatus.error;
  const latestVersion = updateStatus.latest_version;
  const installedVersion = updateStatus.installed_version;

  async function copyBuildInfo() {
    if (copyTimerRef.current !== null) {
      window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = null;
    }
    try {
      await navigator.clipboard.writeText(
        rows.map(([label, value]) => `${label} ${value}`).join('\n'),
      );
      setCopyFeedback('已复制版本信息');
    } catch {
      setCopyFeedback('无法访问剪贴板，请手动复制');
    }
    copyTimerRef.current = window.setTimeout(() => {
      setCopyFeedback('');
      copyTimerRef.current = null;
    }, COPY_FEEDBACK_MS);
  }

  return (
    <div className="space-y-4 text-sm text-ink">
      <Card className="space-y-4">
        <h2 className="font-serif text-xl font-semibold text-pine">关于与更新</h2>
        <p className="break-all">Learning Wiki · {buildInfo.version}</p>
        {remote ? (
          <p className="text-ink-muted">更新只影响本机 Web 程序，远程 MCP 服务需单独更新。</p>
        ) : null}
        <InsetPanel className="space-y-2" aria-live="polite">
          <strong className="text-pine">
            {restartMutation.isPending
              ? '正在重启，恢复后将自动刷新…'
              : UPDATE_PHASE_TITLES[updateStatus.phase]}
          </strong>
          {latestVersion ? <p>最新稳定版 {latestVersion}</p> : null}
          {updateStatus.phase === 'downloading' ? (
            <progress
              aria-label="下载进度"
              className="w-full accent-pine"
              {...(updateStatus.total_bytes && updateStatus.total_bytes > 0
                ? { value: updateStatus.downloaded_bytes ?? 0, max: updateStatus.total_bytes }
                : {})}
            />
          ) : null}
          {updateStatus.checked_at ? (
            <p className="text-xs text-ink-muted">
              上次检查 {formatDateTime(updateStatus.checked_at)}
            </p>
          ) : null}
          {updateStatus.disabled_reason ? <p>{updateStatus.disabled_reason}</p> : null}
          {updateStatus.restart_required ? (
            <p>
              已安装 {installedVersion}。
              {updateStatus.can_restart
                ? '重启会短暂中断访问，也可以稍后手动重启。'
                : '请通过原服务管理方式重启。'}
              其他运行中的 MCP 进程也需单独重启。
            </p>
          ) : null}
          {updateErrorMessage ? (
            <ErrorNotice message={updateErrorMessage} variant="inline" />
          ) : null}
          <div className="flex flex-wrap gap-2 pt-1">
            {!updateStatus.restart_required ? (
              <Button
                type="button"
                disabled={
                  isUpdateBusy(updateStatus.phase) ||
                  checkUpdateMutation.isPending ||
                  installUpdateMutation.isPending
                }
                onClick={() => checkUpdateMutation.mutate()}
              >
                检查更新
              </Button>
            ) : null}
            {updateStatus.can_update && latestVersion ? (
              <Button
                type="button"
                variant="primary"
                onClick={() => setTargetVersion(latestVersion)}
              >
                立即更新
              </Button>
            ) : null}
            {updateStatus.can_restart && installedVersion ? (
              <Button
                type="button"
                variant="primary"
                disabled={restartMutation.isPending}
                onClick={() => restartMutation.mutate(installedVersion)}
              >
                立即重启
              </Button>
            ) : null}
            <Button asChild variant="ghost">
              <a
                href={`${REPO_URL}/releases${latestVersion ? `/tag/v${latestVersion}` : ''}`}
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
            checked={autoCheck.enabled}
            onCheckedChange={(checked) => {
              setAutoCheckError('');
              try {
                autoCheck.set(checked);
              } catch {
                setAutoCheckError('浏览器无法保存偏好');
              }
            }}
          />
        </label>
        {autoCheckError ? <ErrorNotice message={autoCheckError} variant="inline" /> : null}
      </Card>

      <Card className="space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="font-medium">构建信息</h3>
          <Button type="button" size="sm" onClick={() => void copyBuildInfo()}>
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
        {copyFeedback ? (
          <p role="status" className="text-xs text-ink-muted">
            {copyFeedback}
          </p>
        ) : null}
        <a href={REPO_URL} target="_blank" rel="noreferrer" className="text-pine underline">
          GitHub 仓库 ↗
        </a>
      </Card>

      <Dialog
        open={Boolean(targetVersion)}
        onOpenChange={(open) => {
          if (!open) {
            setTargetVersion('');
          }
        }}
      >
        <DialogContent>
          <DialogTitle>安装 Learning Wiki {targetVersion}？</DialogTitle>
          <DialogDescription>
            将替换当前服务所在的程序文件。请先查看更新日志，确认已按要求备份数据库和配置。安装后可自行选择重启时间。
          </DialogDescription>
          <div className="mt-5 flex justify-end gap-2">
            <Button type="button" onClick={() => setTargetVersion('')}>
              取消
            </Button>
            <Button
              type="button"
              variant="primary"
              disabled={installUpdateMutation.isPending}
              onClick={() => {
                if (!targetVersion) {
                  return;
                }
                installUpdateMutation.mutate(targetVersion);
                setTargetVersion('');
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
