import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { createInterface } from 'node:readline';
import { test, expect } from '@playwright/test';

test('管理员可测试草稿、保存关闭状态并恢复文件配置', async ({ page }) => {
  const home = await mkdtemp(join(tmpdir(), 'learningwiki-oauth-'));
  const binary = resolve(
    '../bin',
    process.platform === 'win32' ? 'learningwiki.exe' : 'learningwiki',
  );
  const env = {
    HOME: home,
    LEARNINGWIKI_CONFIG: join(home, 'config.toml'),
    LEARNINGWIKI_TOKEN: 'test-only-access',
  };
  try {
    await writeFile(
      env.LEARNINGWIKI_CONFIG,
      `[storage]
path = ${JSON.stringify(join(home, 'wiki.db'))}
[server]
listen = "127.0.0.1:0"
[web]
enabled = true
`,
    );
    execFileSync(binary, ['init'], { env });
    const server = spawn(binary, ['mcp', 'http'], { env, stdio: ['ignore', 'ignore', 'pipe'] });
    const closed = once(server, 'close');
    try {
      const lines = createInterface({ input: server.stderr });
      for await (const line of lines) {
        const address = line.match(/127\.0\.0\.1:\d+/)?.[0];
        if (!address) continue;
        await page.goto('http://' + address + '/settings');
        await page.getByPlaceholder('请输入访问密钥').fill(env.LEARNINGWIKI_TOKEN);
        await page.getByRole('button', { name: '登录', exact: true }).click();
        await page.getByRole('link', { name: '设置' }).click();
        await page.getByRole('button', { name: 'OAuth 鉴权' }).click();
        const issuer = page.getByPlaceholder('https://auth.example.com');
        await issuer.fill('https://idp.example.com');
        await page.getByRole('button', { name: '测试连接' }).click();
        await expect(page.getByText(/草稿连接测试失败/)).toBeVisible();
        await issuer.fill('https://new.example.com');
        await expect(page.getByText(/草稿连接测试失败/)).toHaveCount(0);
        await page.getByRole('button', { name: '保存并应用' }).click();
        await page.getByLabel('管理员访问密钥').fill(env.LEARNINGWIKI_TOKEN);
        await page.getByRole('button', { name: '确认应用' }).click();
        await expect(page.getByText('配置已保存并生效')).toBeVisible();
        await page.reload();
        await page.getByRole('button', { name: 'OAuth 鉴权' }).click();
        await expect(issuer).toHaveValue('https://new.example.com');
        await page.getByRole('button', { name: '恢复使用配置文件' }).click();
        await page.getByLabel('管理员访问密钥').fill(env.LEARNINGWIKI_TOKEN);
        await page.getByRole('button', { name: '确认恢复' }).click();
        await expect(issuer).toHaveValue('');
        return;
      }
      throw new Error('常驻服务未启动');
    } finally {
      server.kill();
      await closed;
    }
  } finally {
    await rm(home, { recursive: true, force: true });
  }
});
