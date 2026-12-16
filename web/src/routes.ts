export type NetworkTab = 'nodes' | 'configuration' | 'rules';

export type Route =
  | { kind: 'home' | 'login' | 'planet' | 'not-found' }
  | { kind: 'network'; id: string; tab: NetworkTab };

export function networkPath(id: string, tab: NetworkTab = 'nodes') {
  return `/network/${id}/${tab}`;
}

export function readRoute({ pathname, hash }: Pick<Location, 'pathname' | 'hash'>, mock: boolean): Route {
  if (mock && hash === '#/mock-planet') return { kind: 'planet' };
  if (pathname === '/') return { kind: 'home' };
  if (pathname === '/login') return { kind: 'login' };
  const network = /^\/network\/([0-9a-fA-F]{16})\/(nodes|configuration|rules)\/?$/.exec(pathname);
  if (network) return { kind: 'network', id: network[1].toLowerCase(), tab: network[2] as NetworkTab };
  return { kind: 'not-found' };
}
