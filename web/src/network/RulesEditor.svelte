<script lang="ts">
  import { untrack } from 'svelte';
  import { closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete';
  import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
  import {
    bracketMatching, foldGutter, foldKeymap, indentOnInput, indentUnit,
    StreamLanguage, syntaxHighlighting,
  } from '@codemirror/language';
  import { highlightSelectionMatches, searchKeymap } from '@codemirror/search';
  import { Compartment, EditorState, StateField } from '@codemirror/state';
  import {
    crosshairCursor, Decoration, drawSelection, dropCursor, EditorView, highlightActiveLine,
    highlightActiveLineGutter, highlightSpecialChars, keymap, lineNumbers, rectangularSelection,
  } from '@codemirror/view';
  import { classHighlighter } from '@lezer/highlight';
  import { CircleCheck, CircleHelp, TriangleAlert } from '@lucide/svelte';
  import { activeLanguage, activeTheme, t } from '../settings/preferences.svelte';
  import { editorPhrases, translate } from '../i18n';
  import { ApiError, live } from '../api';
  import { writeNetwork, type Network } from '../mock/networks.svelte';
  import { consumeNoteFailure } from '../mock/faults.svelte';
  import { compileRules } from './flow';
  import { ruleDiagnostic } from './diagnostics';
  import defaultRules from './default.flow?raw';

  let { network, onsave }: { network: Network; onsave: () => void } = $props();
  let savedSource = untrack(() => network.rulesSource);
  let source = $state(savedSource ?? defaultRules);
  let error = $state<ReturnType<typeof compileRules>['error']>(null);
  let checked = $state(false);
  let sourcePending = $state(false);
  let busy = $state(false);
  let serverError = $state('');
  let editor: EditorView;
  const editing = new Compartment();
  let changedExternally = $derived(
    live ? network.rulesChanged === true : network.rulesSource !== null &&
      compileRules(network.rulesSource).policy !== compileRules(network.activeRules).policy,
  );
  let dirty = $derived(source !== network.rulesSource || changedExternally);

  const syntax = StreamLanguage.define({
    token(stream) {
      if (stream.eatSpace()) return null;
      if (stream.match(/#.*/)) return 'comment';
      if (stream.match(/(?:and|or|not)\b/i)) return 'operator';
      if (stream.match(/(?:accept|drop|break|redirect|tee|watch|cap|tag|macro|ethertype)\b/i))
        return 'keyword';
      if (stream.match(/0x[\da-f]+|\d[\w.:/-]*/i)) return 'number';
      if (stream.match(/[\w-]+/)) return 'variableName';
      stream.next();
      return 'punctuation';
    },
  });
  const diagnostic = StateField.define<ReturnType<typeof compileRules>['error']>({
    create: (state) => compileRules(state.doc.toString()).error,
    update: (previous, tr) => (tr.docChanged ? compileRules(tr.newDoc.toString()).error : previous),
    provide: (field) =>
      EditorView.decorations.compute([field], (state) => {
        const error = state.field(field);
        if (!error) return Decoration.none;
        const line = state.doc.line(error[0]);
        return Decoration.set([Decoration.line({ class: 'cm-rule-error' }).range(line.from)]);
      }),
  });

  type Appearance = { language: 'zh' | 'en'; dark: boolean };
  function mountEditor(element: HTMLElement, appearance: Appearance) {
    const display = new Compartment();
    const displayOptions = ({ language, dark }: Appearance) => [
      EditorView.darkTheme.of(dark),
      EditorState.phrases.of(editorPhrases(language)),
      EditorView.contentAttributes.of({
        'aria-label': translate(language, 'flowRulesTitle'),
        spellcheck: 'false',
      }),
    ];
    editor = new EditorView({
      parent: element,
      doc: source,
      extensions: [
        keymap.of([
          indentWithTab, ...closeBracketsKeymap, ...defaultKeymap,
          ...searchKeymap, ...historyKeymap, ...foldKeymap,
        ]),
        lineNumbers(),
        highlightActiveLineGutter(),
        highlightActiveLine(),
        highlightSpecialChars(),
        history(),
        foldGutter(),
        drawSelection(),
        dropCursor(),
        EditorState.allowMultipleSelections.of(true),
        rectangularSelection(),
        crosshairCursor(),
        highlightSelectionMatches(),
        indentOnInput(),
        bracketMatching(),
        closeBrackets(),
        indentUnit.of('  '),
        syntax,
        syntaxHighlighting(classHighlighter),
        diagnostic,
        EditorView.lineWrapping,
        EditorView.scrollMargins.of((view) => ({
          top: parseFloat(getComputedStyle(view.dom).getPropertyValue('--topbar-height')),
        })),
        editing.of([]),
        display.of(displayOptions(appearance)),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) {
            source = update.state.doc.toString();
            error = update.state.field(diagnostic);
            checked = false;
          }
        }),
      ],
    });
    error = editor.state.field(diagnostic);
    return {
      update: (value: Appearance) =>
        editor.dispatch({ effects: display.reconfigure(displayOptions(value)) }),
      destroy: () => editor.destroy(),
    };
  }

  function replaceText(text: string) {
    editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: text } });
  }

  // Bring clean editors up to date when another tab saves this network's rules.
  $effect(() => {
    const next = network.rulesSource;
    untrack(() => {
      if (next !== savedSource && source === (savedSource ?? defaultRules) && !sourcePending) {
        replaceText(next ?? defaultRules);
      }
      savedSource = next;
    });
  });

  function validate() {
    checked = true;
    if (!error) return true;
    const [lineNumber, column] = error;
    const line = editor.state.doc.line(lineNumber);
    editor.dispatch({
      selection: { anchor: Math.min(line.to, line.from + column - 1) },
      scrollIntoView: true,
    });
    editor.focus();
    return false;
  }

  async function submitRules(onlySource: boolean) {
    if (busy) return;
    busy = true;
    serverError = '';
    editor.dispatch({ effects: editing.reconfigure(EditorState.readOnly.of(true)) });
    try {
      const result = await writeNetwork('/' + network.id + (onlySource ? '/rules/source' : '/rules'), 'PUT', { source });
      sourcePending = result.partial === 'source';
      if (sourcePending) serverError = result.message ?? '';
      else onsave();
    } catch (err) {
      if (onlySource && err instanceof ApiError && err.status === 409) sourcePending = false;
      serverError = (err as Error).message;
    } finally {
      busy = false;
      editor.dispatch({ effects: editing.reconfigure(EditorState.readOnly.of(sourcePending)) });
    }
  }

  async function saveSource() {
    if (live) {
      await submitRules(true);
      return;
    }
    if (network.rulesSource !== source && consumeNoteFailure()) {
      sourcePending = true;
      editor.dispatch({ effects: editing.reconfigure(EditorState.readOnly.of(true)) });
      return;
    }
    network.rulesSource = source;
    if (sourcePending) {
      sourcePending = false;
      editor.dispatch({ effects: editing.reconfigure([]) });
    }
    onsave();
  }

  async function save() {
    if (!validate()) return;
    if (live) {
      await submitRules(false);
      return;
    }
    network.activeRules = source;
    saveSource();
  }
