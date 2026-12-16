import { translate, type MessageKey, type MessageValues } from '../i18n';

export type Theme = 'auto' | 'light' | 'dark';
export type Language = 'auto' | 'zh' | 'en';

const themeKey = 'zui.theme';
const languageKey = 'zui.language';
const readTheme = () => (localStorage.getItem(themeKey) as Theme | null) ?? 'auto';
const readLanguage = () => (localStorage.getItem(languageKey) as Language | null) ?? 'auto';
const colorScheme = matchMedia('(prefers-color-scheme: dark)');
const system = $state({ dark: colorScheme.matches, language: navigator.language });

export const preferences = $state({ theme: readTheme(), language: readLanguage() });

export function activeTheme(): 'light' | 'dark' {
  return preferences.theme === 'auto' ? (system.dark ? 'dark' : 'light') : preferences.theme;
}

export function activeLanguage(): 'zh' | 'en' {
  if (preferences.language !== 'auto') return preferences.language;
  return system.language.toLowerCase().startsWith('zh') ? 'zh' : 'en';
}

export function t(key: MessageKey, values?: MessageValues): string {
  return translate(activeLanguage(), key, values);
}

function applyAppearance() {
  const theme = activeTheme();
  const root = document.documentElement;
  root.dataset.theme = theme;
  root.style.colorScheme = theme;
  const browserBar = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (browserBar) browserBar.content = getComputedStyle(root).getPropertyValue('--surface').trim();
  root.lang = activeLanguage() === 'zh' ? 'zh-CN' : 'en';
}

export function setTheme(theme: Theme) {
  localStorage.setItem(themeKey, theme);
  preferences.theme = theme;
  applyAppearance();
}

export function setLanguage(language: Language) {
  localStorage.setItem(languageKey, language);
  preferences.language = language;
  applyAppearance();
}

// Older previews stored these two preferences in the mock service configuration.
export function importSettingsPreferences(theme?: Theme, language?: Language) {
  if (theme && localStorage.getItem(themeKey) === null) setTheme(theme);
  if (language && localStorage.getItem(languageKey) === null) setLanguage(language);
}

colorScheme.addEventListener('change', (event) => {
  system.dark = event.matches;
  applyAppearance();
});
window.addEventListener('languagechange', () => {
  system.language = navigator.language;
  applyAppearance();
});
window.addEventListener('storage', (event) => {
  if (event.storageArea !== localStorage) return;
  if (event.key !== themeKey && event.key !== languageKey && event.key !== null) return;
  preferences.theme = readTheme();
  preferences.language = readLanguage();
  applyAppearance();
});

applyAppearance();
