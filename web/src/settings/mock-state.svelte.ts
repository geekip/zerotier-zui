import { importSettingsPreferences, type Theme, type Language } from './preferences.svelte';
import { hmac } from '@noble/hashes/hmac';
import { sha1 } from '@noble/hashes/sha1';
import { sha256 } from '@noble/hashes/sha256';
import { bytesToHex } from '@noble/hashes/utils';
import { version } from '../../package.json';

export { activeLanguage, t } from './preferences.svelte';
export const demoPassword = 'ZUI-demo-2026';
const configKey = 'zui.mock.settings.v1';
const securityKey = 'zui.mock.security.v1';
const sessionKey = 'zui.mock.session.v1';
const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
const encoder = new TextEncoder();

import { defaults, type Settings } from './common';
export { defaults, makeSecret } from './common';
export async function initializeSession() {}
export async function refreshSettings() {}
const defaultSecurity = {
  passwordHash: bytesToHex(sha256(encoder.encode(demoPassword))),
  passwordChanged: false,
  totpSecret: '',
  lastStep: -1,
  revision: 0,
};
function stored<T>(key: string, initial: T): T {
  const value = localStorage.getItem(key);
  return value ? { ...initial, ...JSON.parse(value) } : { ...initial };
}
function readSettings(): Settings {
  const { theme, language, zuiVersion, ...config } = stored<Settings & { theme?: Theme; language?: Language }>(
    configKey,
    defaults,
  );
  if (theme !== undefined || language !== undefined) {
    importSettingsPreferences(theme, language);
    localStorage.setItem(configKey, JSON.stringify(config));
  }
  return { ...config, zuiVersion: 'v' + version };
}

export const settings = $state(readSettings());
const security = $state(stored(securityKey, defaultSecurity));
export const auth = $state({ signedIn: false, expires: 0, revision: 0 });
let challenge: { expires: number; revision: number } | undefined;
let expiration: number | undefined;

export function saveSettings(patch: Partial<Omit<Settings, 'zuiVersion'>>) {
  Object.assign(settings, readSettings(), patch);
  const { zuiVersion, ...config } = settings;
  localStorage.setItem(configKey, JSON.stringify(config));
  document.title = settings.title;
}
export const twoFactorEnabled = () => !!security.totpSecret;
export const demoAvailable = () =>
  !security.passwordChanged &&
  security.passwordHash === defaultSecurity.passwordHash &&
  !security.totpSecret;
