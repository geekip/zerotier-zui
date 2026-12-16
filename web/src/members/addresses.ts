import ipaddr from 'ipaddr.js';
import type { Member, Network } from '../mock/networks.svelte';

export function parseMemberIp(input: string): string | null {
  const value = input.trim();
  if (value.includes('%')) return null;
  if (ipaddr.IPv4.isValidFourPartDecimal(value) || ipaddr.IPv6.isValid(value)) {
    return ipaddr.parse(value).toString();
  }
  return null;
}

export function generatedIps(network: Network, member: Member): string[] {
  if (!member.autoIp || (!network.rfc4193 && !network.sixplane)) return [];
  const addresses: string[] = [];
  const format = (hex: string) => ipaddr.IPv6.parse(hex.match(/.{4}/g)!.join(':')).toString();
  if (network.rfc4193) addresses.push(format('fd' + network.id + '9993' + member.id));
  if (network.sixplane) {
    const high = Number.parseInt(network.id.slice(0, 8), 16);
    const low = Number.parseInt(network.id.slice(8), 16);
    const prefix = ((high ^ low) >>> 0).toString(16).padStart(8, '0');
    addresses.push(format('fc' + prefix + member.id + '000000000001'));
  }
  return addresses;
}

export function newMember(id: string): Member {
  return { id, name: '', ips: [], authorized: false, bridge: false, autoIp: true };
}
