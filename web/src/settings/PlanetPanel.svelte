<script lang="ts">
  import { onMount } from 'svelte';
  import copyText from 'clipboard-copy';
  import { live } from '../api';
  import type { MessageKey } from '../i18n';
  import {
    Globe2,
    Copy,
    Download,
    File,
    Settings2,
    Plus,
    Trash2,
    Check,
    CircleAlert,
  } from '@lucide/svelte';
  import Modal from '../ui/Modal.svelte';
  import { consumePlanetFailure } from '../mock/faults.svelte';
  import { t, settings, activeLanguage, refreshSettings } from './state.svelte';
  import { planet, loadPlanet, generateWorld, publicUrl, sampleIdentity, validEndpoint } from './planet.svelte';
  let open = $state(false),
    error = $state(''),
    feedback = $state<MessageKey | ''>('');
  let rows = $state<{ identity: string; endpoints: string }[]>([]);
  let { onservice }: { onservice: () => void } = $props();
  let serviceError = $state(false);
  let busy = $state(false), loadError = $state(''), restartError = $state('');
  onMount(() => {
    loadPlanet().catch((e: Error) => {loadError = e.message});
  });
  async function edit() {
    loadError = '';
    try { await loadPlanet(); }
    catch (e) { loadError = (e as Error).message; return; }
    rows = (planet.world?.official ? null : planet.world)?.roots.map((r) => ({
      identity: r.identity,
      endpoints: r.endpoints.join('\n'),
    })) ?? [{ identity: live ? planet.localIdentity : sampleIdentity, endpoints: live ? '' : '198.51.100.17/' + settings.activeZtPort }];
    open = true;
    error = '';
    feedback = '';
  }
  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    const roots = rows.map((r) => ({
      identity: r.identity.trim(),
      endpoints: r.endpoints
        .split(/[\n,]+/)
        .map((v) => v.trim())
        .filter(Boolean),
    }));
    for (const [i, root] of roots.entries()) {
      if (!/^[a-f0-9]{10}:0:[a-f0-9]{128}$/i.test(root.identity)) {
        error = t('invalidRootIdentity', { number: i + 1 });
        return;
      }
      if (!root.endpoints.length || root.endpoints.length > 32 || !root.endpoints.every(validEndpoint)) {
        error = t('invalidRootEndpoints');
        return;
      }
    }
    if (new Set(roots.map((r) => r.identity.split(':')[0].toLowerCase())).size !== roots.length) {
      error = t('duplicateRoot');
      return;
    }
    const failure = live ? null : consumePlanetFailure();
    if (failure === 'replace') {
      error = t('planetWriteFailed');
      return;
    }
    serviceError = failure === 'restart';
    busy = true;
    error = '';
    try {
      restartError = await generateWorld(roots, serviceError);
      serviceError = serviceError || !!restartError;
      open = false;
      feedback = serviceError ? '' : live ? 'livePlanetReplaced' : 'planetReplaced';
      if (live) {
        try { await refreshSettings(); } catch (e) { loadError = (e as Error).message; }
      }
    } catch (e) {
      error = (e as Error).message;
    } finally { busy = false; }
  }
  async function copy() {
    if (!planet.world) return;
    const url = publicUrl(planet.world);
    try {
      await copyText(url);
      feedback = 'publicLinkCopied';
    } catch {
      const field = document.querySelector<HTMLInputElement>('#planet-public-url');
      field?.focus();
      field?.select();
      feedback = 'manualPublicLinkCopy';
    }
  }
</script>

