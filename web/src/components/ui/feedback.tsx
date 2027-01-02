import { cn } from '@/lib/cn';
import { Button } from './button';

/** ErrorNotice 组件属性。 */
export interface ErrorNoticeProps {
  message: string;
  variant?: 'card' | 'inline';
  className?: string;
}

/** 统一错误提示容器，始终携带 `role="alert"`。 */
export function ErrorNotice({ message, variant = 'card', className }: ErrorNoticeProps) {
  return (
    <div
      role="alert"
      className={cn(
        variant === 'card'
          ? 'rounded-[var(--radius-card)] border border-rust/30 bg-rust-tint p-5 text-sm text-rust'
          : 'rounded-xl border border-rust/30 bg-rust-tint px-3.5 py-2.5 text-xs leading-relaxed text-rust',
        className,
      )}
    >
      {message}
    </div>
  );
}

/** LoadMoreButton 组件属性。 */
export interface LoadMoreButtonProps {
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  onLoadMore: () => void;
}

/** 列表底部的游标分页加载更多按钮；无下一页时不渲染。 */
export function LoadMoreButton({
  hasNextPage,
  isFetchingNextPage,
  onLoadMore,
}: LoadMoreButtonProps) {
  if (!hasNextPage) {
    return null;
  }
  return (
    <div className="flex justify-center pt-2">
      <Button type="button" variant="outline" onClick={onLoadMore} disabled={isFetchingNextPage}>
        {isFetchingNextPage ? '加载中...' : '加载更多'}
      </Button>
    </div>
  );
}
