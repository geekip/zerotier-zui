import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

const menu = (page) => page.getByRole('button', { name: /^(Open settings menu|打开设置菜单)$/ });

async function choose(page, group, option) {
  await menu(page).click();
  await page.getByRole('menuitem', { name: group, exact: true }).hover();
  await page.getByRole('menuitemradio', { name: option, exact: true }).click();
}

async function openSettings(page) {
  await menu(page).click();
  await page.getByRole('menuitem', { name: '设置', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.waitFor();
  return dialog;
}

async function appearance(page, lang, theme) {
  await page.locator(`html[lang="${lang}"][data-theme="${theme}"]`).waitFor();
}

test('browser preferences survive ZUI configuration writes, reset and sign-out', async (t) => {
  const cacheDir = await mkdtemp(join(tmpdir(), 'zui-preferences-'));
  const server = await createServer({
    cacheDir,
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  });
  t.after(async () => {
    await server.close();
    await rm(cacheDir, { recursive: true, force: true });
  });
  await server.listen();
  const url = server.resolvedUrls.local[0];
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const options = { locale: 'en-US', colorScheme: 'light' };
  const context = await browser.newContext(options);
  const admin = await context.newPage();
  const login = await context.newPage();
  await context.route('**/api/test-language', (route) => route.fulfill({
    json: { language: route.request().headers()['accept-language'] },
  }));
  const requestLanguage = (page) => page.evaluate(async () => {
    const { api } = await import('/src/api.ts');
    return (await api('/api/test-language')).language;
  });
  await admin.goto(url);
  await login.goto(url);
  const service = () => admin.evaluate(() => localStorage.getItem('zui.mock.settings.v1'));
  const initialService = await service();
  assert.equal(await requestLanguage(admin), 'en');

  await choose(admin, 'Theme', 'Dark');
  await choose(admin, 'Language', '中文');
  await admin.getByRole('button', { name: '进入演示' }).waitFor();
  await appearance(login, 'zh-CN', 'dark');
  assert.equal(await requestLanguage(login), 'zh');
  assert.equal(await service(), initialService);
  await admin.reload();
  await appearance(admin, 'zh-CN', 'dark');
  const independent = await browser.newPage(options);
  await independent.goto(url);
  await independent.getByRole('button', { name: 'Sign in', exact: true }).waitFor();
  await appearance(independent, 'en', 'light');

  await admin.getByRole('button', { name: '进入演示' }).click();
  const surfaceColors = (el) => {
    const style = getComputedStyle(el);
    return [style.backgroundColor, style.borderBottomColor];
  };
  assert.deepEqual(
    await admin.getByRole('banner').evaluate(surfaceColors),
    await admin.locator('.metrics').evaluate(surfaceColors),
  );
  let dialog = await openSettings(admin);
  assert.equal(await dialog.getByText(/^(主题|语言)$/).count(), 0);
  await dialog.getByRole('textbox', { name: '页面标题', exact: true }).fill('Test console');
  await dialog.getByLabel('ZeroTier 程序路径').fill('bin/zerotier-one');
  await dialog.getByLabel('ZeroTier 运行目录').fill('./one-data');

  // The open settings draft must not overwrite a preference changed in another tab.
  await choose(login, '主题', '明亮');
  await choose(login, '语言', 'English');
  await appearance(admin, 'en', 'light');
  assert.equal(await requestLanguage(admin), 'en');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await dialog.waitFor({ state: 'hidden' });
  await admin.reload();
  await admin.getByRole('button', { name: 'Return to networks' }).waitFor();
  assert.equal(await admin.getByRole('button', { name: 'Return to networks' }).innerText(), 'Test console');
  await appearance(admin, 'en', 'light');
  assert.deepEqual(
    await admin.getByRole('banner').evaluate(surfaceColors),
    await admin.locator('.metrics').evaluate(surfaceColors),
  );
  const saved = JSON.parse(await service());
  assert.equal(saved.title, 'Test console');
  assert.equal(saved.ztPath, 'bin/zerotier-one');
  assert.equal(saved.ztHome, './one-data');
  assert.ok(!('theme' in saved) && !('language' in saved));

  await choose(admin, 'Theme', 'Dark');
  await choose(admin, 'Language', '中文');
  dialog = await openSettings(admin);
  await dialog.getByRole('button', { name: '恢复默认' }).click();
  assert.equal(await dialog.getByRole('textbox', { name: '页面标题', exact: true }).inputValue(), 'ZUI');
  await dialog.getByRole('button', { name: '取消' }).click();
  await menu(admin).click();
  await admin.getByRole('menuitem', { name: '退出', exact: true }).click();
  const confirmation = admin.getByRole('dialog', { name: '退出' });
  await confirmation.getByRole('button', { name: '取消' }).click();
  await admin.getByRole('button', { name: '模拟环境' }).waitFor();
  await menu(admin).click();
  await admin.getByRole('menuitem', { name: '退出', exact: true }).click();
  await confirmation.getByRole('button', { name: '退出', exact: true }).click();
  await admin.reload();
  await admin.getByRole('button', { name: '登录', exact: true }).waitFor();
  assert.equal(new URL(admin.url()).pathname, '/login');
  await appearance(admin, 'zh-CN', 'dark');

  await choose(admin, '主题', '自动');
  await choose(admin, '语言', '自动');
  await appearance(admin, 'en', 'light');
  await admin.emulateMedia({ colorScheme: 'dark' });
  await appearance(admin, 'en', 'dark');
  await appearance(independent, 'en', 'light');

  // Upgrade a browser with the old service settings, then check that newer choices win.
  await independent.evaluate(() => {
    localStorage.removeItem('zui.theme');
    localStorage.removeItem('zui.language');
    localStorage.setItem(
      'zui.mock.settings.v1',
      JSON.stringify({
        title: 'Existing console',
        theme: 'dark',
        language: 'zh',
      }),
    );
  });
  await independent.reload();
  await independent.getByRole('heading', { name: 'Existing console' }).waitFor();
  await appearance(independent, 'zh-CN', 'dark');
  const migrated = await independent.evaluate(() =>
    JSON.parse(localStorage.getItem('zui.mock.settings.v1')),
  );
  assert.equal(migrated.title, 'Existing console');
  assert.ok(!('theme' in migrated) && !('language' in migrated));
  await choose(independent, '主题', '明亮');
  await independent.evaluate(() => {
    const key = 'zui.mock.settings.v1';
    const previous = JSON.parse(localStorage.getItem(key));
    localStorage.setItem(key, JSON.stringify({ ...previous, theme: 'dark', language: 'en' }));
  });
  await independent.reload();
  await appearance(independent, 'zh-CN', 'light');
  await independent.getByRole('button', { name: '登录', exact: true }).waitFor();
});
