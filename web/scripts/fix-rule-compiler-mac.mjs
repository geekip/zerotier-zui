import { readFileSync, writeFileSync } from 'node:fs';

const file = new URL(import.meta.resolve('zerotier-rule-compiler/rule-compiler.js'));
const { version } = JSON.parse(readFileSync(new URL('package.json', file), 'utf8'));
if (version !== '1.2.2-2') throw new Error(`Review the MAC fix for zerotier-rule-compiler ${version}`);

// The output length includes the colons already written between octets.
const original = '((m2.length & 1) === 0)';
const fixed = '(m2.length % 3 === 2) /* ZUI fixed MAC octet separators on 2026-12-15. */';
const source = readFileSync(file, 'utf8');
if (!source.includes(fixed)) {
  if (!source.includes(original)) throw new Error('Expected MAC formatter in zerotier-rule-compiler 1.2.2-2');
  writeFileSync(file, source.replace(original, fixed));
}
