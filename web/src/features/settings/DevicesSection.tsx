import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { Laptop, LogOut, Pencil, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, InsetPanel } from '@/components/ui/card';
import { ErrorNotice } from '@/components/ui/feedback';
import { Input } from '@/components/ui/input';
import { useLogoutMutation } from '@/features/auth/queries';
import { formatDateTime } from '@/lib/format';
import {
  authSessionsQueryOptions,
  useRenameAuthSessionMutation,
  useRevokeAuthSessionMutation,
  useRevokeOtherSessionsMutation,
} from './queries';

/**
 * 活跃登录设备管理：改名、移除单个设备、移除其他全部设备、退出当前登录。
 */
export function DevicesSection() {
  const navigate = useNavigate();
  const query = useQuery(authSessionsQueryOptions());
  const renameMutation = useRenameAuthSessionMutation();
  const revokeMutation = useRevokeAuthSessionMutation();
  const revokeOthersMutation = useRevokeOtherSessionsMutation();
  const logoutMutation = useLogoutMutation();

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState('');
  const [confirmKickOthers, setConfirmKickOthers] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);

  const items = query.data?.items ?? [];
  const otherCount = items.filter((item) => !item.current).length;

  const resetActionFeedback = () => {
    setFeedback(null);
    renameMutation.reset();
    revokeMutation.reset();
    revokeOthersMutation.reset();
    logoutMutation.reset();
  };

  const handleRenameSubmit = (id: string) => {
    const trimmed = editingName.trim();
    if (!trimmed) {
      return;
    }
    resetActionFeedback();
    renameMutation.mutate(
      { id, deviceName: trimmed },
      {
        onSuccess: () => {
          setEditingId(null);
          setFeedback('设备名称已更新');
        },
      },
    );
  };

  const handleRevoke = (id: string, isCurrent?: boolean) => {
    resetActionFeedback();
    revokeMutation.mutate(id, {
      onSuccess: () => {
        if (isCurrent) {
          void navigate({ to: '/login', replace: true });
          return;
        }
        setFeedback('已移除该登录设备');
      },
    });
  };

  const handleKickOthers = () => {
    resetActionFeedback();
    revokeOthersMutation.mutate(undefined, {
      onSuccess: (res) => {
        setConfirmKickOthers(false);
        setFeedback(`已移除其他 ${res.revoked} 台设备`);
      },
    });
  };

  const handleLogout = () => {
    resetActionFeedback();
    logoutMutation.mutate(undefined, {
      onSettled: () => {
        void navigate({ to: '/login', replace: true });
      },
    });
  };

  const activeError =
    renameMutation.error ??
    revokeMutation.error ??
    revokeOthersMutation.error ??
    logoutMutation.error ??
    query.error;

  return (
    <div className="space-y-4">
      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-serif text-lg font-semibold text-pine">已登录设备</h2>
            <p className="mt-0.5 text-xs text-ink-muted">
              可随时修改设备备注或移除不再使用的登录会话
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {otherCount > 0 ? (
              confirmKickOthers ? (
                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    variant="danger"
                    size="sm"
                    onClick={handleKickOthers}
                    disabled={revokeOthersMutation.isPending}
                  >
                    确认移除 {otherCount} 台
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => setConfirmKickOthers(false)}
                  >
                    取消
                  </Button>
                </div>
              ) : (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setConfirmKickOthers(true)}
                >
                  移除其他所有设备
                </Button>
              )
            ) : null}
            <Button
              type="button"
              variant="danger"
              size="sm"
              onClick={handleLogout}
              disabled={logoutMutation.isPending}
            >
              <LogOut className="h-3.5 w-3.5" />
              退出当前登录
            </Button>
          </div>
        </div>

        {activeError ? (
          <ErrorNotice message={getErrorMessage(activeError, '设备操作失败')} variant="inline" />
        ) : null}

        {feedback ? (
          <div
            role="status"
            className="rounded-xl border border-sage/30 bg-sage-tint px-3.5 py-2 text-xs text-pine"
          >
            {feedback}
          </div>
        ) : null}

        {query.isLoading ? (
          <div className="space-y-2.5">
            <div className="h-24 animate-pulse rounded-2xl bg-paper" />
            <div className="h-24 animate-pulse rounded-2xl bg-paper" />
          </div>
        ) : items.length === 0 ? (
          <p className="py-6 text-center text-sm text-ink-muted">暂无活跃登录设备</p>
        ) : (
          <div className="space-y-3">
            {items.map((session) => {
              const isEditing = editingId === session.id;
              return (
                <InsetPanel key={session.id} className="space-y-2.5">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-1 items-center gap-2">
                      <Laptop className="h-4 w-4 shrink-0 text-pine" />
                      {isEditing ? (
                        <div className="flex flex-1 flex-wrap items-center gap-2">
                          <Input
                            aria-label="设备名称"
                            value={editingName}
                            maxLength={64}
                            onChange={(e) => setEditingName(e.target.value)}
                            className="h-8 max-w-xs bg-surface text-sm"
                            autoFocus
                          />
                          <Button
                            type="button"
                            variant="primary"
                            size="sm"
                            onClick={() => handleRenameSubmit(session.id)}
                            disabled={renameMutation.isPending || !editingName.trim()}
                          >
                            保存
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => setEditingId(null)}
                          >
                            取消
                          </Button>
                        </div>
                      ) : (
                        <>
                          <span className="truncate font-medium text-ink">
                            {session.device_name}
                          </span>
                          {session.current ? <Badge variant="sage">当前设备</Badge> : null}
                        </>
                      )}
                    </div>

                    {!isEditing ? (
                      <div className="flex shrink-0 items-center gap-1.5">
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setEditingId(session.id);
                            setEditingName(session.device_name);
                          }}
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          改名
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          className="hover:bg-rust-tint hover:text-rust"
                          onClick={() => handleRevoke(session.id, session.current)}
                          disabled={revokeMutation.isPending}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          {session.current ? '退出' : '移除'}
                        </Button>
                      </div>
                    ) : null}
                  </div>

                  <div className="grid gap-1 text-xs text-ink-muted sm:grid-cols-2">
                    <div>
                      最近活跃：
                      <span className="font-mono">{formatDateTime(session.last_seen_at)}</span>
                    </div>
                    <div>
                      过期时间：
                      <span className="font-mono">{formatDateTime(session.expires_at)}</span>
                    </div>
                    <div>
                      最近 IP：<span className="font-mono">{session.last_ip}</span>
                      {session.created_ip !== session.last_ip ? (
                        <span className="ml-1.5 font-mono">（首次 {session.created_ip}）</span>
                      ) : null}
                    </div>
                    <div>
                      会话编号：<span className="font-mono">{session.id}</span>
                    </div>
                  </div>

                  {session.user_agent ? (
                    <div className="truncate font-mono text-[11px] text-ink-muted/85">
                      浏览器标识：{session.user_agent}
                    </div>
                  ) : null}
                </InsetPanel>
              );
            })}
          </div>
        )}
      </Card>
    </div>
  );
}
