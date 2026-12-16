import ipaddr from 'ipaddr.js';
import { api, live } from '../api';
import defaultRules from '../network/default.flow?raw';

export interface Member {
  id: string;
  name: string;
  authorized: boolean | null;
  bridge: boolean;
  autoIp: boolean;
  ips: string[];
  vMajor?: number | null;
  vMinor?: number | null;
  vRev?: number | null;
}

interface Peer {
  latency: number;
  version: string;
  versionMajor: number;
  paths: { address: string; active: boolean; preferred: boolean }[];
}

export interface Observation {
  status: 'controller' | 'lan' | 'wan' | 'relay' | 'offline' | 'unknown';
  version: string;
  physicalIp: string;
  latency: number | null;
}

export interface Network {
  id: string;
  name: string;
  description: string;
  private: boolean;
  icon: string;
  routes: { target: string; via: string }[];
  pools: { start: string; end: string }[];
  v4: boolean;
  v6: boolean;
  rfc4193: boolean;
  sixplane: boolean;
  mtu: number;
  dnsDomain: string;
  dnsServers: string[];
  multicastLimit: number;
  broadcast: boolean;
  rulesSource: string | null;
  activeRules: string;
  rulesChanged?: boolean;
  members: Member[];
}

const storageKey = 'zui.mock.networks.v1';
const controllerId = 'a84ac5c10f';
export const mockDaemonVersion = '1.16.0';

function emptyNetwork(id: string, name: string, description: string, isPrivate: boolean): Network {
  return {
    id, name, description, private: isPrivate, icon: 'network',
    routes: [], pools: [], v4: false, v6: false, rfc4193: false, sixplane: false,
    mtu: 2800, dnsDomain: 'home.arpa', dnsServers: [], multicastLimit: 32,
    broadcast: true, rulesSource: defaultRules, activeRules: defaultRules, members: [],
  };
}

function fixtures() {
  const peers: Record<string, Peer> = {};
  const samples = [
    { name: 'Production Mesh', group: 'prod', subnet: 24, count: 8, online: 7, icon: 'server' },
    { name: 'Home Lab', group: 'home', subnet: 42, count: 5, online: 3, icon: 'house' },
    { name: 'Edge Fleet', group: 'edge', subnet: 80, count: 6, online: 5, icon: 'antenna' },
    { name: 'Studio VPN', group: 'studio', subnet: 16, count: 4, online: 2, icon: 'boxes' },
    { name: 'Sandbox', group: 'lab', subnet: 99, count: 2, online: 1, icon: 'flask' },
  ];
  const networks = samples.map((sample, index) => {
    const network = emptyNetwork(controllerId + (0x1001 + index).toString(16).padStart(6, '0'), sample.name, '', index !== 4);
    const prefix = `10.${sample.subnet}.0`;
    network.icon = sample.icon;
    network.routes = [{ target: `${prefix}.0/24`, via: '' }];
    network.v4 = true;
    network.pools = [{ start: `${prefix}.10`, end: `${prefix}.250` }];
    if (index === 4) network.rulesSource = null;
    if (index === 2) network.activeRules = 'drop;';
    network.members = Array.from({ length: sample.count }, (_, m): Member => {
      const online = m < sample.online;
      const id = m === 0 ? controllerId : (0xbe11000000 + index * 256 + m).toString(16);
      if (online && m > 0) {
        const relay = m % 4 === 0;
        const ip = m % 3 === 0 ? `192.0.2.${20 + index * 10 + m}` : `192.168.${sample.subnet}.${20 + m}`;
        peers[id] = {
          latency: relay ? -1 : 5 + m * 7, versionMajor: relay ? -1 : 1,
          version: relay ? '' : m % 2 === 0 ? '1.14.2' : '1.16.0',
          paths: relay ? [] : [{ address: ip + '/9993', active: true, preferred: true }],
        };
      }
      return {
        id,
        name: m === 0 ? 'controller' : `${sample.group}-${['gateway','workstation','build','worker','storage','edge','backup'][m - 1]}`,
        authorized: m === 0 || online || !network.private, bridge: false, autoIp: true,
        ips: online || m === 0 ? [`${prefix}.${10 + m}`] : [],
        ...(!online && m === sample.count - 1 ? { vMajor: 1, vMinor: 14, vRev: 2 } : {}),
      };
    });
    return network;
  });
  return { networks, peers };
}

// Only controller member fields cross the storage boundary.
function readNetworks(serialized: string): Network[] {
  const result: Network[] = JSON.parse(serialized);
  for (const network of result) {
    network.members = network.members.map(({ id, name, authorized, bridge, autoIp, ips, vMajor, vMinor, vRev }) =>
      ({ id, name, authorized, bridge, autoIp, ips, vMajor, vMinor, vRev }));
  }
  return result;
}

