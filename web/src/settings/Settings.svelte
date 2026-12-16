<script lang="ts">
  import { onMount } from 'svelte';
  import { live } from '../api';
  import { Dialog } from 'bits-ui';
  import { mockDaemonVersion } from '../mock/networks.svelte';
  import { CircleAlert, Globe2, Monitor, Network, Shield, X } from '@lucide/svelte';
  import Modal from '../ui/Modal.svelte';
  import PlanetPanel from './PlanetPanel.svelte';
  import SecurityPanel from './SecurityPanel.svelte';
  import { controlZeroTier, controlZui, defaults, refreshSettings, saveSettings, settings, t } from './state.svelte';
  import type { MessageKey } from '../i18n';
  import './settings.css';

  let { onclose, onfocusreturn }: { onclose: () => void; onfocusreturn?: () => void } = $props();
  type Section = 'zui' | 'zerotier' | 'planet' | 'security';
  const id = $props.id();
  const sections = $derived([
    { id: 'zui', title: 'ZUI', icon: Monitor },
    { id: 'zerotier', title: 'ZeroTier', icon: Network },
    { id: 'planet', title: 'Planet', icon: Globe2 },
    { id: 'security', title: t('security'), icon: Shield },
  ] as const);
  let active = $state<Section>('zui');
  let scroll: HTMLDivElement;
  let anchorScroll = -1;
  let feedback = $state<MessageKey | ''>('');
  let error = $state('');
  let busy = $state(false);
  let action = $state<'zui-stop' | 'zui-restart' | 'zt-stop' | 'zt-start' | 'zt-restart' | null>(null);
  function editable({ title, webPort, sessionHours, ztPath, ztHome, ztPort }: typeof settings) {
    return { title, webPort, sessionHours, ztPath, ztHome, ztPort };
  }
  let draft = $state(editable(settings));
  let dirty = false;
  onMount(() => {
    if (live) refreshSettings().then(() => {
      if (!dirty) draft = editable(settings);
    }).catch((e: Error) => { error = e.message; });
  });
  function sectionFor(section: Section) {
    return scroll.querySelector<HTMLElement>('#settings-' + section)!;
  }
  function select(section: Section) {
    scroll.scrollTop = sectionFor(section).offsetTop - 12;
    anchorScroll = scroll.scrollTop;
    active = section;
  }
  function trackSection() {
    if (!scroll?.isConnected || anchorScroll === scroll.scrollTop) return;
    anchorScroll = -1;
    if (scroll.scrollHeight - scroll.scrollTop - scroll.clientHeight <= 1) {
      active = 'security';
      return;
    }
    const top = scroll.scrollTop + 24;
    for (let i = sections.length - 1; i >= 0; i--) {
      const section = sections[i].id;
      if (sectionFor(section).offsetTop <= top) {
        active = section;
        return;
      }
    }
  }
  async function persist(restore = false) {
    if (busy) return;
    error = '';
    busy = true;
    try {
      await saveSettings({
        ...draft, title: draft.title.trim(), ztPath: draft.ztPath.trim(), ztHome: draft.ztHome.trim(),
      });
      if (restore) feedback = 'defaultsRestored';
      else onclose();
    } catch (e) {
      error = (e as Error).message;
    } finally { busy = false; }
  }
  function restoreDefaults() {
    dirty = true;
    draft = editable(defaults);
    return persist(true);
  }
  function save(event: SubmitEvent) {
    event.preventDefault();
    return persist();
  }
  const actionTitle = $derived(
    action === 'zui-stop'
      ? t('stopZui')
      : action === 'zui-restart'
        ? t('restartZui')
        : action === 'zt-start'
          ? t('startZeroTier')
          : action === 'zt-stop'
            ? t('stopZeroTier')
            : t('restartZeroTier'),
  );
  async function applyAction() {
    if (!action || busy) return;
    busy = true;
    error = '';
    try {
      if (action === 'zui-stop' || action === 'zui-restart') {
        await controlZui(action === 'zui-stop' ? 'stop' : 'restart');
      } else {
        await controlZeroTier(action === 'zt-stop' ? 'stop' : action === 'zt-start' ? 'start' : 'restart');
        feedback = live ? 'liveServiceUpdated' : 'mockServiceUpdated';
      }
      action = null;
    } catch (e) {
      error = (e as Error).message;
    } finally { busy = false; }
  }
