import assert from 'node:assert/strict';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

async function focusedStyle(input) {
  await input.focus();
  return input.evaluate((element) => {
    const style = getComputedStyle(element);
    return {
      height: style.height,
      radius: style.borderRadius,
      fontSize: style.fontSize,
      border: style.borderTop,
      outline: style.outlineStyle,
      shadow: style.boxShadow,
    };
  });
}

test('node, network and settings inputs share a single focus border in both themes', async (t) => {
  const server = await createServer({ server: { host: '127.0.0.1', port: 0 }, logLevel: 'error' });
  t.after(() => server.close());
  await server.listen();
  const browser = await chromium.launch();
  t.after(() => browser.close());

  for (const colorScheme of ['light', 'dark']) {
    const page = await browser.newPage({ locale: 'zh-CN', colorScheme });
    await page.goto(server.resolvedUrls.local[0] + 'network/a84ac5c10f001001/nodes?demo=1');
    await page.getByRole('tab', { name: '网络配置' }).click();
    const name = page.getByRole('textbox', { name: '网络名称', exact: true });
    const normalBorder = await name.evaluate((el) => getComputedStyle(el).borderTop);
    const focused = await focusedStyle(name);
    assert.notEqual(focused.border, normalBorder);
    assert.match(focused.border, /^1px solid /);
    assert.equal(focused.outline, 'none');
    assert.equal(focused.shadow, 'none');

    await page.getByRole('tab', { name: '节点管理' }).click();
    await page.getByRole('button', { name: '添加节点', exact: true }).click();
    const dialog = page.getByRole('dialog');
    assert.deepEqual(await focusedStyle(dialog.getByRole('textbox', { name: '节点 ID' })), focused);
    await dialog.getByRole('button', { name: '取消' }).click();
    await page.getByRole('button', { name: '打开设置菜单' }).click();
    await page.getByRole('menuitem', { name: '设置', exact: true }).click();
    assert.deepEqual(await focusedStyle(dialog.getByRole('textbox', { name: '页面标题' })), focused);
    await page.close();
  }
});
