import type { components } from '@/api/schema';

type ExpressionKind = components['schemas']['Expression']['kind'];
type DoubtStatus = components['schemas']['Doubt']['status'];
type ConceptLevel = components['schemas']['ConceptSummary']['level'];
type AuthEventType = components['schemas']['AuthEvent']['event'];
type AccessActor = components['schemas']['AccessLog']['actor'];
type MCPCallStatus = components['schemas']['MCPCallLog']['status'];

const EXPRESSION_KIND_LABELS: Record<ExpressionKind, string> = {
  self_report: '自述',
  restatement: '复述',
  reasoning: '推理',
  prediction: '预测',
  challenge: '质疑',
  application: '应用',
  revision: '修正',
};

const CONCEPT_LEVEL_LABELS: Record<ConceptLevel, string> = {
  domain: '领域',
  topic: '专题',
};

/** 疑惑状态的展示文案、徽章变体与左侧标识色真源。 */
export const DOUBT_STATUS_META: Record<
  DoubtStatus,
  { label: string; badgeVariant: 'rust' | 'brass' | 'sage' | 'neutral'; borderClass: string }
> = {
  unresolved: { label: '未解决', badgeVariant: 'rust', borderClass: 'border-l-rust' },
  partial: { label: '部分解决', badgeVariant: 'brass', borderClass: 'border-l-brass' },
  resolved: { label: '已解决', badgeVariant: 'sage', borderClass: 'border-l-sage' },
  unknown: { label: '待确认', badgeVariant: 'neutral', borderClass: 'border-l-line-strong' },
};

/** 安全审计事件的中文展示文案真源。 */
export const AUTH_EVENT_LABELS: Record<AuthEventType, string> = {
  login_ok: '登录成功',
  login_fail: '登录失败',
  logout: '退出登录',
  kick: '移除设备',
  settings_updated: '修改设置',
};

/** 访问日志身份类型的中文展示文案真源。 */
export const ACTOR_LABELS: Record<AccessActor, string> = {
  anonymous: '访客',
  admin: '管理员',
};

/** MCP 调用结果状态的中文展示文案真源。 */
export const MCP_CALL_STATUS_LABELS: Record<MCPCallStatus, string> = {
  success: '成功',
  business_error: '业务错误',
  internal_error: '内部错误',
};

const DATE_TIME_FORMATTER = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
});

const SHORT_DATE_TIME_FORMATTER = new Intl.DateTimeFormat('zh-CN', {
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
});

/** 格式化表达行为类型的中文标签。 */
export function formatExpressionKind(kind: ExpressionKind): string {
  return EXPRESSION_KIND_LABELS[kind] ?? kind;
}

/** 格式化疑惑状态的中文标签。 */
export function formatDoubtStatus(status: DoubtStatus): string {
  return DOUBT_STATUS_META[status]?.label ?? status;
}

/** 格式化概念层级的中文标签。 */
export function formatConceptLevel(level: ConceptLevel): string {
  return CONCEPT_LEVEL_LABELS[level] ?? level;
}

/** 格式化安全审计事件类型的中文标签。 */
export function formatAuthEvent(event: AuthEventType): string {
  return AUTH_EVENT_LABELS[event] ?? event;
}

/** 格式化访问者身份的中文标签。 */
export function formatActor(actor: AccessActor): string {
  return ACTOR_LABELS[actor] ?? actor;
}

/** 格式化 MCP 调用结果状态的中文标签。 */
export function formatMCPCallStatus(status: MCPCallStatus): string {
  return MCP_CALL_STATUS_LABELS[status] ?? status;
}

/** 格式化完整本地日期时间；空值返回占位文案，无法解析时原样返回。 */
export function formatDateTime(iso?: string): string {
  if (!iso) {
    return '时间未知';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return DATE_TIME_FORMATTER.format(date);
}

/** 格式化简短本地日期时间（月-日 时:分）；空值返回空串，无法解析时原样返回。 */
export function formatShortDateTime(iso?: string): string {
  if (!iso) {
    return '';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return SHORT_DATE_TIME_FORMATTER.format(date);
}