<section class="setting-box surface">
  <div class="setting-box-head">
    <span class="settings-icon"><Globe2 size={19} /></span>
    <h2>Planet</h2>
  </div>
  <div class="setting-row">
    <div>
      <strong>{t('createRootFile')}</strong>
      <p>
        {t(live ? 'livePlanetRootsHelp' : 'planetRootsHelp')}
      </p>
    </div>
    <button class="btn" onclick={edit}><Settings2 size={15} />{t('manage')}</button>
  </div>
  <div class="planet-file">
    <div class="planet-file-title">
      <File size={16} /><strong>{t('rootFileAddress')}</strong>
    </div>
    {#if planet.world}
      <p>
        <code>planet · {planet.world.id}</code> · {new Date(planet.world.timestamp).toLocaleString(
          activeLanguage(),
        )}
      </p>
      <label class="sr-only-planet" for="planet-public-url">
        {t('publicDownloadUrl')}
      </label>
      <input
        class="text-input mono"
        id="planet-public-url"
        readonly
        value={publicUrl(planet.world)}
        onclick={(e) => e.currentTarget.select()}
      />
      <div class="download-actions">
        <a class="btn" href={live ? publicUrl(planet.world) + '?lang=' + activeLanguage() : publicUrl(planet.world)} target="_blank" rel="noreferrer">
          <Download size={15} />{t('downloadFile')}
        </a><button class="btn" onclick={copy}><Copy size={15} />{t('copyPublicLink')}</button>
      </div>
    {:else if !loadError}<p>{t('noRootFile')}</p>{/if}
    {#if loadError}<p role="alert">{loadError}</p>{/if}
  </div>
  {#if serviceError && (live || !settings.ztRunning)}
    <p role="alert" class="settings-message bad">
      <CircleAlert size={15} />
      {t(live ? 'livePlanetRestartFailed' : 'planetRestartFailed')} {restartError}
    </p>
    <button class="btn recovery-link" onclick={onservice}>
      {t('openZeroTierSettings')}
    </button>
  {/if}
  {#if feedback === 'manualPublicLinkCopy'}
    <p class="settings-message bad" role="alert"><CircleAlert size={15} />{t(feedback)}</p>
  {:else if feedback}
    <p class="settings-message" role="status"><Check size={15} />{t(feedback)}</p>
  {/if}
</section>
{#if open}
  <Modal
    wide
    title={t('managePlanet')}
    description={t(live ? 'livePlanetReplacing' : 'planetReplaceHelp')}
    onclose={() => (open = false)}
  >
    <form class="settings-form" onsubmit={submit}>
      {#each rows as row, i (i)}
        <div class="root-entry">
          <div class="root-heading">
            <strong>{t('root')} {i + 1}</strong>{#if rows.length > 1}<button
                type="button"
                class="icon-btn"
                aria-label={t('removeRoot', { number: i + 1 })}
                onclick={() => rows.splice(i, 1)}
              >
                <Trash2 size={15} />
              </button>{/if}
          </div>
          <label class="field-label">
            {t('publicIdentity')}
            <textarea
              class="text-input mono"
              bind:value={row.identity}
              rows="2"
              spellcheck="false"
              required></textarea>
          </label>
          <label class="field-label">
            {t('rootEndpoints')}
            <textarea
              class="text-input mono"
              bind:value={row.endpoints}
              rows="2"
              placeholder="198.51.100.17/9993"
              spellcheck="false"
              required></textarea>
          </label>
        </div>
      {/each}
      {#if rows.length < 4}<button
          type="button"
          class="btn add-root"
          onclick={() => rows.push({ identity: '', endpoints: '' })}
        >
          <Plus size={15} />{t('addRoot')}
        </button>{/if}
      {#if error}<p role="alert" class="settings-message bad"><CircleAlert size={16} />{error}</p>{/if}
      <div class="settings-actions">
        <button type="button" class="btn" onclick={() => (open = false)}>
          {t('cancel')}
        </button><button type="submit" disabled={busy} class="btn primary">
          {t('generateAndRestart')}
        </button>
      </div>
    </form>
  </Modal>
{/if}

<style>
  .recovery-link {
    margin-top: 10px;
  }
  .planet-file {
    padding: 21px 0 0;
    border-top: 1px solid var(--line);
  }
  .planet-file-title {
    display: flex;
    gap: 9px;
    align-items: center;
    font-size: 14px;
  }
  .planet-file p {
    font-size: 13px;
    color: var(--muted);
    line-height: 1.6;
  }
  .download-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 10px;
  }
  .sr-only-planet {
    position: absolute;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
    overflow: hidden;
  }
  .root-entry {
    background: var(--soft);
    border: 1px solid var(--line);
    border-radius: 9px;
    padding: 15px;
    display: grid;
    gap: 12px;
  }
  .root-heading {
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 13px;
  }
  .add-root {
    justify-self: start;
  }
</style>
