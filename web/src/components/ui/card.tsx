import type { HTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

/**
 * 暖象牙纸面圆角卡片容器。
 */
export function Card({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn('rounded-[var(--radius-card)] border border-line/90 bg-surface p-5', className)}
      {...props}
    />
  );
}

/**
 * 卡片内的次级分组面板。
 */
export function InsetPanel({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'rounded-[var(--radius-panel)] border border-line/80 bg-paper/70 px-4 py-3.5',
        className,
      )}
      {...props}
    />
  );
}
