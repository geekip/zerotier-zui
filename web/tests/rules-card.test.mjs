import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

test('flow rules retain drafts and undo history across tabs, validate, indent, reset and save', async (t) => {
  const cacheDir = await mkdtemp(join(tmpdir(), 'zui-rules-'));
  const server = await createServer({
    cacheDir,
    // An HMR remount discards the unsaved editor draft this test is inspecting.
    server: { host: '127.0.0.1', port: 0, watch: null },
    logLevel: 'error',
  });
  t.after(async () => {
    await server.close();
    await rm(cacheDir, { recursive: true, force: true });
  });
  const { compileRules } = await server.ssrLoadModule('/src/network/flow.ts');
  const macMatches = compileRules('accept macsrc AA:BB:CC:DD:EE:FF and macdest 112233445566;');
  assert.equal(macMatches.error, null);
  assert.deepEqual(JSON.parse(macMatches.policy).rules, [
    { type: 'MATCH_MAC_SOURCE', or: false, not: false, mac: 'aa:bb:cc:dd:ee:ff' },
    { type: 'MATCH_MAC_DEST', or: false, not: false, mac: '11:22:33:44:55:66' },
    { type: 'ACTION_ACCEPT' },
  ]);
  await server.listen();
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ locale: 'en-US', colorScheme: 'light' });
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  const id = 'a84ac5c10f001005'; // Sandbox has an active policy and no saved source.
  const path = '/network/' + id;
  await page.goto(new URL(path + '/nodes', server.resolvedUrls.local[0]).href);
  await page.waitForURL((url) => url.pathname === '/login');
  await page.getByRole('button', { name: 'Try demo', exact: true }).click();
  await page.waitForURL((url) => url.pathname === path + '/nodes');
  const tabs = page.getByRole('tablist');
  const nodesTab = tabs.getByRole('tab', { name: 'Node management' });
  const rulesTab = tabs.getByRole('tab', { name: 'Flow rules' });
  const rules = page.getByRole('tabpanel', { name: 'Flow rules' });
  const editor = rules.getByRole('textbox');
  const lines = editor.locator('.cm-line');
  const validate = rules.getByRole('button', { name: 'Validate', exact: true });
  const save = rules.getByRole('button', { name: 'Save', exact: true });
  const reset = rules.getByRole('button', { name: 'Reset', exact: true });
  const defaults = await readFile(new URL('../src/network/default.flow', import.meta.url), 'utf8');
  await nodesTab.waitFor();
  assert.deepEqual(await tabs.getByRole('tab').allInnerTexts(), [
    'Node management', 'Network configuration', 'Flow rules',
  ]);
  assert.equal(await nodesTab.getAttribute('aria-selected'), 'true');
  assert.equal(await editor.isVisible(), false);
  await nodesTab.press('End');
  await rules.waitFor();
  assert.equal(await rulesTab.getAttribute('aria-selected'), 'true');
  assert.equal(await rulesTab.getAttribute('aria-controls'), await rules.getAttribute('id'));
  assert.equal(await rules.getAttribute('aria-labelledby'), await rulesTab.getAttribute('id'));
  assert.equal(await page.getByRole('tabpanel').count(), 1);
  await editor.waitFor();
  await editor.scrollIntoViewIfNeeded();
  assert.equal(await rules.getByRole('heading', { name: 'Flow rules', exact: true }).count(), 0);
  const help = rules.locator('footer').getByRole('link');
  assert.equal(
    await help.getAttribute('href'),
    'https://docs.zerotier.com/rules/#legacy-central-flow-rules',
  );
  assert.equal(await help.getAttribute('target'), '_blank');
  assert.equal(await rules.getByRole('link').count(), 1);
  assert.equal(await rules.getByText(/No saved source/).count(), 0);
  assert.equal((await lines.allTextContents()).join('\n'), defaults);
  await validate.click();
  await rules.getByText('Syntax check passed.').waitFor();

  async function replaceText(text) {
    await editor.click();
    await editor.press('ControlOrMeta+a');
    await page.keyboard.insertText(text);
  }
  async function persisted() {
    return page.evaluate((id) => {
      const { activeRules, rulesSource } = JSON.parse(localStorage.getItem('zui.mock.networks.v1')).find(
        (n) => n.id === id,
      );
      return [activeRules, rulesSource];
    }, id);
  }

  await replaceText(defaults.replace('ethertype ipv4', 'ethertype ipv'));
  await validate.click();
  await rules.getByText(/Line 3, column 17/).waitFor();
  const highlight = editor.locator('.cm-rule-error');
  assert.equal(await highlight.innerText(), '  not ethertype ipv');
  assert.equal(
    await page.evaluate(
      () => getSelection().anchorNode.parentElement.closest('.cm-rule-error') !== null,
    ),
    true,
  );
  await save.click();
  assert.deepEqual(await persisted(), [defaults, null]);

  async function colors() {
    return rules.evaluate((el) => ({
      editor: getComputedStyle(el.querySelector('.cm-editor')).backgroundColor,
      gutter: getComputedStyle(el.querySelector('.cm-gutters')).backgroundColor,
      keyword: getComputedStyle(el.querySelector('.tok-keyword')).color,
      error: getComputedStyle(el.querySelector('.cm-rule-error')).backgroundColor,
    }));
  }
  const light = await colors();
  const docsUrl = await help.getAttribute('href');
  await page.context().route('https://docs.zerotier.com/rules/', (route) =>
    route.fulfill({ contentType: 'text/html', body: '<main></main>' }),
  );
  await validate.press('Tab');
  assert.equal(await help.evaluate((link) => link === document.activeElement), true);
  const [docs] = await Promise.all([page.waitForEvent('popup'), page.keyboard.press('Enter')]);
  await docs.waitForURL(docsUrl);
  await docs.close();
  assert.equal(await rulesTab.getAttribute('aria-selected'), 'true');
  await rulesTab.press('Home');
  const nodes = page.getByRole('tabpanel', { name: 'Node management' });
  await nodes.waitFor();
  await page.waitForURL((url) => url.pathname === path + '/nodes');
  await page.goBack();
  await rules.waitFor();
  assert.equal(new URL(page.url()).pathname, path + '/rules');
  assert.equal(await highlight.innerText(), '  not ethertype ipv');
  await page.goForward();
  await nodes.waitFor();
  assert.equal(await save.isVisible(), false);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.locator('html[data-theme="dark"]').waitFor();
  await rulesTab.click();
  assert.equal(await highlight.innerText(), '  not ethertype ipv');
  const dark = await colors();
  for (const part of Object.keys(light)) assert.notEqual(light[part], dark[part], part);
  await page.getByRole('button', { name: 'Open settings menu' }).click();
  await page.getByRole('menuitem', { name: 'Theme', exact: true }).hover();
  await page.getByRole('menuitemradio', { name: 'Light', exact: true }).click();
  assert.deepEqual(await colors(), light);
  await editor.press('ControlOrMeta+z');
  assert.equal((await lines.allTextContents()).join('\n'), defaults);
  await editor.press('ControlOrMeta+Shift+z');
  assert.equal(await highlight.innerText(), '  not ethertype ipv');

  await reset.click();
  assert.equal(await highlight.count(), 0);
  await editor.click();
  await editor.press('ControlOrMeta+a');
  await editor.press('Backspace');
  const editorHeight = () => rules.locator('.cm-scroller').evaluate((element) => element.clientHeight);
  const lineHeight = await lines.first().evaluate((line) => line.getBoundingClientRect().height);
  const emptyHeight = await editorHeight();
  assert.ok(emptyHeight < 2 * lineHeight, 'an empty editor takes a single row');
  await page.keyboard.insertText('drop;');
  assert.equal(await editorHeight(), emptyHeight);
  await page.keyboard.insertText('\ninvalid;' + '\naccept;'.repeat(60));
  assert.ok(await editorHeight() > emptyHeight + 60 * lineHeight, 'the editor grows for every new line');
  await validate.click();
  await page.waitForFunction(() => {
    const line = document.querySelector('.cm-rule-error')?.getBoundingClientRect();
    const header = document.querySelector('.topbar').getBoundingClientRect();
    return line && line.top >= header.bottom && line.bottom <= innerHeight;
  });
  await replaceText('drop;');
  assert.equal(await editorHeight(), emptyHeight);
  await editor.press('Home');
  await editor.press('Tab');
  assert.equal(await lines.first().textContent(), '  drop;');
  await editor.press('Shift+Tab');
  assert.equal(await lines.first().textContent(), 'drop;');

  await page.getByRole('button', { name: 'Mock environment' }).click();
  await page.getByRole('menuitem', { name: 'Next write outcome' }).hover();
  await page.getByRole('menuitemradio', { name: 'Description or rule source write fails' }).click();
  await save.click();
  await rules.getByRole('alert').waitFor();
  assert.deepEqual(await persisted(), ['drop;', null]);
  await rules.getByRole('button', { name: 'Save source' }).click();
  assert.deepEqual(await persisted(), ['drop;', 'drop;']);
  await page.reload();
  await rules.waitFor();
  assert.equal(await rulesTab.getAttribute('aria-selected'), 'true');
  await editor.getByText('drop;').waitFor();
  await reset.click();
  assert.equal((await lines.allTextContents()).join('\n'), defaults);
  assert.deepEqual(await persisted(), ['drop;', 'drop;']);
  await save.click();
  assert.deepEqual(await persisted(), [defaults, defaults]);
  assert.deepEqual(errors, []);
});
