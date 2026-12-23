import { useNavigate } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { ChevronDown, Eye, EyeOff } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import loginPlateImg from '@/assets/login-plate.webp';
import { getErrorMessage } from '@/api/problem';
import { BrandMark } from '@/components/brand/BrandMark';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { metaQueryOptions, useLoginMutation } from './queries';

/**
 * 图版封面登录页。
 * 左侧呈现复古博物科研插画，右侧提供密钥登录与按需显示的只读浏览入口。
 */
export function LoginPage() {
  const navigate = useNavigate();
  const { data: meta, isLoading } = useQuery(metaQueryOptions());
  const loginMutation = useLoginMutation();

  const [token, setToken] = useState('');
  const [deviceName, setDeviceName] = useState('');
  const [showToken, setShowToken] = useState(false);

  // 已登录用户访问登录页时直接回到知识图谱
  useEffect(() => {
    if (meta?.authenticated) {
      void navigate({ to: '/', replace: true });
    }
  }, [meta?.authenticated, navigate]);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmedToken = token.trim();
    if (!trimmedToken) {
      return;
    }
    const payload = deviceName.trim()
      ? { token: trimmedToken, device_name: deviceName.trim() }
      : { token: trimmedToken };
    try {
      await loginMutation.mutateAsync(payload);
      await navigate({ to: '/', replace: true });
    } catch {
      // 错误状态由 loginMutation.error 展示
    }
  };

  const siteTitle = meta?.site_title?.trim() || 'Learning Wiki';
  const siteSubtitle = meta?.site_subtitle?.trim() || '';

  return (
    <div className="bg-archival-dots flex min-h-full items-center justify-center px-4 py-8 sm:px-6 lg:px-8">
      <div className="grid w-full max-w-[920px] overflow-hidden rounded-[var(--radius-plate)] border border-line-strong bg-surface shadow-[0_20px_50px_rgba(32,39,34,0.08)] md:grid-cols-[1.04fr_0.96fr]">
        {/* 左侧插画图版 */}
        <div className="flex flex-col border-b border-line bg-paper p-5 md:border-r md:border-b-0 md:p-6">
          <div className="flex flex-1 flex-col rounded-[20px] border border-brass/40 p-1">
            <div className="flex flex-1 flex-col items-center justify-center rounded-[16px] border border-brass/25 px-4 py-6">
              <img
                src={loginPlateImg}
                alt="知识库封面插画"
                className="block h-auto w-full max-w-[320px] brightness-[1.06] contrast-[1.05] mix-blend-multiply select-none"
              />
            </div>
          </div>
        </div>

        {/* 右侧登录表单 */}
        <div className="flex flex-col justify-center gap-6 px-7 py-9 sm:px-10 sm:py-11">
          <div className="space-y-2.5">
            <BrandMark title={siteTitle} variant="cover" />
            {siteSubtitle ? (
              <p className="text-sm leading-relaxed text-ink-muted">{siteSubtitle}</p>
            ) : null}
          </div>

          <div className="h-px bg-gradient-to-r from-brass/45 to-transparent" />

          {isLoading ? (
            <div className="space-y-3 py-4">
              <div className="h-10 animate-pulse rounded-[var(--radius-control)] bg-paper" />
              <div className="h-11 animate-pulse rounded-full bg-paper" />
            </div>
          ) : (
            <div className="space-y-4">
              {meta?.can_login ? (
                <form onSubmit={handleSubmit} className="space-y-4">
                  <div className="space-y-1.5">
                    <label htmlFor="lw-token" className="block text-sm font-medium text-ink">
                      访问密钥
                    </label>
                    <div className="relative">
                      <Input
                        id="lw-token"
                        type={showToken ? 'text' : 'password'}
                        autoComplete="current-password"
                        placeholder="请输入访问密钥"
                        value={token}
                        onChange={(e) => setToken(e.target.value)}
                        className="pr-10"
                        required
                      />
                      <button
                        type="button"
                        onClick={() => setShowToken((prev) => !prev)}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-ink-muted transition-colors hover:text-pine cursor-pointer"
                        aria-label={showToken ? '隐藏密钥' : '显示密钥'}
                      >
                        {showToken ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                      </button>
                    </div>
                  </div>

                  <details className="group rounded-[var(--radius-control)] border border-dashed border-line bg-paper/60 px-3.5 py-2.5">
                    <summary className="flex cursor-pointer list-none items-center justify-between text-xs font-medium text-ink-muted select-none group-open:mb-2.5 group-open:text-pine">
                      <span>设备名称（可选）</span>
                      <ChevronDown className="h-3.5 w-3.5 transition-transform group-open:rotate-180" />
                    </summary>
                    <Input
                      type="text"
                      maxLength={64}
                      placeholder="例如：主力笔记本，留空则自动识别"
                      value={deviceName}
                      onChange={(e) => setDeviceName(e.target.value)}
                    />
                  </details>

                  {loginMutation.error ? (
                    <div
                      role="alert"
                      className="rounded-xl border border-rust/30 bg-rust-tint px-3.5 py-2.5 text-xs leading-relaxed text-rust"
                    >
                      {getErrorMessage(loginMutation.error, '登录失败，请检查访问密钥')}
                    </div>
                  ) : null}

                  <Button
                    type="submit"
                    variant="leaf"
                    size="lg"
                    className="w-full"
                    disabled={loginMutation.isPending || !token.trim()}
                  >
                    {loginMutation.isPending ? '正在登录...' : '登录'}
                  </Button>
                </form>
              ) : (
                <div className="rounded-2xl border border-line bg-paper px-4 py-3.5 text-sm leading-relaxed text-ink-muted">
                  当前服务未配置静态访问密钥，暂时无法通过密钥登录。
                </div>
              )}

              {meta?.allow_anonymous ? (
                <>
                  <div className="flex items-center gap-3 text-xs text-ink-muted">
                    <span className="h-px flex-1 bg-line" />
                    <span>或</span>
                    <span className="h-px flex-1 bg-line" />
                  </div>
                  <Button
                    type="button"
                    variant="secondary"
                    size="lg"
                    className="w-full"
                    onClick={() => void navigate({ to: '/' })}
                  >
                    以只读模式浏览
                  </Button>
                </>
              ) : null}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
