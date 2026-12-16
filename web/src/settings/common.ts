export const defaults = {
  title: 'ZUI',
  webPort: 8080,
  activeWebPort: 8080,
  sessionHours: 12,
  ztPath: '/usr/sbin/zerotier-one',
  ztHome: '/var/lib/zerotier-one',
  ztPort: 9993,
  activeZtPort: 9993,
  ztRunning: true,
  zuiRunning: true,
  zuiVersion: '',
  ztState: 'running' as 'running' | 'stopped' | 'unknown',
  ztVersion: '',
  ztError: '',
};
export type Settings = typeof defaults;

export function makeSecret() {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  const bytes = crypto.getRandomValues(new Uint8Array(20));
  let bits = 0,
    value = 0,
    result = '';
  for (const byte of bytes) {
    value = (value << 8) | byte;
    bits += 8;
    while (bits >= 5) {
      bits -= 5;
      result += alphabet[(value >>> bits) & 31];
    }
  }
  return result;
}
