import { omitUndefined } from '@/lib/omitUndefined';
import type { LocalConfigModel } from './queries';

/** 静态访问凭据来源：环境变量名或密钥文件路径二选一。 */
export type LocalAuthSource = 'env' | 'file';

/** 本机配置文件表单的本地可编辑草稿。 */
export interface LocalConfigDraft {
  config: LocalConfigModel;
  proxiesText: string;
  oauthSubjectsText: string;
  oauthScopesText: string;
  authSource: LocalAuthSource;
}

/**
 * 将服务端返回的本机配置初始化为表单草稿。
 */
export function createLocalConfigDraft(initial: LocalConfigModel): LocalConfigDraft {
  return {
    config: initial,
    proxiesText: (initial.server?.trusted_proxies ?? []).join('\n'),
    oauthSubjectsText: (initial.auth?.oauth?.allowed_subjects ?? []).join('\n'),
    oauthScopesText: (initial.auth?.oauth?.required_scopes ?? []).join('\n'),
    authSource: initial.auth?.token_file ? 'file' : 'env',
  };
}

/**
 * 将按行填写的多值文本拆分为去空白后的非空条目列表。
 */
export function parseConfigLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

/**
 * 从表单草稿构建符合服务端校验规范的本机配置提交载荷。
 */
export function buildLocalConfigPayload(draft: LocalConfigDraft): LocalConfigModel {
  const { config, proxiesText, oauthSubjectsText, oauthScopesText, authSource } = draft;
  const trustedProxies = parseConfigLines(proxiesText);
  const allowedSubjects = parseConfigLines(oauthSubjectsText);
  const requiredScopes = parseConfigLines(oauthScopesText);
  const logLevel = config.log?.level;
  const logFormat = config.log?.format;

  return {
    mode: config.mode ?? 'local',
    storage: { path: config.storage?.path?.trim() || '' },
    remote: omitUndefined({ url: config.remote?.url?.trim() || undefined }),
    server: omitUndefined({
      listen: config.server?.listen?.trim() || '127.0.0.1:8765',
      public_url: config.server?.public_url?.trim() || undefined,
      tls_cert_file: config.server?.tls_cert_file?.trim() || undefined,
      tls_key_file: config.server?.tls_key_file?.trim() || undefined,
      trusted_proxies: trustedProxies.length > 0 ? trustedProxies : undefined,
    }),
    auth: omitUndefined({
      token_env: authSource === 'env' ? config.auth?.token_env?.trim() || undefined : undefined,
      token_file: authSource === 'file' ? config.auth?.token_file?.trim() || undefined : undefined,
      oauth: omitUndefined({
        enabled: Boolean(config.auth?.oauth?.enabled),
        issuer: config.auth?.oauth?.issuer?.trim() || undefined,
        jwks_url: config.auth?.oauth?.jwks_url?.trim() || undefined,
        allowed_subjects: allowedSubjects.length > 0 ? allowedSubjects : undefined,
        required_scopes: requiredScopes.length > 0 ? requiredScopes : undefined,
      }),
    }),
    web: omitUndefined({
      enabled: Boolean(config.web?.enabled),
      state_path: config.web?.state_path?.trim() || undefined,
    }),
    ...(logLevel || logFormat
      ? {
          log: omitUndefined({
            level: logLevel,
            format: logFormat,
          }),
        }
      : {}),
  };
}
