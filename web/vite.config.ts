import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig, loadEnv } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import en from './src/i18n/en';
import zh from './src/i18n/zh';

export default defineConfig(({ mode }) => ({
  resolve: {
    alias: {
      '@zui/state': fileURLToPath(
        new URL(
          mode === 'production' && loadEnv(mode, process.cwd()).VITE_ZUI_MOCK !== '1'
            ? './src/settings/live-state.svelte.ts'
            : './src/settings/mock-state.svelte.ts',
          import.meta.url,
        ),
      ),
    },
  },
  plugins: [
    svelte(),
    {
      name: 'zerotier-server-rules',
      apply: 'build',
      generateBundle() {
        const diagnostics: Record<string, string> = {};
        for (const key of Object.keys(en) as (keyof typeof en)[]) {
          if (key.startsWith('compiler.') || key === 'unknownMatchType') {
            diagnostics[en[key]] = zh[key];
          }
        }
        const files = {
          'rule-compiler.js': readFileSync(new URL(import.meta.resolve('zerotier-rule-compiler/rule-compiler.js'))),
          'default.flow': readFileSync(new URL('./src/network/default.flow', import.meta.url)),
          'diagnostics.zh.json': JSON.stringify(diagnostics),
        };
        for (const [name, source] of Object.entries(files)) {
          this.emitFile({ type: 'asset', fileName: `rules/${name}`, source });
        }
      },
    },
  ],
  // Pre-bundle dependencies used by the detail view and settings before the first visit.
  optimizeDeps: {
    include: [
      '@codemirror/search',
      '@codemirror/autocomplete',
      '@codemirror/state',
      '@codemirror/view',
      '@codemirror/language',
      '@codemirror/commands',
      '@lezer/highlight',
      'qrcode',
      'clipboard-copy',
      'zerotier-rule-compiler/rule-compiler.js',
    ],
  },
}));
