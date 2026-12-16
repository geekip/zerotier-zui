<script lang="ts">
  import {
    Activity,
    ArrowUpRight,
    Monitor,
    Boxes,
    CircleAlert,
    CloudOff,
    FlaskConical,
    FolderSearch,
    Globe,
    House,
    LockKeyhole,
    Network as NetworkIcon,
    Plus,
    RadioTower,
    Search,
    Server,
    Settings2,
    Share2,
    Trash2,
    X,
  } from '@lucide/svelte';
  import {
    directCidrs,
    networks,
    onlineCount,
    observations,
    shareLink,
    type Network,
  } from './mock/networks.svelte';
  import { settings, t } from './settings/state.svelte';
  import ActionMenu from './ui/ActionMenu.svelte';
  import { networkPath } from './routes';
  let {
    onopen,
    oncreate,
    ondelete,
    onsettings,
  }: {
    onopen: (network: Network) => void;
    oncreate: () => void;
    ondelete: (network: Network) => void;
    onsettings: () => void;
  } = $props();
  let search = $state('');
  const shown = $derived(
    networks.filter(
      (n) =>
        !search.trim() ||
        [n.id, n.name].some((s) => s.toLowerCase().includes(search.trim().toLowerCase())),
    ),
  );
  const members = $derived(networks.reduce((n, net) => n + net.members.length, 0));
  const live = $derived(networks.reduce((n, net) => n + onlineCount(net), 0));
  const icons = {
    server: Server,
    house: House,
    antenna: RadioTower,
    boxes: Boxes,
    flask: FlaskConical,
    network: NetworkIcon,
  };
  function menu(n: Network) {
    return [
      {
        label: t('shareNetwork'),
        icon: Share2,
        run: () => window.open(shareLink(n.id), '_blank', 'noopener,noreferrer'),
      },
      { label: t('manageNetwork'), icon: Settings2, run: () => onopen(n) },
      {
        label: t('deleteNetwork'),
        icon: Trash2,
        danger: true,
        run: () => ondelete(n),
      },
    ];
  }
</script>

<section class="surface metrics" aria-label={t('networkOverview')}>
  <div>
    <span><NetworkIcon size={15} />{t('networkCount')}</span><strong>
      {settings.ztRunning ? networks.length : '—'}
    </strong>
  </div>
  <div>
    <span><Activity size={15} />{t('onlineNodes')}</span><strong>
      {settings.ztRunning && observations.available ? live : '—'}
    </strong>
  </div>
  <div>
    <span><Monitor size={15} />{t('totalNodes')}</span><strong>
      {settings.ztRunning ? members : '—'}
    </strong>
  </div>
</section>

<section class="surface network-table-panel" aria-label={t('networks')}>
  <div class="table-tools">
    <label class="input-group search-wrap">
      <Search size={17} />
      <input
        aria-label={t('searchNetworks')}
        placeholder={t('searchNetworksPlaceholder')}
        bind:value={search}
      />
      {#if search}<button class="mini-icon" aria-label={t('clearSearch')} onclick={() => (search = '')}>
          <X size={14} />
        </button>{/if}
    </label>
    <button class="btn primary" onclick={oncreate} disabled={!settings.ztRunning}>
      <Plus size={17} />{t('createNetwork')}
    </button>
  </div>
  {#if !settings.ztRunning}
    <div class="empty">
      <span class="empty-icon"><CloudOff size={29} /></span>
      <h3>{t('networksUnavailable')}</h3>
      <p>
        {settings.ztError || t('startControllerHelp')}
      </p>
      <button class="btn" onclick={() => onsettings()}>
        {t('openSettings')}<ArrowUpRight size={15} />
      </button>
    </div>
  {:else if !networks.length}
    <div class="empty">
      <span class="empty-icon"><NetworkIcon size={30} /></span>
      <h3>{t('emptyNetworks')}</h3>
    </div>
  {:else if !shown.length}
    <div class="empty">
      <span class="empty-icon"><FolderSearch size={28} /></span>
      <h3>{t('noMatchingNetworks')}</h3>
    </div>
  {:else}
    {#if !observations.available}<p class="peer-warning">
        <CircleAlert size={15} />{t('peerReadFailed')}
      </p>{/if}
    <table class="net-table">
      <thead>
        <tr>
          <th scope="col">{t('networkName')}</th><th scope="col">{t('networkId')}</th><th scope="col">
            {t('networkCidr')}
          </th><th scope="col">
            {t('onlineOfTotal')}
          </th><th scope="col" class="actions-heading">{t('actions')}</th>
        </tr>
      </thead>
      <tbody>
        {#each shown as n (n.id)}
          {@const Icon = icons[n.icon as keyof typeof icons] || NetworkIcon}
          {@const cidrs = directCidrs(n)}
          <!-- svelte-ignore a11y_click_events_have_key_events (the network name is a keyboard-accessible link) -->
          <tr onclick={() => onopen(n)}>
            <td class="name-cell">
              <div class="network-name">
                <span class="net-icon"><Icon size={17} /></span>
                <div>
                  <a
                    class="name-link"
                    href={networkPath(n.id)}
                    onclick={(event) => {
                      event.stopPropagation();
                      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                      event.preventDefault();
                      onopen(n);
                    }}
                  >
                    {n.name}
                  </a>
                  <span class="privacy">
                    {#if n.private}<LockKeyhole size={11} />{t('privateNetwork')}{:else}<Globe
                        size={11}
                      />{t('publicNetwork')}{/if}
                  </span>
                </div>
              </div>
            </td>
            <td class="id-cell"><span class="mono net-id">{n.id}</span></td>
            <td class="cidr-cell">
              <div class="cidr-list">
                {#each cidrs as cidr}<span class="cidr">{cidr}</span>{:else}<span class="subtle">
                    —
                  </span>{/each}
              </div>
            </td>
            <td class="node-cell">
              <span class="node-count">
                <strong>{observations.available ? onlineCount(n) : '—'}</strong><span class="slash">
                  /
                </span>{n.members.length}
              </span>
            </td>
            <td class="action-cell">
              <ActionMenu label={t('networkActions') + ' · ' + n.name} items={menu(n)} />
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</section>
