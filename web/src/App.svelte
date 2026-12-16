<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { live } from './api';
  import { Check, FolderOpen, X } from '@lucide/svelte';
  import Topbar from './ui/Topbar.svelte';
  import Modal from './ui/Modal.svelte';
  import PageSkeleton from './ui/PageSkeleton.svelte';
  import { networkPath, readRoute } from './routes';
  import CreateNetwork from './network/CreateNetwork.svelte';
  import { auth, initializeSession, logout, settings, t } from './settings/state.svelte';
  import {
    networks,
    clearLiveNetworks,
    refreshNetworks,
    writeNetwork,
    networkRead,
    persistNetworkChanges,
    removeNetwork,
    replaceDemoNetworks,
    type Network,
  } from './mock/networks.svelte';

  type Dialog = 'create' | 'delete' | 'empty' | 'restore' | 'logout';
  function currentRoute() {
    // Existing bookmarks used the network list and detail hash routes.
    if (location.pathname === '/') {
      const legacy = /^#\/networks(?:\/([0-9a-f]{16}))?$/i.exec(location.hash);
      if (legacy) history.replaceState(null, '', legacy[1] ? networkPath(legacy[1].toLowerCase()) : '/');
    }
    return readRoute(location, !live);
  }
  let route = $state(currentRoute());
  let sessionReady = $state(!live);
  let settingsOpen = $state(location.hash === '#/settings');
  let settingsTrigger: HTMLButtonElement | null = null;
  let dialog = $state<Dialog | null>(null);
  let topbarHeight = $state(0);
  let targetId = $state('');
  let busy = $state(false);
  let actionError = $state('');
  let toast = $state('');
  let timer: number;
  const networkId = $derived(route.kind === 'network' ? route.id : '');
  const details = $derived(networks.find((n) => n.id === networkId));
  const tab = $derived(route.kind === 'network' ? route.tab : 'nodes');
  const page = $derived(route.kind === 'network' ? route.tab : route.kind === 'not-found' ? 'home' : route.kind);
  const networkPage = $derived(route.kind === 'home' ? 'home' : networkId);
  const target = $derived(networks.find((n) => n.id === targetId));
  const usesController = $derived(live && settings.ztRunning && !!networkPage);
  const hideNetworks = $derived(usesController && (!networkRead.ready || !!networkRead.error));
  const home = () => navigate('/');
  function openSettings(trigger: HTMLButtonElement | null = null) {
    settingsTrigger = trigger;
    settingsOpen = true;
  }
  function closeSettings() {
    settingsOpen = false;
    if (location.hash === '#/settings') navigate('/', true);
  }
  function returnSettingsFocus() {
    requestAnimationFrame(() =>
      (settingsTrigger?.isConnected
        ? settingsTrigger
        : document.querySelector<HTMLButtonElement>('.top-settings')
      )?.focus(),
    );
  }
  persistNetworkChanges();
  $effect(() => {
    if (!sessionReady || route.kind === 'planet') return;
    if (!auth.signedIn || !settings.zuiRunning) {
      if (route.kind !== 'login') {
        navigate('/login', true, { returnTo: location.href });
      }
      settingsOpen = false;
      dialog = null;
      toast = '';
    } else if (route.kind === 'login') {
      navigate(history.state?.returnTo || '/', true);
    }
  });

  $effect(() => {
    if (!live) return;
    if (!auth.signedIn) {
      untrack(clearLiveNetworks);
      return;
    }
    // All three tabs use the same network snapshot.
    if (!networkPage || !settings.ztRunning) return;
    untrack(refreshNetworks);
    const onFocus = () => { void refreshNetworks(); };
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  });

  onMount(() => {
    if (live) void initializeSession().then(() => { sessionReady = true; });
    window.addEventListener('popstate', syncLocation);
    return () => {
      window.removeEventListener('popstate', syncLocation);
      clearTimeout(timer);
    };
  });
  function syncLocation() {
    const next = currentRoute();
    if (next.kind !== 'network' || route.kind !== 'network' || next.id !== route.id) {
      window.scrollTo(0, 0);
    }
    route = next;
    settingsOpen = location.hash === '#/settings';
    dialog = null;
  }
  function navigate(path: string, replace = false, state: { returnTo: string } | null = null) {
    if (replace) history.replaceState(state, '', path);
    else if (location.pathname + location.search + location.hash !== path) history.pushState(null, '', path);
    syncLocation();
  }
  function notify(message: string) {
    clearTimeout(timer);
    toast = message;
    timer = window.setTimeout(() => (toast = ''), 3500);
  }
  function deleteNetwork(network: Network) {
    actionError = '';
    targetId = network.id;
    dialog = 'delete';
  }
  function saved(message: string) {
    dialog = null;
    notify(message);
  }
  async function confirmAction() {
    if (dialog === 'delete' && target && settings.ztRunning) {
      if (busy) return;
      busy = true;
      try {
        if (live) {
          const result = await writeNetwork('/' + target.id, 'DELETE');
          notify(result.message || t('networkDeleted'));
        } else {
          removeNetwork(target.id);
          notify(t('networkDeleted'));
        }
      } catch (error) {
        actionError = (error as Error).message;
        return;
      } finally {
        busy = false;
      }
    } else if (dialog === 'restore' || dialog === 'empty') {
      replaceDemoNetworks(dialog === 'empty');
      notify(t('demoNetworksUpdated'));
    }
    home();
  }