</script>

{#snippet service(daemon: 'zui' | 'zt')}
  {@const unknown = daemon === 'zt' && live && settings.ztState === 'unknown'}
  {@const running = daemon === 'zui' || settings.ztRunning}
  <div class="setting-row service-row">
    <div>
      <span>{t('serviceStatus')}</span>
      <p>
        <span class="service-dot" class:offline={!running}></span>{unknown ? t('unknown') : running ? t('running') : t('stopped')}{#if !live} · {t('mockService')}{/if}
      </p>
    </div>
    {#if !unknown}<div class="inline-actions">
      {#if running}
        <button
          type="button"
          class="btn"
          onclick={() => (action = daemon === 'zui' ? 'zui-restart' : 'zt-restart')}
        >
          {t('restart')}
        </button>
        <button
          type="button"
          class="btn stop"
          onclick={() => (action = daemon === 'zui' ? 'zui-stop' : 'zt-stop')}
        >
          {t('stop')}
        </button>
      {:else}
        <button type="button" class="btn" onclick={() => (action = 'zt-start')}>
          {t('start')}
        </button>
      {/if}
    </div>{/if}
  </div>
{/snippet}

<Dialog.Root
  open={true}
  onOpenChange={(open) => {
    if (!open) onclose();
  }}
>
  <Dialog.Portal>
    <Dialog.Overlay class="settings-overlay" />
    <Dialog.Content
      class="settings-dialog"
      aria-describedby={null}
      onCloseAutoFocus={(event) => {
        if (onfocusreturn) {
          event.preventDefault();
          onfocusreturn();
        }
      }}
    >
      <header class="settings-heading">
        <Dialog.Title class="settings-title">{t('settings')}</Dialog.Title>
        <Dialog.Close class="icon-btn" aria-label={t('close')}><X size={18} /></Dialog.Close>
      </header>
      <div class="settings-body">
        <nav class="settings-nav" aria-label={t('settingsSections')}>
          {#each sections as section}
            <button
              type="button"
              class:current={active === section.id}
              aria-current={active === section.id ? 'location' : undefined}
              onclick={() => select(section.id)}
            >
              <section.icon size={16} />{section.title}
            </button>
          {/each}
        </nav>
        <div class="settings-scroll" bind:this={scroll} onscroll={trackSection}>
          <form id={id + '-form'} onsubmit={save} oninput={() => {dirty = true}}>
            <section id="settings-zui" aria-labelledby="zui-section-title">
              <h2 id="zui-section-title">ZUI</h2>
              {@render service('zui')}
              <div class="setting-row">
                <span>{t('zuiVersion')}</span><span class="value-readonly">{settings.zuiVersion || '—'}</span>
              </div>
              <div class="setting-row">
                <label for={id + '-title'}>{t('pageTitle')}</label>
                <input
                  class="text-input"
                  id={id + '-title'}
                  bind:value={draft.title}
                  required
                  pattern={'.*\\S.*'}
                />
              </div>
              <div class="setting-row">
                <div>
                  <label for={id + '-web-port'}>{t('webPort')}</label>
                  <p id={id + '-web-port-hint'}>
                    {t(live ? 'liveActiveWebPort' : 'activeWebPort')} · {settings.activeWebPort}
                  </p>
                </div>
                <input
                  class="text-input"
                  id={id + '-web-port'}
                  type="number"
                  min="1"
                  max="65535"
                  bind:value={draft.webPort}
                  required
                  aria-describedby={id + '-web-port-hint'}
                />
              </div>
              {#if draft.webPort && draft.webPort !== settings.activeWebPort}<p class="pending">
                  <CircleAlert size={14} /><span>
                    {t(live ? 'livePendingWebPort' : 'pendingWebPort')}
                    <code>{location.protocol}//{location.hostname}:{draft.webPort}</code>
                  </span>
                </p>{/if}
              <div class="setting-row">
                <div>
                  <label for={id + '-session'}>
                    {t('sessionHours')}
                  </label>
                  <p id={id + '-session-hint'}>
                    {t('sessionDurationHelp')}
                  </p>
                </div>
                <input
                  class="text-input"
                  id={id + '-session'}
                  type="number"
                  min="1"
                  max="480"
                  bind:value={draft.sessionHours}
                  required
                  aria-describedby={id + '-session-hint'}
                />
              </div>
            </section>
            <section id="settings-zerotier" aria-labelledby="zt-section-title">
              <h2 id="zt-section-title">ZeroTier</h2>
              {@render service('zt')}
              {#if live && settings.ztError}<p class="pending" role="status">{settings.ztError}</p>{/if}
              <div class="setting-row path-row">
                <label for={id + '-zt-path'}>{t('zeroTierPath')}</label>
                <input
                  class="text-input"
                  id={id + '-zt-path'}
                  bind:value={draft.ztPath}
                  required
                  pattern={'.*\\S.*'}
                  spellcheck="false"
                  aria-describedby={id + '-zt-paths-hint'}
                />
              </div>
              <div class="setting-row path-row">
                <label for={id + '-zt-home'}>
                  {t('zeroTierDirectory')}
                </label>
                <input
                  class="text-input"
                  id={id + '-zt-home'}
                  bind:value={draft.ztHome}
                  required
                  pattern={'.*\\S.*'}
                  spellcheck="false"
                  aria-describedby={id + '-zt-paths-hint'}
                />
              </div>
              <p class="pending" id={id + '-zt-paths-hint'}>{t('zeroTierPathsHelp')}</p>
              <div class="setting-row">
                <div>
                  <label for={id + '-zt-port'}>{t('daemonPort')}</label>
                  <p id={id + '-zt-port-hint'}>
                    {t('activeListener')} · {settings.ztRunning && settings.activeZtPort ? settings.activeZtPort : '—'}
                  </p>
                </div>
                <input
                  class="text-input"
                  id={id + '-zt-port'}
                  type="number"
                  min="1"
                  max="65535"
                  bind:value={draft.ztPort}
                  required
                  aria-describedby={id + '-zt-port-hint'}
                />
              </div>
              {#if draft.ztPort && draft.ztPort !== settings.activeZtPort}<p class="pending">
                  <CircleAlert size={14} />{t('pendingDaemonPort')}
                </p>{/if}
              <div class="setting-row">
                <span>{t('zeroTierVersion')}</span><span class="value-readonly">
                  {(live ? settings.ztVersion : settings.ztRunning ? mockDaemonVersion : '') || '—'}
                </span>
              </div>
            </section>
          </form>
          <div class="settings-section" id="settings-planet">
            <PlanetPanel onservice={() => select('zerotier')} />
          </div>
          <section id="settings-security" aria-labelledby="security-section-title">
            <h2 id="security-section-title">{t('security')}</h2>
            <SecurityPanel />
          </section>
        </div>
      </div>
      <footer class="settings-footer">
        <span role="status" class="settings-message">{!action && error ? error : feedback ? t(feedback) : ''}</span>
        <Dialog.Close class="btn">{t('cancel')}</Dialog.Close>
        <button class="btn" type="button" disabled={busy} onclick={restoreDefaults}>
          {t('restoreDefaults')}
        </button>
        <button class="btn primary" type="submit" disabled={busy} form={id + '-form'}>{t('save')}</button>
      </footer>
      {#if action}
        <Modal title={actionTitle} onclose={() => (action = null)}>
          <p class="control-note">
            {action === 'zui-stop'
              ? t(live ? 'liveStopZuiHelp' : 'stopZuiHelp')
              : action === 'zui-restart'
                ? t(live ? 'liveRestartZuiHelp' : 'restartZuiHelp')
                : action === 'zt-start'
                  ? t(live ? 'liveStartZeroTierHelp' : 'startZeroTierHelp')
                  : action === 'zt-stop'
                    ? t(live ? 'liveStopZeroTierHelp' : 'stopZeroTierHelp')
                    : t(live ? 'liveRestartZeroTierHelp' : 'restartZeroTierHelp')}
          </p>
          {#if error}<p role="alert" class="settings-message bad">{error}</p>{/if}
          <div class="settings-actions">
            <button class="btn" onclick={() => (action = null)}>{t('cancel')}</button><button
              class="btn primary"
              disabled={busy}
              onclick={applyAction}
            >
              {actionTitle}
            </button>
          </div>
        </Modal>
      {/if}
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