export function logout() {
  clearTimeout(expiration);
  sessionStorage.removeItem(sessionKey);
  challenge = undefined;
  Object.assign(auth, { signedIn: false, expires: 0, revision: 0 });
}
function checkSession() {
  clearTimeout(expiration);
  if (!auth.signedIn) return;
  const remaining = auth.expires - Date.now();
  if (remaining <= 0 || auth.revision !== security.revision || !settings.zuiRunning) {
    logout();
  } else {
    expiration = window.setTimeout(checkSession, remaining);
  }
}
function saveSession(expires: number) {
  Object.assign(auth, { signedIn: true, expires, revision: security.revision });
  sessionStorage.setItem(sessionKey, JSON.stringify({ expires, revision: security.revision }));
  checkSession();
}
function issueSession() {
  challenge = undefined;
  saveSession(Date.now() + settings.sessionHours * 3600_000);
}
function passwordMatches(password: string) {
  return bytesToHex(sha256(encoder.encode(password))) === security.passwordHash;
}
function saveSecurity(patch: Partial<typeof defaultSecurity>, revokeOthers: boolean) {
  Object.assign(security, stored(securityKey, defaultSecurity), patch);
  if (revokeOthers) security.revision++;
  localStorage.setItem(securityKey, JSON.stringify(security));
  if (revokeOthers && auth.signedIn) saveSession(auth.expires);
}
export function loginWithPassword(password: string): 'ok' | 'totp' | 'invalid' {
  if (!settings.zuiRunning || !passwordMatches(password)) return 'invalid';
  if (security.totpSecret) {
    challenge = { expires: Date.now() + 120_000, revision: security.revision };
    return 'totp';
  }
  issueSession();
  return 'ok';
}
function codeAt(secret: string, step: number) {
  const key = new Uint8Array(Math.floor((secret.length * 5) / 8));
  let bits = 0,
    value = 0,
    index = 0;
  for (const c of secret) {
    value = (value << 5) | alphabet.indexOf(c);
    bits += 5;
    if (bits >= 8) {
      bits -= 8;
      key[index++] = value >>> bits;
    }
  }
  const counter = new Uint8Array(8);
  new DataView(counter.buffer).setBigUint64(0, BigInt(step));
  const hash = hmac(sha1, key, counter);
  const offset = hash[hash.length - 1] & 15;
  const number = new DataView(hash.buffer, hash.byteOffset).getUint32(offset) & 0x7fffffff;
  return String(number % 1_000_000).padStart(6, '0');
}
function verify(secret: string, code: string, lastStep: number) {
  const step = Math.floor(Date.now() / 30_000);
  return [step, step - 1, step + 1].find(
    (candidate) => candidate > lastStep && codeAt(secret, candidate) === code.trim(),
  );
}
export function loginWithCode(code: string): 'ok' | 'expired' | 'invalid' {
  if (
    !challenge ||
    !settings.zuiRunning ||
    challenge.revision !== security.revision ||
    challenge.expires <= Date.now()
  ) {
    challenge = undefined;
    return 'expired';
  }
  const step = verify(security.totpSecret, code, security.lastStep);
  if (step === undefined) return 'invalid';
  saveSecurity({ lastStep: step }, false);
  issueSession();
  return 'ok';
}
export function updatePassword(current: string, next: string) {
  if (!auth.signedIn || !passwordMatches(current) || !next.trim()) return false;
  saveSecurity(
    { passwordHash: bytesToHex(sha256(encoder.encode(next))), passwordChanged: true },
    true,
  );
  return true;
}
export function setFactor(
  current: string,
  code: string,
  newSecret: string,
): 'ok' | 'password' | 'code' {
  if (!auth.signedIn || !passwordMatches(current)) return 'password';
  const secret = newSecret || security.totpSecret;
  if (!secret) return 'code';
  const step = verify(secret, code, newSecret ? -1 : security.lastStep);
  if (step === undefined) return 'code';
  saveSecurity({ totpSecret: newSecret, lastStep: newSecret ? step : -1 }, true);
  return 'ok';
}
export function controlZui(action: 'stop' | 'restart' | 'start') {
  if (action !== 'start' && !auth.signedIn) return;
  saveSecurity({}, true);
  if (action === 'stop') saveSettings({ zuiRunning: false });
  else saveSettings({ zuiRunning: true, activeWebPort: settings.webPort });
  logout();
}
export function controlZeroTier(action: 'stop' | 'restart' | 'start') {
  if (!auth.signedIn) return;
  if (action === 'stop') saveSettings({ ztRunning: false });
  else saveSettings({ ztRunning: true, activeZtPort: settings.ztPort });
}

window.addEventListener('storage', (e) => {
  if (e.key === configKey || e.key === null) {
    Object.assign(settings, readSettings());
    document.title = settings.title;
  }
  if (e.key === securityKey || e.key === null)
    Object.assign(security, stored(securityKey, defaultSecurity));
  checkSession();
});
document.addEventListener('visibilitychange', checkSession);
const previous = sessionStorage.getItem(sessionKey);
if (previous) {
  Object.assign(auth, JSON.parse(previous), { signedIn: true });
  checkSession();
}
document.title = settings.title;
const entry = new URL(location.href);
if (entry.searchParams.get('demo') === '1') {
  entry.searchParams.delete('demo');
  history.replaceState(null, '', entry);
  if (!auth.signedIn && demoAvailable()) loginWithPassword(demoPassword);
}
