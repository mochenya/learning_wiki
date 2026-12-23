import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { cn } from '@/lib/cn';

export interface MarkdownContentProps {
  /** 待渲染的 Markdown 文本；默认不解析原始 HTML 以防范 XSS。 */
  content: string;
  className?: string;
}

/**
 * 安全的 Markdown 正文渲染器，支持 GFM 表格与列表。
 */
export function MarkdownContent({ content, className }: MarkdownContentProps) {
  return (
    <div className={cn('wiki-prose', className)}>
      <ReactMarkdown remarkPlugins={[remarkGfm]}>{content}</ReactMarkdown>
    </div>
  );
}
