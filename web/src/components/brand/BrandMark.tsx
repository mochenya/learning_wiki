import { cn } from '@/lib/cn';

export interface BrandMarkProps {
  /** 站点标题，默认显示 Learning Wiki。 */
  title?: string;
  /** 展示尺寸：cover 用于登录封面，sidebar 用于侧边栏，compact 用于折叠后的窄侧栏。 */
  variant?: 'cover' | 'sidebar' | 'compact';
  className?: string;
}

const TWO_WORD_LATIN_RE = /^([A-Za-z0-9-]+)\s+([A-Za-z0-9-]+)$/;

/**
 * 站点品牌标识占位组件。
 * 采用高对比度时尚杂志风衬线排印（Cormorant Garamond 本地打包），后续确定正式 Logo 时仅需替换此组件。
 */
export function BrandMark({
  title = 'Learning Wiki',
  variant = 'sidebar',
  className,
}: BrandMarkProps) {
  const cleanTitle = title.trim() || 'Learning Wiki';

  if (variant === 'compact') {
    const initial = cleanTitle.slice(0, 1).toUpperCase() || 'L';
    return (
      <span
        className={cn(
          'inline-flex h-9 w-9 items-center justify-center rounded-xl bg-pine font-serif text-xl font-normal italic text-pine-foreground select-none',
          className,
        )}
        aria-label={cleanTitle}
      >
        {initial}
      </span>
    );
  }

  const twoWordMatch = TWO_WORD_LATIN_RE.exec(cleanTitle);

  if (variant === 'cover') {
    if (twoWordMatch) {
      const [, firstWord, secondWord] = twoWordMatch;
      return (
        <div
          className={cn('font-serif font-normal text-pine select-none', className)}
          aria-label={cleanTitle}
        >
          <span className="block text-[3.4rem] leading-[0.92] tracking-[-0.025em] sm:text-[4.15rem]">
            {firstWord}
          </span>
          <span className="mt-1 flex items-center gap-3.5 text-[3.4rem] leading-[0.94] tracking-[-0.015em] italic sm:text-[4.15rem]">
            <span
              className="inline-block h-px w-9 shrink-0 bg-brass/75 sm:w-11"
              aria-hidden="true"
            />
            <span>{secondWord}</span>
          </span>
        </div>
      );
    }

    return (
      <span
        className={cn(
          'block font-serif text-[3rem] font-normal leading-[1.06] tracking-[-0.02em] text-pine select-none sm:text-[3.6rem]',
          className,
        )}
      >
        {cleanTitle}
      </span>
    );
  }

  if (twoWordMatch) {
    const [, firstWord, secondWord] = twoWordMatch;
    return (
      <span
        className={cn(
          'block truncate font-serif text-[1.6rem] leading-none tracking-[-0.015em] text-pine select-none',
          className,
        )}
        aria-label={cleanTitle}
      >
        <span className="font-medium">{firstWord}</span>{' '}
        <span className="font-normal italic">{secondWord}</span>
      </span>
    );
  }

  return (
    <span
      className={cn(
        'block truncate font-serif text-[1.45rem] font-medium leading-tight tracking-[-0.01em] text-pine select-none',
        className,
      )}
    >
      {cleanTitle}
    </span>
  );
}
