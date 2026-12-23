import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

/**
 * 合并条件类名并处理 Tailwind CSS 工具类冲突。
 *
 * @param inputs 任意数量的类名、条件表达式或类名数组
 * @returns 去重合并后的类名字符串
 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}
