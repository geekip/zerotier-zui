import { activeLanguage } from './settings/preferences.svelte';

export const live = import.meta.env.MODE === 'production' && import.meta.env.VITE_ZUI_MOCK !== '1';

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

export async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const headers = new Headers({ 'Accept-Language': activeLanguage() });
  if (body !== undefined) headers.set('Content-Type', 'application/json');
  const response = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (response.status === 204) return undefined as T;
  const json = response.headers.get('content-type')?.includes('application/json');
  const result = json ? await response.json() : await response.text();
  if (!response.ok) {
    if (response.status === 401 && result?.code === 'unauthorized') {
      window.dispatchEvent(new Event('zui-session-ended'));
    }
    throw new ApiError(response.status, result?.code || '', result?.error || response.statusText);
  }
  return result as T;
}
