import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';

function authenticatorCode(secret, time) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  const bits = [...secret].map((char) => alphabet.indexOf(char).toString(2).padStart(5, '0')).join('');
  const key = Buffer.from(bits.match(/.{8}/g).map((byte) => parseInt(byte, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(time / 30_000)));
  const hash = createHmac('sha1', key).update(counter).digest();
  return String((hash.readUInt32BE(hash[19] & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

test('mock security settings on LAN HTTP cover password changes, TOTP pairing, login and removal', async (t) => {
  const cacheDir = await mkdtemp(join(tmpdir(), 'zui-security-'));
  const server = await createServer({
    cacheDir,
    server: { host: '127.0.0.1', port: 0, allowedHosts: ['zui.test'] },
    logLevel: 'error',
  });
  t.after(async () => {
    await server.close();
    await rm(cacheDir, { recursive: true, force: true });
  });
  await server.listen();
  const origin = new URL(server.resolvedUrls.local[0]);
  origin.hostname = 'zui.test';
  const browser = await chromium.launch({
    args: ['--host-resolver-rules=MAP zui.test 127.0.0.1', '--no-proxy-server'],
  });
  t.after(() => browser.close());
  const context = await browser.newContext({ locale: 'en-US' });
  const admin = await context.newPage();
  const user = await context.newPage();
  const date = Date.UTC(2026, 11, 15, 6, 0, 4);
  const errors = [];
  for (const page of [admin, user]) {
    page.setDefaultTimeout(10000);
    page.on('pageerror', (error) => errors.push(error.message));
    await page.clock.install({ time: new Date(date) });
  }
  const button = (scope, name) => scope.getByRole('button', { name, exact: true });
  const input = (scope, name) => scope.getByLabel(name, { exact: true });
  const dialog = (scope, name) => scope.getByRole('dialog', { name, exact: true });

  await admin.goto(origin.href);
  assert.equal(await admin.evaluate(() => window.isSecureContext), false);
  await input(admin, 'Management password').fill('wrong');
  await button(admin, 'Sign in').click();
  await admin.getByRole('alert').waitFor();
  await button(admin, 'Try demo').click();
  await user.goto(origin.href + '?demo=1');
  await button(user, 'Open settings menu').waitFor();
  await button(admin, 'Open settings menu').click();
  await admin.getByRole('menuitem', { name: 'Settings', exact: true }).click();
  const settings = dialog(admin, 'Settings');
  await button(settings, 'Security').click();

  const original = 'ZUI-demo-2026',
    changed = 'review-new-password';
  await button(settings, 'Change password').click();
  const change = dialog(admin, 'Change management password');
  await input(change, 'Current management password').fill('wrong');
  await input(change, 'New password').fill(changed);
  await input(change, 'Confirm new password').fill('mismatch');
  await button(change, 'Save password').click();
  await change.getByText('Your new passwords do not match.').waitFor();
  await input(change, 'Confirm new password').fill(changed);
  await button(change, 'Save password').click();
  await change.getByText('Incorrect current password.').waitFor();
  await input(change, 'Current management password').fill(original);
  await button(change, 'Save password').click();
  await user.getByRole('main', { name: 'Admin sign in' }).waitFor();
  await input(user, 'Management password').fill(original);
  await button(user, 'Sign in').click();
  await user.getByRole('alert').waitFor();
  assert.equal(await button(user, 'Try demo').count(), 0);

  const factor = settings.getByRole('switch', { name: 'Two-step verification (2FA)' });
  await factor.click();
  const setup = dialog(admin, 'Set up two-step verification');
  await setup.getByRole('img', { name: 'Authenticator setup QR code' }).waitFor();
  await admin.keyboard.press('Escape');
  await setup.waitFor({ state: 'hidden' });
  assert.equal(await settings.isVisible(), true);
  assert.equal(await factor.isChecked(), false);
  await factor.click();
  const key = await input(setup, 'Setup key').inputValue();
  await admin.bringToFront();
  await button(setup, 'Copy key').click();
  await setup.getByText('Key copied.').waitFor();
  await input(setup, 'Current management password').press('Control+v');
  assert.equal(await input(setup, 'Current management password').inputValue(), key);
  await input(setup, 'Current management password').fill(changed);
  await input(setup, 'Verification code').fill('12');
  await button(setup, 'Verify and enable').click();
  await setup.getByText('Enter a six-digit code.').waitFor();
  await input(setup, 'Verification code').fill(authenticatorCode(key, date));
  await button(setup, 'Verify and enable').click();
  await setup.waitFor({ state: 'hidden' });
  assert.equal(await factor.isChecked(), true);

  await input(user, 'Management password').fill(changed);
  await button(user, 'Sign in').click();
  const challenge = dialog(user, 'Two-step verification');
  const recovery = challenge.locator('details');
  const recoveryTitle = recovery.locator('summary');
  const recoveryWidth = (await recovery.boundingBox()).width;
  await recoveryTitle.click({ position: { x: recoveryWidth - 6, y: 8 } });
  assert.equal(await recovery.evaluate((details) => details.open), true);
  await recoveryTitle.press('Enter');
  assert.equal(await recovery.evaluate((details) => details.open), false);
  await input(challenge, 'Verification code').fill(authenticatorCode(key, date));
  await button(challenge, 'Verify and sign in').click();
  await challenge.getByRole('alert').waitFor();
  await user.clock.setSystemTime(new Date(date + 30000));
  await input(challenge, 'Verification code').fill(authenticatorCode(key, date + 30000));
  await button(challenge, 'Verify and sign in').click();
  await user.getByRole('button', { name: 'Mock environment' }).waitFor();
  await admin.clock.setSystemTime(new Date(date + 60000));
  await factor.click();
  const disable = dialog(admin, 'Turn off two-step verification');
  await input(disable, 'Current management password').fill(changed);
  await input(disable, 'Verification code').fill(authenticatorCode(key, date + 60000));
  await button(disable, 'Verify and disable').click();
  await disable.waitFor({ state: 'hidden' });
  assert.equal(await factor.isChecked(), false);
  await user.getByRole('main', { name: 'Admin sign in' }).waitFor();
  await input(user, 'Management password').fill(changed);
  await button(user, 'Sign in').click();
  await user.getByRole('button', { name: 'Mock environment' }).waitFor();
  assert.deepEqual(errors, []);
});