</script>

<section class="surface rules-card" aria-label={t('flowRules')}>
  <div class="rule-body">
    {#if sourcePending}
      <div class="rule-notice" role="alert">
        <TriangleAlert size={16} /><span>{t('rulesSourceWriteFailed')}</span>
      </div>
    {:else if changedExternally}
      <div class="rule-notice" role="status">
        <TriangleAlert size={16} /><span>{t('activePolicyChanged')}</span>
      </div>
    {/if}
    <div
      class="code-host"
      use:mountEditor={{ language: activeLanguage(), dark: activeTheme() === 'dark' }}
    ></div>
    {#if serverError}<p class="rule-feedback invalid" role="alert">{serverError}</p>{/if}
    {#if error}
      <p class="rule-feedback invalid" role="status">
        <TriangleAlert size={16} />
        <span>
          {t('errorPosition', { line: error[0], column: error[1] })} · {ruleDiagnostic(error[2])}
        </span>
      </p>
    {:else if checked && !sourcePending}
      <p class="rule-feedback success" role="status"><CircleCheck size={16} />{t('syntaxPassed')}</p>
    {/if}
  </div>
  <footer>
    <button class="btn" disabled={busy || sourcePending} onclick={validate}>{t('checkSyntax')}</button>
    <a
      class="rule-help"
      href="https://docs.zerotier.com/rules/#legacy-central-flow-rules"
      target="_blank"
      rel="noopener noreferrer"
      title={t('flowRulesHelp')}
    >
      <CircleHelp size={15} />{t('help')}
    </a>
    <div class="right-actions">
      <button
        class="btn"
        disabled={busy || sourcePending || source === defaultRules}
        onclick={() => replaceText(defaultRules)}
      >
        {t('reset')}
      </button>
      {#if sourcePending}
        <button class="btn primary" disabled={busy} onclick={saveSource}>{t('saveSource')}</button>
      {:else}
        <button class="btn primary" disabled={busy || !dirty} onclick={save}>{t('save')}</button>
      {/if}
    </div>
  </footer>
</section>

<style>
  .rules-card {
    min-width: 0;
  }
  footer,
  .right-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  footer {
    flex-wrap: wrap;
    padding: 12px 18px;
    border-top: 1px solid var(--line);
  }
  .right-actions {
    margin-inline-start: auto;
  }
  .rule-help {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-height: 34px;
    color: var(--muted);
    font-size: 12px;
    text-underline-offset: 2px;
  }
  .rule-help:hover {
    color: var(--text);
  }
  .rule-body {
    padding: 16px 18px;
  }
  .code-host {
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: 6px;
  }
  .code-host :global(.cm-editor) {
    background: var(--surface);
    color: var(--text);
    font-size: 13px;
  }
  .code-host :global(.cm-editor.cm-focused) {
    outline: 0;
  }
  .code-host:focus-within {
    border-color: var(--focus-border);
  }
  .code-host :global(.cm-scroller) {
    font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
    line-height: 1.6;
  }
  .code-host :global(.cm-content) {
    caret-color: var(--text);
  }
  .code-host :global(.cm-cursor) {
    border-left-color: var(--text);
  }
  .code-host :global(.cm-gutters) {
    background: var(--bg);
    color: var(--muted);
    border-color: var(--line);
  }
  .code-host :global(.cm-activeLine),
  .code-host :global(.cm-activeLineGutter) {
    background: var(--surface-hover);
  }
  .code-host :global(.cm-line) {
    padding: 0 9px;
  }
  .code-host :global(.tok-comment) {
    color: var(--muted);
  }
  .code-host :global(.tok-keyword) {
    color: light-dark(#00646c, #92efeb);
  }
  .code-host :global(.tok-operator) {
    color: light-dark(#982e59, #ff85ab);
  }
  .code-host :global(.tok-number) {
    color: light-dark(#70439a, #e4b9ff);
  }
  .code-host :global(.cm-line.cm-rule-error) {
    background-color: light-dark(#fce4df, #682d29);
  }
  .rule-feedback,
  .rule-notice {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    font-size: 12px;
    line-height: 1.5;
  }
  .rule-notice {
    margin-bottom: 12px;
    padding: 8px 10px;
    background: color-mix(in srgb, var(--warning) 8%, var(--panel));
    border: 1px solid color-mix(in srgb, var(--warning) 24%, var(--panel));
    border-radius: 6px;
  }
  .rule-notice :global(svg),
  .rule-feedback :global(svg) {
    flex: none;
  }
  .rule-feedback {
    margin: 10px 0 0;
  }
  .rule-feedback.invalid {
    color: var(--danger);
  }
  .rule-feedback.success {
    color: var(--success);
  }
</style>
