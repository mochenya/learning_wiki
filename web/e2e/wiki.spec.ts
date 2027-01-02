import { resolve } from 'node:path';
import { expect, test as base } from '@playwright/test';
import { createIsolatedEnv, runCLI, startLearningWikiServer } from './server';

const sample = resolve(import.meta.dirname, '../../docs/examples/pod.create.json');
const title = '为什么 Kubernetes 需要 Pod';

// 每例使用独立的真实数据库和随机回环端口。只传入临时路径，避免继承个人库配置或凭据。
const test = base.extend({
  page: async ({ page }, runTest) => {
    const isolated = await createIsolatedEnv('learningwiki-e2e-');
    try {
      runCLI(['init'], isolated.env);
      runCLI(['session', 'upsert', '--file', sample], isolated.env);
      // 仅从本次进程的启动输出提取一次性链接，不依赖固定等待时间。
      const server = await startLearningWikiServer({
        args: ['web', '--listen', '127.0.0.1:0', '--no-open'],
        env: isolated.env,
        stream: 'stdout',
        match: /http:\/\/127\.0\.0\.1:\d+\/auth\/local\?code=\S+/,
        errorMessage: '服务退出，未生成本机授权链接',
      });
      try {
        await page.goto(server.matched);
        await expect(page.getByRole('heading', { name: '知识图谱' })).toBeVisible();
        await runTest(page);
      } finally {
        await server.stop();
      }
    } finally {
      await isolated.cleanup();
    }
  },
});

test('本机授权建立会话，刷新后仍能访问图谱', async ({ page }) => {
  await page.reload();
  await expect(page.getByRole('button', { name: '退出登录' })).toBeVisible();
});

test('学习记录深链接刷新后保留用户原来的推测', async ({ page }) => {
  await page.getByRole('link', { name: '学习记录' }).click();
  await page.getByRole('link', { name: new RegExp(title) }).click();
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  await page.reload();
  // 学习记录要保留当时的判断及其不确定语气。
  await expect(page.getByText('直接管理容器似乎也能满足需求')).toBeVisible();
});

test('全局搜索能从用户表达定位到原会话', async ({ page }) => {
  await page.getByRole('button', { name: /搜索/ }).click();
  await page.getByRole('textbox', { name: '搜索知识库' }).fill('似乎也能满足需求');
  await page.getByRole('button', { name: new RegExp(title) }).click();
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
});

test('退出后重新访问受保护地址仍需登录', async ({ page }) => {
  const protectedURL = page.url();
  await page.getByRole('button', { name: '退出登录' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.goto(protectedURL);
  await expect(page).toHaveURL(/\/login$/);
});

test('侧栏版本链接打开构建信息，刷新后保留分区', async ({ page }) => {
  await page.getByRole('link', { name: /^版本 / }).click();
  await expect(page.getByRole('heading', { name: '关于与更新' })).toBeVisible();
  await expect(page.getByText('Git 提交')).toBeVisible();
  await expect(page.getByRole('button', { name: '检查更新' })).toBeEnabled();
  await expect(page.getByRole('button', { name: '立即重启' })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole('heading', { name: '构建信息' })).toBeVisible();
});
