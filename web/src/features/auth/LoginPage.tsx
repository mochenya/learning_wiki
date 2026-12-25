import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { ChevronDown, Eye, EyeOff } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { getErrorMessage } from '@/api/problem';
import loginPlateImg from '@/assets/login-plate.webp';
import { BrandMark } from '@/components/brand/BrandMark';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { metaQueryOptions, useLoginMutation } from './queries';

/**
 * 全屏双栏艺术封面登录页。
 * 左侧为主视觉大幅插画画布，右侧为统一完整的品牌标识与登录交互区。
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
    <div className="grid min-h-full w-full grid-cols-1 bg-paper lg:grid-cols-[minmax(0,1.9fr)_minmax(390px,460px)]">
      {/* 区域一：左侧大幅艺术插画画布 */}
      <section
        aria-label="封面插画"
        className="bg-archival-dots relative flex min-h-[380px] items-center justify-center overflow-hidden p-4 sm:p-6 lg:min-h-full lg:p-8"
      >
        <div className="relative flex h-full w-full items-center justify-center rounded-[28px] border border-brass/35 p-1.5">
          <div className="relative flex h-full w-full items-center justify-center overflow-hidden rounded-[22px] border border-brass/20 bg-paper/40 px-6 py-6 sm:px-10 sm:py-8">
            <svg
              aria-hidden="true"
              viewBox="0 0 900 760"
              preserveAspectRatio="xMidYMid slice"
              className="pointer-events-none absolute inset-0 h-full w-full opacity-35"
            >
              <g fill="none" stroke="var(--color-brass)">
                <circle cx="450" cy="380" r="290" strokeWidth="0.8" strokeDasharray="3 8" />
                <circle cx="450" cy="380" r="365" strokeWidth="0.6" />
                <line
                  x1="60"
                  y1="380"
                  x2="840"
                  y2="380"
                  strokeWidth="0.55"
                  strokeDasharray="2 10"
                />
                <line
                  x1="450"
                  y1="40"
                  x2="450"
                  y2="720"
                  strokeWidth="0.55"
                  strokeDasharray="2 10"
                />
              </g>
            </svg>

            <img
              src={loginPlateImg}
              alt="知识库封面插画"
              className="relative z-10 block h-auto max-h-[48vh] w-auto max-w-[92%] object-contain mix-blend-multiply select-none lg:max-h-[84vh]"
            />
          </div>
        </div>
      </section>

      {/* 区域二：右侧完整统一的登录与访问控制栏 */}
      <aside className="flex flex-col justify-between border-t border-line bg-surface px-8 py-10 sm:px-12 lg:border-l lg:border-t-0 lg:px-12 lg:py-12">
        <div className="flex flex-1 flex-col justify-center gap-8">
          <div className="space-y-3.5">
            <BrandMark title={siteTitle} variant="cover" />
            {siteSubtitle ? (
              <p className="text-sm leading-relaxed text-ink-muted">{siteSubtitle}</p>
            ) : null}
          </div>

          <div className="h-px bg-gradient-to-r from-brass/50 via-brass/20 to-transparent" />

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
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 cursor-pointer rounded-lg p-1.5 text-ink-muted transition-colors hover:text-pine"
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
                  当前服务未配置静态访问密钥。如为本机启动，请使用终端输出的登录链接直接进入。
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

        <div className="pt-8 text-xs text-ink-muted">
          <span className="inline-flex items-center gap-2">
            <span
              className={
                meta?.allow_anonymous
                  ? 'inline-block h-2 w-2 rounded-full bg-sage'
                  : 'inline-block h-2 w-2 rounded-full bg-pine'
              }
            />
            {meta?.allow_anonymous ? '已开放只读浏览' : '私有知识库'}
          </span>
        </div>
      </aside>
    </div>
  );
}
