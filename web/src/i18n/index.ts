import en from './en';
import zh from './zh';

export type MessageKey = keyof typeof en;
export type MessageValues = Record<string, string | number>;

const catalogs = { en, zh };

export function translate(language: keyof typeof catalogs, key: MessageKey, values?: MessageValues) {
  const message = catalogs[language][key];
  return values ? message.replace(/\{(\w+)\}/g, (_, name: string) => String(values[name])) : message;
}

const editorKeys = (Object.keys(en) as MessageKey[]).filter((key) => key.startsWith('editor.'));
export function editorPhrases(language: keyof typeof catalogs) {
  return Object.fromEntries(editorKeys.map((key) => [en[key], catalogs[language][key]]));
}
