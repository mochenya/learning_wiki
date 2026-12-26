import { describe, expect, it } from 'vitest';
import { resolveAccessMode } from './queries';

describe('resolveAccessMode', () => {
  const base = {
    authenticated: false,
    read_only: false,
    allow_anonymous: false,
    can_login: true,
    can_manage_config: false,
    can_manage_oauth: false,
    site_title: 'Learning Wiki',
    site_subtitle: '',
  };

  it('按登录态与匿名开关返回正确的访问决策', () => {
    expect(resolveAccessMode(base)).toBe('login_required');
    expect(resolveAccessMode({ ...base, allow_anonymous: true, read_only: true })).toBe(
      'anonymous',
    );
    expect(resolveAccessMode({ ...base, authenticated: true })).toBe('authenticated');
  });
});
