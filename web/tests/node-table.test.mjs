import assert from 'node:assert/strict';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

test('node rows show observed versions and retain private grants when a network becomes public', async (t) => {
  const server = await createServer({
    server: { host: '127.0.0.1', port: 0, watch: null },
    logLevel: 'error',
  });
  t.after(() => server.close());
  await server.listen();
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ locale: 'zh-CN' });
  await page.goto(server.resolvedUrls.local[0] + 'network/a84ac5c10f001001/nodes?demo=1');
  const list = page.getByRole('tabpanel', { name: '节点管理' });
  const nodesTab = page.getByRole('tab', { name: '节点管理' });
  const configTab = page.getByRole('tab', { name: '网络配置' });
  const rows = list.locator('tbody tr');
  const switches = list.getByRole('switch');
  const version = (name) =>
    rows.filter({ has: page.getByRole('cell', { name, exact: true }) }).locator('td[data-label="版本"]');
  await list.getByRole('columnheader', { name: '节点名称' }).waitFor();
  assert.deepEqual((await list.getByRole('columnheader').allInnerTexts()).slice(-3), ['版本', '状态', '操作']);
  assert.equal(await rows.locator('td[data-label="版本"] + td[data-label="状态"]').count(), await rows.count());
  assert.deepEqual(
    new Set(
      await list
        .locator('.connection')
        .allTextContents()
        .then((values) => values.map((text) => text.trim())),
    ),
    new Set(['控制器', '直连 (LAN)', '直连 (WAN)', '中继', '离线']),
  );
  assert.equal(await list.locator('.connection i').count(), 0);
  assert.equal(await version('controller').innerText(), '1.16.0');
  assert.equal(await version('prod-workstation').innerText(), '1.14.2');
  assert.equal(await version('prod-worker').innerText(), '—');
  assert.equal(await version('prod-backup').innerText(), '1.14.2');
  const lastSwitch = switches.last();
  assert.equal(await lastSwitch.isChecked(), false);
  assert.equal(await lastSwitch.isEnabled(), true);

  await list.getByRole('button', { name: '添加节点' }).click();
  const add = page.getByRole('dialog', { name: '添加节点' });
  await add.getByRole('textbox', { name: '节点 ID' }).fill('012345abcd');
  await add.getByRole('textbox', { name: '节点名称' }).fill('new-device');
  await add.getByRole('button', { name: '添加节点' }).click();
  await add.waitFor({ state: 'hidden' });
  assert.equal(await version('new-device').innerText(), '—');

  const total = await rows.count();
  const search = list.getByRole('searchbox', { name: '搜索节点' });
  await search.fill('new-device');
  assert.equal(await rows.count(), 1);
  const config = page.getByRole('tabpanel', { name: '网络配置', exact: true });
  await configTab.click();
  assert.equal(await list.isVisible(), false);
  const saveConfig = config.getByRole('button', { name: '保存配置' });
  await config.getByRole('button', { name: '公开', exact: true }).click();
  await saveConfig.click();
  await nodesTab.click();
  const overview = page.getByRole('region', { name: '网络概览' });
  const badgeBox = await overview.getByText('公开', { exact: true }).boundingBox();
  const remove = overview.getByRole('button', { name: '删除', exact: true });
  const removeBox = await remove.boundingBox();
  assert.ok(removeBox.x >= badgeBox.x + badgeBox.width);
  assert.ok(Math.abs(removeBox.y + removeBox.height / 2 - badgeBox.y - badgeBox.height / 2) <= 1);
  await remove.click();
  const confirmation = page.getByRole('dialog', { name: '删除网络' });
  await confirmation.getByText('a84ac5c10f001001', { exact: true }).waitFor();
  await confirmation.getByRole('button', { name: '取消' }).click();
  assert.equal(await search.inputValue(), 'new-device');
  await search.fill('');
  assert.equal(await list.getByText('公开网络，设备加入时自动授权。', { exact: true }).count(), 0);
  assert.equal(await list.getByRole('switch', { checked: true, disabled: true }).count(), total);
  assert.equal(await list.getByText('已授权', { exact: true }).count(), total);
  await configTab.click();
  await config.getByRole('button', { name: '私有', exact: true }).click();
  await saveConfig.click();
  await nodesTab.click();
  assert.equal(await lastSwitch.isEnabled(), true);
  assert.equal(await lastSwitch.isChecked(), false);
  await lastSwitch.click();
  assert.equal(await lastSwitch.isChecked(), true);

  await page.getByRole('button', { name: '模拟环境' }).click();
  await page.getByRole('menuitem', { name: /模拟对等节点读取失败/ }).click();
  await list.getByText('对等节点数据不可用，暂时无法读取节点连接状态。').waitFor();
  const onlineTotal = await overview.locator('dd').first().innerText();
  assert.deepEqual(
    onlineTotal.split('/').map((value) => value.trim()),
    ['—', String(total)],
  );
  assert.equal(
    await list
      .locator('.connection')
      .allTextContents()
      .then((values) => values.filter((value) => value.trim() === '—').length),
    total - 1,
  );
  assert.equal(await version('prod-workstation').innerText(), '—');
  assert.equal(await version('controller').innerText(), '1.16.0');
  await page.setViewportSize({ width: 360, height: 800 });
  const versionBox = await list.getByRole('cell', { name: '版本 1.16.0', exact: true }).boundingBox();
  const statusBox = await rows.first().locator('td[data-label="状态"]').boundingBox();
  assert.ok(versionBox.y < statusBox.y || (versionBox.y === statusBox.y && versionBox.x < statusBox.x));
  assert.equal(await list.evaluate((el) => el.scrollWidth <= el.clientWidth), true);
});
