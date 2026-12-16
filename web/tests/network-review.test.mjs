import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

test('review opens the editor and creates the first network from the list toolbar after a partial write', async (t) => {
  const cacheDir = await mkdtemp(join(tmpdir(), 'zui-review-'));
  const server = await createServer({
    cacheDir,
    server: { host: '127.0.0.1', port: 0, watch: null },
    logLevel: 'error',
  });
  t.after(async () => {
    await server.close();
    await rm(cacheDir, { recursive: true, force: true });
  });
  await server.listen();
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ locale: 'en-US' });
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  page.setDefaultTimeout(10000);

  await page.goto(server.resolvedUrls.local[0] + '?demo=1');
  const list = page.getByRole('region', { name: 'Networks', exact: true });
  await list.getByRole('columnheader', { name: 'Network name', exact: true }).waitFor();
  await list.getByRole('columnheader', { name: 'Online / total', exact: true }).waitFor();
  assert.equal(await list.getByText('Controller online').count(), 0);
  await list.getByRole('textbox').fill('no-match-in-fixtures');
  await list.getByText('No matching networks').waitFor();
  assert.equal(await list.locator('.empty button').count(), 0);
  await list.getByRole('button', { name: 'Clear search' }).click();
  await page.getByRole('button', { name: 'Network actions · Home Lab' }).click();
  assert.deepEqual(
    await page
      .getByRole('menuitem')
      .allTextContents()
      .then((rows) => rows.map((row) => row.trim())),
    ['Share network', 'Manage network', 'Delete network'],
  );
  await page.getByRole('menuitem', { name: 'Manage network' }).click();
  const nodesTab = page.getByRole('tab', { name: 'Node management' });
  const rulesTab = page.getByRole('tab', { name: 'Flow rules' });
  const configTab = page.getByRole('tab', { name: 'Network configuration' });
  const rules = page.getByRole('tabpanel', { name: 'Flow rules' });
  const tablist = page.getByRole('tablist');
  async function assertTabPanelFits(card) {
    const tabBox = await tablist.boundingBox();
    assert.ok((await tablist.getByRole('tab', { selected: true }).boundingBox()).height >= 48);
    const cardBox = await card.boundingBox();
    assert.equal(tabBox.x, cardBox.x);
    assert.equal(tabBox.width, cardBox.width);
    assert.ok(Math.abs(tabBox.y + tabBox.height - cardBox.y) <= 1, 'tab bar meets the panel edge');
    assert.deepEqual(await card.evaluate((el) => {
      const css = getComputedStyle(el);
      return [css.borderTopLeftRadius, css.borderTopRightRadius];
    }), ['0px', '0px']);
  }
  await assertTabPanelFits(page.getByRole('region', { name: 'Node list', exact: true }));
  await configTab.click();
  const homeConfig = page.getByRole('region', { name: 'Network configuration', exact: true });
  await assertTabPanelFits(homeConfig);
  const dns = homeConfig.getByRole('region', { name: 'MTU & DNS' });
  for (const ip of ['10.42.0.11', '192.0.2.53']) {
    await dns.getByRole('textbox', { name: 'DNS server IP' }).fill(ip);
    await dns.getByRole('button', { name: 'Add', exact: true }).click();
  }
  assert.deepEqual(await dns.locator('.dns-tag > span').allTextContents(), ['10.42.0.11(home-gateway)', '192.0.2.53']);
  await dns.getByRole('button', { name: 'Remove DNS address 192.0.2.53' }).click();
  await homeConfig.getByRole('button', { name: 'Save configuration' }).click();
  assert.deepEqual(await page.evaluate(() => JSON.parse(localStorage.getItem('zui.mock.networks.v1'))
    .find((network) => network.name === 'Home Lab').dnsServers), ['10.42.0.11']);
  await rulesTab.click();
  await assertTabPanelFits(rules.getByRole('region', { name: 'Flow rules' }));
  await rules.getByRole('textbox', { name: 'Flow Rules' }).waitFor();
  await rules.getByRole('button', { name: 'Validate' }).click();
  await rules.getByText('Syntax check passed.').waitFor();
  await page.getByRole('button', { name: 'Return to networks' }).click();
  const dialog = page.getByRole('dialog');

  await page.getByRole('button', { name: 'Mock environment' }).click();
  await page.getByRole('menuitem', { name: 'Clear demo networks' }).click();
  await dialog.getByRole('button', { name: 'Confirm', exact: true }).click();
  await list.getByRole('heading', { name: 'No networks yet. Create your first network.' }).waitFor();
  const create = { name: 'Create network', exact: true };
  assert.equal(await page.getByRole('button', create).count(), 1);

  await page.getByRole('button', { name: 'Mock environment' }).click();
  await page.getByRole('menuitem', { name: 'Next write outcome' }).hover();
  await page.getByRole('menuitemradio', { name: 'Description or rule source write fails' }).click();
  await list.locator('.table-tools').getByRole('button', create).click();
  await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('Review network');
  await dialog.getByRole('textbox', { name: /Description/ }).fill('First review');
  await dialog.getByRole('button', { name: 'Create network' }).click();
  await dialog.getByRole('alert').waitFor();
  const id = await dialog.locator('code').innerText();
  assert.match(id, /^[0-9a-f]{16}$/);

  await dialog.getByRole('button', { name: 'Save description' }).click();
  await dialog.waitFor({ state: 'hidden' });
  await page.reload();
  const row = page.getByRole('row').filter({ hasText: 'Review network' });
  await row.waitFor();
  assert.equal(await row.count(), 1);
  assert.match(await row.innerText(), new RegExp(id));
  await row.getByRole('link').click();
  await page.getByRole('heading', { name: 'Review network' }).waitFor();
  const overview = page.getByRole('region', { name: 'Network overview', exact: true });
  const statLabels = overview.locator('dt');
  async function assertStatsReadLeftToRight() {
    for (const label of await statLabels.all()) {
      const aligned = await label.evaluate((dt) => {
        const left = dt.getBoundingClientRect();
        const right = dt.nextElementSibling.getBoundingClientRect();
        return left.right <= right.left && left.top < right.bottom && right.top < left.bottom;
      });
      assert.ok(aligned, `expected ${await label.innerText()} to the left of its value`);
    }
  }
  assert.deepEqual(await statLabels.allTextContents(), [
    'Online nodes',
    'Network CIDR',
    'Start IP',
    'End IP',
  ]);
  await assertStatsReadLeftToRight();
  const rangeFields = overview.locator('.summary-pools dl').locator('dt, dd');
  assert.deepEqual(await rangeFields.allTextContents(), ['Start IP', '—', 'End IP', '—']);
  const cidrs = overview.locator('dl').filter({ has: page.getByText('Network CIDR', { exact: true }) }).locator('dd');
  assert.equal(await cidrs.innerText(), '—');
  const config = page.getByRole('tabpanel', { name: 'Network configuration' });
  assert.equal(await nodesTab.getAttribute('aria-selected'), 'true');
  await configTab.click();
  assert.equal(await config.getByRole('textbox', { name: 'Description' }).inputValue(), 'First review');
  assert.deepEqual(await config.getByRole('heading').allTextContents(), [
    'General',
    'Manage routes',
    'IPv4 assignment',
    'IPv6 assignment',
    'MTU & DNS',
    'Multicast',
  ]);
  const remove = config.getByRole('button', { name: 'Delete network', exact: true });
  const save = config.getByRole('button', { name: 'Save configuration', exact: true });
  const removeBox = await remove.boundingBox();
  const saveBox = await save.boundingBox();
  const gap = saveBox.x - removeBox.x - removeBox.width;
  assert.ok(gap >= 0 && gap <= 16 && Math.abs(removeBox.y - saveBox.y) <= 1);
  await remove.click();
  const confirmation = page.getByRole('dialog', { name: 'Delete network' });
  await confirmation.getByText(id, { exact: true }).waitFor();
  await confirmation.getByRole('button', { name: 'Cancel' }).click();
  await confirmation.waitFor({ state: 'hidden' });
  const limit = config.getByRole('spinbutton', { name: 'Multicast recipient limit' });
  await limit.fill('24');
  const navigation = config.getByRole('navigation');
  const detailUrl = page.url();
  assert.equal(new URL(detailUrl).pathname, '/network/' + id + '/configuration');

  async function jumpToSection(name) {
    const button = navigation.getByRole('button', { name, exact: true });
    await button.click();
    const section = config.getByRole('region', { name, exact: true });
    assert.equal(await button.getAttribute('aria-controls'), await section.getAttribute('id'));
    const heading = section.getByRole('heading');
    const topbar = await page.getByRole('banner').boundingBox();
    const topbarBottom = topbar.y + topbar.height;
    const tabs = await tablist.boundingBox();
    assert.ok(tabs.y + tabs.height <= 0, 'tabs scroll out of the viewport');
    assert.ok((await navigation.boundingBox()).y >= topbarBottom - 1, 'section navigation is unobscured');
    const box = await heading.boundingBox();
    assert.ok(box.y >= topbarBottom && box.y < page.viewportSize().height / 2);
    assert.ok(
      await heading.evaluate((el) => {
        const rect = el.getBoundingClientRect();
        return el.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
      }),
    );
    assert.equal(page.url(), detailUrl);
    return box;
  }

  const targetBox = await jumpToSection('IPv4 assignment');
  const sidebar = await navigation.boundingBox();
  assert.ok(sidebar.x + sidebar.width <= targetBox.x);
  const scrolled = await page.evaluate(() => {
    const before = window.scrollY;
    window.scrollBy(0, 100);
    return window.scrollY - before;
  });
  assert.equal(scrolled, 100);
  assert.ok(Math.abs((await navigation.boundingBox()).y - sidebar.y) <= 1);

  await page.setViewportSize({ width: 360, height: 720 });
  const mobileTarget = await jumpToSection('Manage routes');
  await assertTabPanelFits(config.getByRole('region', { name: 'Network configuration', exact: true }));
  const mobileNav = await navigation.boundingBox();
  assert.ok(mobileTarget.y >= mobileNav.y + mobileNav.height - 1, 'anchor clears the horizontal navigation');
  assert.equal(await limit.inputValue(), '24');
  await rulesTab.click();
  assert.equal(await navigation.isVisible(), false);
  assert.equal(await limit.isVisible(), false);
  const ruleDraft = '# Unsubmitted change';
  const editor = rules.getByRole('textbox');
  await editor.press('ControlOrMeta+End');
  await page.keyboard.insertText('\n' + ruleDraft);
  await rulesTab.press('ArrowLeft');
  await config.waitFor();
  assert.equal(await configTab.getAttribute('aria-selected'), 'true');
  assert.equal(await limit.inputValue(), '24');
  const pools = [
    ['10.10.0.20', '10.10.0.70'],
    ['fd00::1', 'fd00:1234:5678:abcd:1234:5678:abcd:ffff'],
  ];
  for (const [index, name] of ['IPv4 assignment', 'IPv6 assignment'].entries()) {
    const assignment = config.getByRole('region', { name, exact: true });
    await assignment.getByRole('switch', { name: 'Automatic allocation' }).click();
    await assignment.getByRole('textbox', { name: 'Start IP' }).fill(pools[index][0]);
    await assignment.getByRole('textbox', { name: 'End IP' }).fill(pools[index][1]);
    await assignment.getByRole('button', { name: 'Add', exact: true }).click();
  }
  const routes = config.getByRole('region', { name: 'Manage routes', exact: true });
  for (const [target, via] of [
    ['10.10.0.0/24', ''],
    ['10.20.0.0/24', ''],
    ['192.0.2.0/24', '10.10.0.1'],
    ['fd00::/64', ''],
  ]) {
    await routes.getByRole('textbox', { name: 'Destination CIDR' }).fill(target);
    await routes.getByRole('textbox', { name: 'Next hop' }).fill(via);
    await routes.getByRole('button', { name: 'Add', exact: true }).click();
  }
  assert.deepEqual(await rangeFields.allTextContents(), ['Start IP', '—', 'End IP', '—']);
  await save.click();
  assert.deepEqual(
    await rangeFields.allTextContents(),
    pools.flatMap(([start, end]) => ['Start IP', start, 'End IP', end]),
  );
  await assertStatsReadLeftToRight();
  assert.deepEqual((await cidrs.innerText()).trim().split(/\s+/), ['10.10.0.0/24', '10.20.0.0/24']);
  assert.equal(await overview.evaluate((el) => el.scrollWidth <= el.clientWidth), true);
  await rulesTab.click();
  await editor.getByText(ruleDraft, { exact: true }).waitFor();
  await page.reload();
  assert.equal(await rulesTab.getAttribute('aria-selected'), 'true');
  assert.equal(new URL(page.url()).pathname, '/network/' + id + '/rules');
  await configTab.click();
  assert.equal(await limit.inputValue(), '24');
  await rulesTab.click();
  await editor.waitFor();
  assert.equal(await editor.getByText(ruleDraft, { exact: true }).count(), 0);
  const topRemove = overview.getByRole('button', { name: 'Delete', exact: true });
  assert.equal(await topRemove.locator('svg').count(), 1);
  await topRemove.click();
  await confirmation.getByText('Review network', { exact: true }).waitFor();
  await confirmation.getByText(id, { exact: true }).waitFor();
  await confirmation.getByRole('button', { name: 'Delete network' }).click();
  await list.getByRole('heading', { name: 'No networks yet. Create your first network.' }).waitFor();
  assert.deepEqual(errors, []);
});
