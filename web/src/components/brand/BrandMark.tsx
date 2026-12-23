import { cn } from '@/lib/cn';

export interface BrandMarkProps {
  /** 站点标题，默认显示 Learning Wiki。 */
  title?: string;
  /** 展示尺寸：cover 用于登录封面，sidebar 用于侧边栏，compact 用于折叠后的窄侧栏。 */
  variant?: 'cover' | 'sidebar' | 'compact';
  className?: string;
}

/**
 * 站点品牌标识占位组件。
 * 后续确定正式 Logo 图形或字体方案时，仅需替换此组件即可全站同步更新。
 */
export function BrandMark({
  title = 'Learning Wiki',
  variant = 'sidebar',
  className,
}: BrandMarkProps) {
  if (variant === 'compact') {
    const initial = title.trim().slice(0, 1).toUpperCase() || 'L';
    return (
      <span
        className={cn(
          'inline-flex h-9 w-9 items-center justify-center rounded-xl bg-pine font-serif text-lg font-semibold italic text-pine-foreground select-none',
          className,
        )}
        aria-label={title}
      >
        {initial}
      </span>
    );
  }

  return (
    <span
      className={cn(
        'block font-serif font-semibold italic tracking-tight text-pine select-none',
        variant === 'cover'
          ? 'text-4xl leading-[1.1] sm:text-[2.65rem]'
          : 'truncate text-[1.35rem] leading-tight',
        className,
      )}
    >
      {title}
    </span>
  );
}
