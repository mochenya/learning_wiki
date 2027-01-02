import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { createIsolatedEnv, runCLI, startLearningWikiServer } from './server';

test('管理员可测试草稿、保存关闭状态并恢复文件配置', async ({ page }) => {
  const token = 'test-only-access';
  const isolated = await createIsolatedEnv('learningwiki-oauth-');
  const configPath = join(isolated.home, 'config.toml');
  const env: Record<string, string> = {
    ...isolated.env,
    LEARNINGWIKI_CONFIG: configPath,
    LEARNINGWIKI_TOKEN: token,
  };
  try {
    await writeFile(
      configPath,
      `[storage]
path = ${JSON.stringify(join(isolated.home, 'wiki.db'))}
[server]
listen = "127.0.0.1:0"
[web]
enabled = true
`,
    );
    runCLI(['init'], env);
    const server = await startLearningWikiServer({
      args: ['mcp', 'http'],
      env,
      stream: 'stderr',
      match: /127\.0\.0\.1:\d+/,
      errorMessage: '常驻服务未启动',
    });
    try {
      await page.goto(`http://${server.matched}/settings`);
      await page.getByPlaceholder('请输入访问密钥').fill(token);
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
      await page.getByLabel('管理员访问密钥').fill(token);
      await page.getByRole('button', { name: '确认应用' }).click();
      await expect(page.getByText('配置已保存并生效')).toBeVisible();
      await page.reload();
      await page.getByRole('button', { name: 'OAuth 鉴权' }).click();
      await expect(issuer).toHaveValue('https://new.example.com');
      await page.getByRole('button', { name: '恢复使用配置文件' }).click();
      await page.getByLabel('管理员访问密钥').fill(token);
      await page.getByRole('button', { name: '确认恢复' }).click();
      await expect(issuer).toHaveValue('');
    } finally {
      await server.stop();
    }
  } finally {
    await isolated.cleanup();
  }
});