</script>

{#if route.kind === 'planet'}
  {#await import('./settings/PlanetDownload.svelte')}
    <PageSkeleton page="planet" />
  {:then view}<view.default />{/await}
{:else if !sessionReady}
  <PageSkeleton {page} standalone />
{:else if !auth.signedIn || !settings.zuiRunning}
  {#await import('./settings/Login.svelte')}
    <PageSkeleton page="login" />
  {:then view}<view.default />{/await}
{:else if route.kind === 'login'}
  <PageSkeleton {page} standalone />
{:else}
  <Topbar
    bind:height={topbarHeight}
    onhome={home}
    onsettings={openSettings}
    onlogout={() => { actionError = ''; dialog = 'logout'; }}
    onfixture={(empty) => (dialog = empty ? 'empty' : 'restore')}
  />
  <main class="workspace" style:--topbar-height={topbarHeight + 'px'}>
    {#if usesController && !networkRead.ready}
      <PageSkeleton {page} />
    {:else if usesController && networkRead.error}
      <div class="surface empty" role="alert">
        <h3>{t('networksUnavailable')}</h3>
        <p>{networkRead.error}</p>
        <button class="btn" onclick={() => openSettings()}>{t('openSettings')}</button>
      </div>
    {/if}
    <div hidden={hideNetworks}>
      {#if details}
        {#await import('./members/NetworkPage.svelte')}
          <PageSkeleton {page} />
        {:then view}
          {#key details.id}<view.default
              network={details}
              {tab}
              ontab={(next) => navigate(networkPath(networkId, next))}
              onback={home}
              ondelete={() => details && deleteNetwork(details)}
              {notify}
            />{/key}
        {/await}
      {:else if route.kind === 'home'}
        {#await import('./Dashboard.svelte')}
          <PageSkeleton page="home" />
        {:then view}
          <view.default
            onopen={(n) => navigate(networkPath(n.id))}
            oncreate={() => (dialog = 'create')}
            ondelete={deleteNetwork}
            onsettings={openSettings}
          />
        {/await}
      {:else}
        <div class="surface empty">
          <span class="empty-icon"><FolderOpen size={26} /></span>
          {#if route.kind === 'network' && !settings.ztRunning}
            <h1>{t('networkUnavailable')}</h1>
            <p>{t('stoppedServiceHelp')}</p>
          {:else}<h1>{t('pageNotFound')}</h1>{/if}
          <button class="btn" onclick={home}>{t('backToNetworks')}</button>
        </div>
      {/if}
    </div>
  </main>
  {#if settingsOpen}
    {#await import('./settings/Settings.svelte') then view}
      <view.default onclose={closeSettings} onfocusreturn={returnSettingsFocus} />
    {/await}
  {:else if dialog === 'create' && settings.ztRunning}
    <CreateNetwork onclose={() => (dialog = null)} onsave={() => saved(t('networkCreated'))} />
  {:else if dialog === 'logout'}
    <Modal title={t('signOut')} description={t('signOutPrompt')} onclose={() => (dialog = null)}>
      {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}
      <div class="dialog-actions">
        <button class="btn" onclick={() => (dialog = null)}>{t('cancel')}</button>
        <button
          class="btn primary"
          disabled={busy}
          onclick={async () => {
            busy = true;
            try {
              await logout();
              navigate('/login', true);
            } catch (error) {
              actionError = (error as Error).message;
            } finally {
              busy = false;
            }
          }}
        >
          {t('signOut')}
        </button>
      </div>
    </Modal>
  {:else if dialog === 'delete' && target && settings.ztRunning}
    <Modal title={t('deleteNetwork')} onclose={() => (dialog = null)}>
      <p class="confirm-copy">
        {t('deleteNetworkWarning')}
      </p>
      <div class="confirm-object"><strong>{target.name}</strong><code>{target.id}</code></div>
      {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}
      <div class="dialog-actions">
        <button class="btn" onclick={() => (dialog = null)}>{t('cancel')}</button><button
          class="btn danger"
          disabled={busy}
          onclick={confirmAction}
        >
          {t('deleteNetwork')}
        </button>
      </div>
    </Modal>
  {:else if dialog === 'empty' || dialog === 'restore'}
    <Modal
      title={dialog === 'empty' ? t('clearDemoNetworks') : t('restoreSampleNetworks')}
      onclose={() => (dialog = null)}
    >
      <p class="confirm-copy">
        {dialog === 'empty' ? t('clearDemoNetworksWarning') : t('restoreSampleNetworksWarning')}
      </p>
      <div class="dialog-actions">
        <button class="btn" onclick={() => (dialog = null)}>{t('cancel')}</button><button
          class="btn primary"
          disabled={busy}
          onclick={confirmAction}
        >
          {t('confirm')}
        </button>
      </div>
    </Modal>
  {/if}
  <div class="toast-region" role="status">
    {#if toast}<div class="toast">
        <Check size={16} />{toast}<button
          class="mini-icon"
          aria-label={t('dismiss')}
          onclick={() => (toast = '')}
        >
          <X size={14} />
        </button>
      </div>{/if}
  </div>
{/if}

<footer class="site-footer" lang="en">
  © <a href="https://github.com/geekip/zerotier-zui" target="_blank" rel="noreferrer">Geekip/zerotier-zui</a>. All rights reserved.
</footer>
