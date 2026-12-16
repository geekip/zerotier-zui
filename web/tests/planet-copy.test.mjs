import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

test('Planet copies its complete public address on both LAN HTTP and loopback', async (t) => {
  const cacheDir = await mkdtemp(join(tmpdir(), 'zui-planet-'));
  const server = await createServer({
    cacheDir, server: { host: '127.0.0.1', port: 0, allowedHosts: ['zui.test'] }, logLevel: 'error',
  });
  t.after(async () => { await server.close(); await rm(cacheDir, { recursive: true }); });
  await server.listen();
  const localhost = new URL(server.resolvedUrls.local[0]);
  const lan = new URL(localhost);
  lan.hostname = 'zui.test';
  const browser = await chromium.launch({
    args: ['--host-resolver-rules=MAP zui.test 127.0.0.1', '--no-proxy-server'],
  });
  t.after(() => browser.close());
  const context = await browser.newContext({ locale: 'en-US' });
  context.setDefaultTimeout(10000);
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: localhost.origin });
  await context.addInitScript(() => {
    localStorage.setItem('zui.mock.planet.v1', JSON.stringify({
      format: 'ZUI-MOCK-PLANET', id: '1234', timestamp: 1730000000000, roots: [],
    }));
  });
  for (const url of [lan, localhost]) {
    const page = await context.newPage();
    await page.goto(url.href + '?demo=1');
    assert.equal(await page.evaluate(() => !!navigator.clipboard), url === localhost);
    await page.getByRole('button', { name: 'Open settings menu' }).click();
    await page.getByRole('menuitem', { name: 'Settings', exact: true }).click();
    const settings = page.getByRole('dialog', { name: 'Settings' });
    await settings.getByRole('button', { name: 'Planet', exact: true }).click();
    const link = await settings.locator('#planet-public-url').inputValue();
    assert.equal(new URL(link).origin, url.origin);
    assert.ok(new URL(link).searchParams.get('world'));
    await settings.getByRole('button', { name: 'Copy link' }).click();
    await settings.getByText('Public download link copied.').waitFor();
    assert.equal(await page.getByRole('dialog').count(), 1);
    const title = settings.getByLabel('Page title', { exact: true });
    await title.fill('');
    await title.press('Control+v');
    assert.equal(await title.inputValue(), link);
    if (url === lan) {
      await page.evaluate(() => { document.execCommand = () => false; });
      await settings.getByRole('button', { name: 'Copy link' }).click();
      await settings.getByRole('alert').filter({ hasText: 'Link selected. Copy it manually.' }).waitFor();
      assert.equal(await settings.locator('#planet-public-url').evaluate((input) =>
        input.value.slice(input.selectionStart, input.selectionEnd)), link);
    }
    await page.close();
  }
});
