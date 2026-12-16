import { api, live } from '../api';
import ipaddr from 'ipaddr.js';
import { controlZeroTier } from './state.svelte';
export const sampleIdentity = 'a09acf0273:0:' + 'a17f03bc1f63a557ba2710423bb46781'.repeat(4);
export interface Root {
  identity: string;
  endpoints: string[];
}
export interface World {
  format?: 'ZUI-MOCK-PLANET';
  official?: boolean;
  id: string;
  timestamp: number;
  roots: Root[];
}

const key = 'zui.mock.planet.v1';
const previous = live ? null : localStorage.getItem(key);
export const planet = $state<{ world: World | null; localIdentity: string }>({ world: previous ? JSON.parse(previous) : null, localIdentity: '' });
export async function loadPlanet() {
  if (live) Object.assign(planet, await api<{world: World | null; localIdentity: string}>('/api/planet'));
}
if (!live) window.addEventListener('storage', (e) => {
  if (e.key === key || e.key === null) planet.world = e.newValue ? JSON.parse(e.newValue) : null;
});
export function validEndpoint(value: string) {
  const match = /^(.+)\/(\d+)$/.exec(value.trim());
  return !!match && ipaddr.isValid(match[1]) && Number(match[2]) >= 1 && Number(match[2]) <= 65535;
}
export async function generateWorld(roots: Root[], restartFails: boolean) {
  if (live) {
    const result = await api<{world: World; restartError?: string}>('/api/planet', 'POST', {roots});
    planet.world = result.world;
    return result.restartError ?? '';
  }
  const [id] = crypto.getRandomValues(new Uint32Array(1));
  const world: World = {
    format: 'ZUI-MOCK-PLANET',
    id: planet.world?.id ?? id.toString(16).padStart(8, '0'),
    timestamp: Math.max(Date.now(), (planet.world?.timestamp ?? 0) + 1),
    roots,
  };
  localStorage.setItem(key, JSON.stringify(world));
  planet.world = world;
  await controlZeroTier(restartFails ? 'stop' : 'restart');
  return '';
}
export function publicUrl(world: World) {
  if (live) return new URL('/planet', location.origin).href;
  const url = new URL(location.href);
  url.search = '';
  url.searchParams.set('world', btoa(JSON.stringify(world)));
  url.hash = '/mock-planet';
  return url.toString();
}
export function sharedWorld(): World | null {
  const value = new URLSearchParams(location.search).get('world');
  if (!value) return planet.world;
  try {
    const data = JSON.parse(atob(value));
    if (
      data.format === 'ZUI-MOCK-PLANET' &&
      typeof data.id === 'string' &&
      Number.isSafeInteger(data.timestamp) &&
      Array.isArray(data.roots) &&
      data.roots.every(
        (r: Root) =>
          typeof r.identity === 'string' &&
          Array.isArray(r.endpoints) &&
          r.endpoints.every((v) => typeof v === 'string'),
      )
    )
      return planet.world?.id === data.id && planet.world && planet.world.timestamp >= data.timestamp
        ? planet.world
        : data;
  } catch {
    return null;
  } // Shared links may be truncated or pasted incorrectly.
  return null;
}
export function downloadWorld(world: World) {
  const file = new Blob(['ZUI-MOCK-PLANET\u0000', JSON.stringify(world)], {
    type: 'application/octet-stream',
  });
  const url = URL.createObjectURL(file);
  const link = document.createElement('a');
  link.href = url;
  link.download = 'planet';
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
