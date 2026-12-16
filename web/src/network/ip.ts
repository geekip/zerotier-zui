import ipaddr from 'ipaddr.js';

export function familyOf(address: string): 4 | 6 | undefined {
  if (ipaddr.IPv4.isValidFourPartDecimal(address)) return 4;
  if (!address.includes('%') && ipaddr.IPv6.isValid(address)) return 6;
}

export function canonicalIP(address: string): string {
  return ipaddr.parse(address).toString();
}

export function orderedRange(start: string, end: string): boolean {
  const left = ipaddr.parse(start).toByteArray();
  const right = ipaddr.parse(end).toByteArray();
  for (let i = 0; i < left.length; i++) {
    if (left[i] !== right[i]) return left[i] < right[i];
  }
  return true;
}

export function networkPrefix(value: string): string | undefined {
  const match = /^([^/]+)\/(\d{1,3})$/.exec(value);
  if (!match) return;
  const family = familyOf(match[1]);
  const prefix = Number(match[2]);
  if (!family || prefix > (family === 4 ? 32 : 128)) return;
  const cidr = `${match[1]}/${prefix}`;
  const network = family === 4
    ? ipaddr.IPv4.networkAddressFromCIDR(cidr)
    : ipaddr.IPv6.networkAddressFromCIDR(cidr);
  return `${network.toString()}/${prefix}`;
}
