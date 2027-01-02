import { Slot } from '@radix-ui/react-slot';
import { cva, type VariantProps } from 'class-variance-authority';
import type { ButtonHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 whitespace-nowrap font-medium transition-[color,background-color,border-color,box-shadow,transform] duration-200 ease-out cursor-pointer disabled:pointer-events-none disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-pine/40 focus-visible:ring-offset-2 focus-visible:ring-offset-paper',
  {
    variants: {
      variant: {
        primary:
          'rounded-[var(--radius-control)] bg-pine text-pine-foreground border border-pine shadow-sm hover:-translate-y-px hover:bg-pine-hover hover:shadow-md',
        leaf: 'rounded-[18px_18px_18px_6px] bg-pine text-pine-foreground border border-pine hover:bg-pine-hover',
        secondary:
          'rounded-[var(--radius-control)] bg-surface text-pine border border-sage/45 hover:-translate-y-px hover:bg-sage-tint hover:border-pine',
        outline:
          'rounded-[var(--radius-control)] bg-surface text-ink border border-line-strong hover:-translate-y-px hover:border-pine hover:text-pine',
        ghost: 'rounded-xl bg-transparent text-ink-muted hover:bg-surface hover:text-pine',
        danger:
          'rounded-full bg-rust-tint text-rust border border-rust/35 hover:bg-rust hover:text-pine-foreground',
      },
      size: {
        sm: 'h-8 px-3 text-xs',
        md: 'h-10 px-4 text-sm',
        lg: 'h-11 px-5 text-sm',
        icon: 'h-9 w-9 p-0 rounded-xl',
      },
    },
    defaultVariants: {
      variant: 'outline',
      size: 'md',
    },
  },
);

export interface ButtonProps
  extends ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> {
  /** 为 true 时将样式透传给子元素（如路由 Link）。 */
  asChild?: boolean;
}

/**
 * 通用按钮原语；非 `asChild` 模式下默认 `type="button"`，避免在表单内误提交。
 */
export function Button({ className, variant, size, asChild = false, type, ...props }: ButtonProps) {
  const Comp = asChild ? Slot : 'button';
  return (
    <Comp
      type={asChild ? type : (type ?? 'button')}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  );
}
