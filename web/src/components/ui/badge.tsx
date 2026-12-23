import { cva, type VariantProps } from 'class-variance-authority';
import type { HTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

const badgeVariants = cva(
  'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium whitespace-nowrap',
  {
    variants: {
      variant: {
        pine: 'border-pine bg-pine text-pine-foreground',
        sage: 'border-sage/30 bg-sage-tint text-pine',
        brass: 'border-brass/40 bg-brass-tint text-brass-ink',
        rust: 'border-rust/30 bg-rust-tint text-rust',
        neutral: 'border-line bg-paper text-ink-muted',
      },
    },
    defaultVariants: {
      variant: 'neutral',
    },
  },
);

export interface BadgeProps
  extends HTMLAttributes<HTMLSpanElement>, VariantProps<typeof badgeVariants> {}

/**
 * 轻量状态与分类标签。
 */
export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
