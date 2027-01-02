import { describe, expect, it } from 'vitest';
import {
  buildLocalConfigPayload,
  createLocalConfigDraft,
  parseConfigLines,
  type LocalConfigDraft,
} from './localConfigPayload';

describe('parseConfigLines', () => {
  it('按 LF 与 CRLF 拆分，裁剪空白并过滤空行', () => {
    expect(parseConfigLines('  127.0.0.1/32 \r\n\n  ::1/128  \r\n   \n10.0.0.0/8')).toStrictEqual([
      '127.0.0.1/32',
      '::1/128',
      '10.0.0.0/8',
    ]);
  });

  it('纯空白文本返回空数组', () => {
    expect(parseConfigLines('  \r\n  \n\t ')).toStrictEqual([]);
  });
});

describe('createLocalConfigDraft', () => {
  it('根据 token_file 是否存在初始化凭据来源并拼接多行列表', () => {
    const fileDraft = createLocalConfigDraft({
      server: { trusted_proxies: ['127.0.0.1/32', '::1/128'] },
      auth: {
        token_file: '/etc/learningwiki/token',
        oauth: {
          allowed_subjects: ['alice', 'bob'],
          required_scopes: ['wiki:read', 'wiki:write'],
        },
      },
    });
    expect(fileDraft.authSource).toBe('file');
    expect(fileDraft.proxiesText).toBe('127.0.0.1/32\n::1/128');
    expect(fileDraft.oauthSubjectsText).toBe('alice\nbob');
    expect(fileDraft.oauthScopesText).toBe('wiki:read\nwiki:write');

    const envDraft = createLocalConfigDraft({
      auth: { token_env: 'LEARNINGWIKI_TOKEN' },
    });
    expect(envDraft.authSource).toBe('env');
  });
});

describe('buildLocalConfigPayload', () => {
  const emptyDraft: LocalConfigDraft = {
    config: {},
    proxiesText: '',
    oauthSubjectsText: '',
    oauthScopesText: '',
    authSource: 'env',
  };

  it('省略空可选字段并填充默认运行模式与监听地址', () => {
    expect(
      buildLocalConfigPayload({
        ...emptyDraft,
        config: {
          storage: { path: '   ' },
          remote: { url: '  ' },
          server: {
            listen: '   ',
            public_url: '',
            tls_cert_file: '  ',
            tls_key_file: '',
          },
          auth: {
            token_env: '  ',
            oauth: { issuer: ' ', jwks_url: '' },
          },
          web: { state_path: '  ' },
        },
        proxiesText: '  \n  ',
        oauthSubjectsText: '\n',
        oauthScopesText: '  ',
      }),
    ).toStrictEqual({
      mode: 'local',
      storage: { path: '' },
      remote: {},
      server: { listen: '127.0.0.1:8765' },
      auth: { oauth: { enabled: false } },
      web: { enabled: false },
    });
  });

  it('按环境变量或密钥文件二选一输出凭据配置', () => {
    const sharedAuth = {
      token_env: '  CUSTOM_TOKEN  ',
      token_file: '  /run/secrets/token  ',
    };

    const envPayload = buildLocalConfigPayload({
      ...emptyDraft,
      config: { auth: sharedAuth },
      authSource: 'env',
    });
    expect(envPayload.auth).toStrictEqual({
      token_env: 'CUSTOM_TOKEN',
      oauth: { enabled: false },
    });

    const filePayload = buildLocalConfigPayload({
      ...emptyDraft,
      config: { auth: sharedAuth },
      authSource: 'file',
    });
    expect(filePayload.auth).toStrictEqual({
      token_file: '/run/secrets/token',
      oauth: { enabled: false },
    });
  });

  it('按配置项省略或组装运行日志配置', () => {
    expect(buildLocalConfigPayload(emptyDraft).log).toBeUndefined();

    expect(
      buildLocalConfigPayload({
        ...emptyDraft,
        config: { log: { level: 'debug' } },
      }).log,
    ).toStrictEqual({ level: 'debug' });

    expect(
      buildLocalConfigPayload({
        ...emptyDraft,
        config: { log: { format: 'text' } },
      }).log,
    ).toStrictEqual({ format: 'text' });

    expect(
      buildLocalConfigPayload({
        ...emptyDraft,
        config: { log: { level: 'warn', format: 'json' } },
      }).log,
    ).toStrictEqual({ level: 'warn', format: 'json' });
  });

  it('完整裁剪字符串并解析多行反代与 OAuth 列表', () => {
    expect(
      buildLocalConfigPayload({
        config: {
          mode: 'remote',
          storage: { path: ' /data/wiki.db ' },
          remote: { url: ' https://wiki.example.com/mcp ' },
          server: {
            listen: ' 0.0.0.0:9000 ',
            public_url: ' https://wiki.example.com ',
            tls_cert_file: ' /etc/tls/cert.pem ',
            tls_key_file: ' /etc/tls/key.pem ',
          },
          auth: {
            token_env: ' LEARNINGWIKI_TOKEN ',
            oauth: {
              enabled: true,
              issuer: ' https://auth.example.com ',
              jwks_url: ' https://auth.example.com/jwks.json ',
            },
          },
          web: {
            enabled: true,
            state_path: ' /data/web.db ',
          },
          log: { level: 'info', format: 'json' },
        },
        proxiesText: ' 127.0.0.1/32 \r\n ::1/128 ',
        oauthSubjectsText: ' alice \n\n bob ',
        oauthScopesText: ' wiki:read \r\n wiki:write ',
        authSource: 'env',
      }),
    ).toStrictEqual({
      mode: 'remote',
      storage: { path: '/data/wiki.db' },
      remote: { url: 'https://wiki.example.com/mcp' },
      server: {
        listen: '0.0.0.0:9000',
        public_url: 'https://wiki.example.com',
        tls_cert_file: '/etc/tls/cert.pem',
        tls_key_file: '/etc/tls/key.pem',
        trusted_proxies: ['127.0.0.1/32', '::1/128'],
      },
      auth: {
        token_env: 'LEARNINGWIKI_TOKEN',
        oauth: {
          enabled: true,
          issuer: 'https://auth.example.com',
          jwks_url: 'https://auth.example.com/jwks.json',
          allowed_subjects: ['alice', 'bob'],
          required_scopes: ['wiki:read', 'wiki:write'],
        },
      },
      web: {
        enabled: true,
        state_path: '/data/web.db',
      },
      log: { level: 'info', format: 'json' },
    });
  });
});
