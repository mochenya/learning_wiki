import type { components } from '@/api/schema';

type ExpressionKind = components['schemas']['Expression']['kind'];
type DoubtStatus = components['schemas']['Doubt']['status'];
type ConceptLevel = components['schemas']['ConceptSummary']['level'];
type AuthEventType = components['schemas']['AuthEvent']['event'];
type AccessActor = components['schemas']['AccessLog']['actor'];

const EXPRESSION_KIND_LABELS: Record<ExpressionKind, string> = {
  self_report: '自述',
  restatement: '复述',
  reasoning: '推理',
  prediction: '预测',
  challenge: '质疑',
  application: '应用',
  revision: '修正',
};

const DOUBT_STATUS_LABELS: Record<DoubtStatus, string> = {
  unresolved: '未解决',
  partial: '部分解决',
  resolved: '已解决',
  unknown: '待确认',
};

const CONCEPT_LEVEL_LABELS: Record<ConceptLevel, string> = {
  domain: '领域',
  topic: '专题',
};

const AUTH_EVENT_LABELS: Record<AuthEventType, string> = {
  login_ok: '登录成功',
  login_fail: '登录失败',
  logout: '退出登录',
  kick: '移除设备',
  settings_updated: '修改设置',
};

const ACTOR_LABELS: Record<AccessActor, string> = {
  anonymous: '访客',
  admin: '管理员',
};

/**
 * 将表达行为类型映射为中文标签。
 */
export function formatExpressionKind(kind: ExpressionKind): string {
  return EXPRESSION_KIND_LABELS[kind] ?? kind;
}

/**
 * 将疑惑状态映射为中文标签。
 */
export function formatDoubtStatus(status: DoubtStatus): string {
  return DOUBT_STATUS_LABELS[status] ?? status;
}

/**
 * 将概念层级映射为中文标签。
 */
export function formatConceptLevel(level: ConceptLevel): string {
  return CONCEPT_LEVEL_LABELS[level] ?? level;
}

/**
 * 将安全事件类型映射为中文标签。
 */
export function formatAuthEvent(event: AuthEventType): string {
  return AUTH_EVENT_LABELS[event] ?? event;
}

/**
 * 将访问者身份映射为中文标签。
 */
export function formatActor(actor: AccessActor): string {
  return ACTOR_LABELS[actor] ?? actor;
}

/**
 * 将 RFC3339 时间格式化为易读的本地日期时间字符串。
 *
 * @param iso RFC3339 时间字符串
 * @returns 本地化时间文本；无效或空值返回占位符
 */
export function formatDateTime(iso?: string): string {
  if (!iso) {
    return '时间未知';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date);
}

/**
 * 将 RFC3339 时间格式化为简短日期（月-日 时:分）。
 */
export function formatShortDateTime(iso?: string): string {
  if (!iso) {
    return '';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return new Intl.DateTimeFormat('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date);
}
