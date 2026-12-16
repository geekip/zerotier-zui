import en from '../i18n/en';
import { t } from '../settings/state.svelte';
import type { MessageKey } from '../i18n';

// The upstream compiler returns English diagnostics. Match them against the original catalog.
const keys = new Map<string, MessageKey>(
  (Object.keys(en) as MessageKey[])
    .filter((key) => key.startsWith('compiler.'))
    .map((key) => [en[key], key]),
);

export function ruleDiagnostic(message: string): string {
  const match = /^Unrecognized match type "(.+)"\.$/.exec(message);
  if (match) return t('unknownMatchType', { name: match[1] });
  const key = keys.get(message);
  return key ? t(key) : message;
}
