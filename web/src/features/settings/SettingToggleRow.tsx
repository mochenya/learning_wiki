import { Switch } from '@/components/ui/switch';

/** 设置页开关行属性。 */
export interface SettingToggleRowProps {
  title: string;
  description: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
}

/**
 * 通用设置开关行，左侧展示标题与说明，右侧对齐无障碍开关。
 */
export function SettingToggleRow({
  title,
  description,
  checked,
  onCheckedChange,
}: SettingToggleRowProps) {
  return (
    <div className="flex items-center justify-between gap-4 py-4 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <div className="text-sm font-medium text-ink">{title}</div>
        <div className="mt-0.5 text-xs leading-relaxed text-ink-muted">{description}</div>
      </div>
      <Switch checked={checked} onCheckedChange={onCheckedChange} aria-label={title} />
    </div>
  );
}
