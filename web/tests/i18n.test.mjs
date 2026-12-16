import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createServer } from 'vite';

test('Chinese and English catalogs provide the same keys and formatting parameters', async (t) => {
  const server = await createServer({
    configFile: false,
    optimizeDeps: { noDiscovery: true },
    server: { middlewareMode: true, watch: null, hmr: false, ws: false },
  });
  t.after(() => server.close());
  const [{ default: en }, { default: zh }, { translate, editorPhrases }] = await Promise.all([
    server.ssrLoadModule('/src/i18n/en.ts'),
    server.ssrLoadModule('/src/i18n/zh.ts'),
    server.ssrLoadModule('/src/i18n/index.ts'),
  ]);
  assert.deepEqual(Object.keys(zh).sort(), Object.keys(en).sort());
  const parameters = (text) => (text.match(/\{\w+\}|\$/g) ?? []).sort();
  for (const [key, english] of Object.entries(en)) {
    assert.ok(english.trim() && zh[key].trim(), key);
    assert.deepEqual(parameters(zh[key]), parameters(english), key);
  }
  assert.equal(translate('zh', 'errorPosition', { line: 2, column: 7 }), '第 2 行，第 7 列');
  assert.equal(translate('en', 'errorPosition', { line: 2, column: 7 }), 'Line 2, column 7');
  assert.equal(editorPhrases('zh').Find, '查找');
});