const demo = live ? { networks: [], peers: {} as Record<string, Peer> } : fixtures();
const previous = !live && localStorage.getItem(storageKey);
export const networks = $state<Network[]>(previous ? readNetworks(previous) : demo.networks);
export const observations = $state({ available: !live, peers: demo.peers, version: live ? '' : mockDaemonVersion });
export const networkRead = $state({ ready: !live, error: '' });
let readSequence = 0;

export function clearLiveNetworks() {
  readSequence++;
  networks.length = 0;
  Object.assign(observations, { available: false, peers: {}, version: '' });
  Object.assign(networkRead, { ready: false, error: '' });
}

export async function refreshNetworks() {
  const current = ++readSequence;
  try {
    const snapshot = await api<{
      networks: Network[]; available: boolean; peers: Record<string, Peer>; version: string;
    }>('/api/networks');
    if (current !== readSequence) return;
    networks.splice(0, networks.length, ...snapshot.networks);
    Object.assign(observations, { available: snapshot.available, peers: snapshot.peers, version: snapshot.version });
    networkRead.error = '';
  } catch (error) {
    if (current === readSequence) networkRead.error = (error as Error).message;
  } finally {
    if (current === readSequence) networkRead.ready = true;
  }
}

export async function writeNetwork(path: string, method: string, body?: unknown) {
  const result = await api<{ id: string; partial?: 'description' | 'source' | 'metadata'; message?: string }>(
    '/api/networks' + path, method, body,
  );
  await refreshNetworks();
  return result;
}

export function replaceDemoNetworks(empty: boolean) {
  const demo = fixtures();
  networks.splice(0, networks.length, ...(empty ? [] : demo.networks));
  observations.peers = empty ? {} : demo.peers;
  observations.available = true;
}

export function persistNetworkChanges() {
  if (live) return;
  $effect(() => {
    const value = JSON.stringify(networks);
    if (localStorage.getItem(storageKey) !== value) localStorage.setItem(storageKey, value);
  });
  $effect(() => {
    function updated(event: StorageEvent) {
      if (event.key === storageKey && event.newValue) {
        networks.splice(0, networks.length, ...readNetworks(event.newValue));
      }
    }
    window.addEventListener('storage', updated);
    return () => window.removeEventListener('storage', updated);
  });
}

export function addNetwork(name: string, description: string, isPrivate: boolean) {
  let id: string;
  do {
    const bytes = crypto.getRandomValues(new Uint8Array(3));
    id = controllerId + [...bytes].map((v) => v.toString(16).padStart(2, '0')).join('');
  } while (networks.some((net) => net.id === id));
  networks.unshift(emptyNetwork(id, name.trim(), description.trim(), isPrivate));
  return id;
}

export function removeNetwork(id: string) {
  const index = networks.findIndex((n) => n.id === id);
  if (index >= 0) networks.splice(index, 1);
}

export function shareLink(id: string) {
  return 'https://joinzt.com/addnetwork?nwid=' + id + '&v=1';
}

export function directCidrs(network: Network) {
  return network.routes.filter((route) => !route.via && !route.target.includes(':')).map((route) => route.target);
}

export function observeMember(networkId: string, nodeId: string): Observation {
  const absent = { physicalIp: '', latency: null, version: '' };
  if (networkId.startsWith(nodeId)) return { ...absent, status: 'controller', version: observations.version };
  if (!observations.available) return { ...absent, status: 'unknown' };
  const peer = observations.peers[nodeId];
  if (!peer) return { ...absent, status: 'offline' };
  const path = peer.paths.find(p => p.active && p.preferred) ?? peer.paths.find(p => p.active);
  const physicalIp = path?.address.split('/')[0] ?? '';
  const relay = peer.latency === -1 || peer.versionMajor === -1;
  const local = peer.paths.some(p => {
    const range = ipaddr.parse(p.address.split('/')[0]).range();
    return ['private', 'uniqueLocal', 'loopback', 'linkLocal'].includes(range);
  });
  return {
    physicalIp,
    latency: peer.latency > 0 ? peer.latency : null,
    status: relay ? 'relay' : local ? 'lan' : 'wan',
    version: peer.versionMajor < 0 ? '' : peer.version,
  };
}

export function onlineCount(network: Network) {
  return network.members.filter(member => {
    const { status } = observeMember(network.id, member.id);
    return status !== 'offline' && status !== 'unknown';
  }).length;
}
