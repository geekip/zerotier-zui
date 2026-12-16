import { api, ApiError } from '../api';
import { defaults, type Settings } from './common';
export { defaults, makeSecret } from './common';
export { activeLanguage, t } from './preferences.svelte';

export const settings = $state<Settings>({ ...defaults });
export const auth = $state({ signedIn: false, expires: 0, error: '', restartUrl: '' });
let secondFactor = $state(false);
let deadline: number;
export const twoFactorEnabled = () => secondFactor;
export const demoAvailable = () => false;
export const demoPassword = '';

function endSession() {
  clearTimeout(deadline);
  Object.assign(auth, { signedIn: false, expires: 0 });
  secondFactor = false;
}
window.addEventListener('zui-session-ended', endSession);

export async function refreshSettings() {
  const values = await api<Settings>('/api/settings');
  Object.assign(settings, values);
  document.title = settings.title;
}
type Session = { expires: number; twoFactor: boolean };
function authenticated(session: Session) {
  clearTimeout(deadline);
  secondFactor = session.twoFactor;
  Object.assign(auth, { signedIn: true, expires: session.expires, error: '' });
  deadline = window.setTimeout(endSession, Math.max(0, session.expires - Date.now()));
}
export async function initializeSession() {
  try {
    const session = await api<Session & { signedIn: boolean; title: string }>('/api/session');
    settings.title = document.title = session.title;
    if (session.signedIn) {
      await refreshSettings();
      authenticated(session);
    } else endSession();
  } catch (err) {
    auth.error = (err as Error).message;
  }
}
export async function logout() {
  await api('/api/logout', 'POST');
  endSession();
}
async function login(body: { password: string } | { code: string }) {
  const result = await api<Session & { result: 'ok' | 'totp' }>('/api/login', 'POST', body);
  if (result.result === 'ok') {
    await refreshSettings();
    authenticated(result);
  }
  return result.result;
}
export async function loginWithPassword(password: string) {
  try {
    return await login({ password });
  } catch (err) {
    if (err instanceof ApiError && err.code === 'invalid_password') return 'invalid';
    throw err;
  }
}
export async function loginWithCode(code: string) {
  try {
    return await login({ code });
  } catch (err) {
    if (err instanceof ApiError && err.code === 'challenge_expired') return 'expired';
    if (err instanceof ApiError && err.code === 'invalid_code') return 'invalid';
    throw err;
  }
}
export async function updatePassword(current: string, next: string) {
  try {
    await api('/api/security/password', 'POST', { current, next });
    return true;
  } catch (err) {
    if (err instanceof ApiError && err.code === 'invalid_password') return false;
    throw err;
  }
}
export async function setFactor(current: string, code: string, secret: string) {
  try {
    await api('/api/security/factor', 'POST', { current, code, secret });
    secondFactor = !!secret;
    return 'ok';
  } catch (err) {
    if (err instanceof ApiError && err.code === 'invalid_password') return 'password';
    if (err instanceof ApiError && err.code === 'invalid_code') return 'code';
    throw err;
  }
}
export async function saveSettings(patch: Partial<Settings>) {
  const { title, webPort, sessionHours, ztPath, ztHome, ztPort } = { ...settings, ...patch };
  Object.assign(
    settings,
    await api<Settings>('/api/settings', 'PUT', {
      title,
      webPort,
      sessionHours,
      ztPath,
      ztHome,
      ztPort,
    }),
  );
  document.title = settings.title;
}
export async function controlZeroTier(action: 'start' | 'stop' | 'restart') {
  Object.assign(settings, await api<Settings>('/api/services/zerotier/' + action, 'POST', {}));
}
export async function controlZui(action: 'start' | 'stop' | 'restart') {
  await api('/api/services/zui/' + action, 'POST', {});
  settings.zuiRunning = false;
  endSession();
  if (action === 'restart') {
    const url = new URL('/', location.origin);
    url.port = String(settings.webPort);
    auth.restartUrl = url.toString();
  }
}
