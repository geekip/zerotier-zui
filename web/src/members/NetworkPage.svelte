<script lang="ts">
  import {
    Activity,
    ArrowRightFromLine,
    ArrowRightToLine,
    Copy,
    Globe,
    LockKeyhole,
    Network as NetworkIcon,
    Pencil,
    Plus,
    QrCode,
    Route,
    Search,
    ServerOff,
    Trash,
    X,
  } from '@lucide/svelte';
  import { live } from '../api';
  import type { NetworkTab } from '../routes';
  import { Switch, Tabs } from 'bits-ui';
  import copyText from 'clipboard-copy';
  import {
    directCidrs,
    observations,
    observeMember,
    onlineCount,
    shareLink,
    writeNetwork,
    type Member,
    type Network,
    type Observation,
  } from '../mock/networks.svelte';
  import { settings, t } from '../settings/state.svelte';
  import NetworkEditor from '../network/NetworkEditor.svelte';
  import RulesEditor from '../network/RulesEditor.svelte';
  import ActionMenu from '../ui/ActionMenu.svelte';
  import Modal from '../ui/Modal.svelte';
  import { generatedIps, newMember } from './addresses';
  import MemberEditor from './MemberEditor.svelte';

  let {
    network,
    tab,
    ontab,
    onback,
    ondelete,
    notify,
  }: {
    network: Network;
    tab: NetworkTab;
    ontab: (tab: NetworkTab) => void;
    onback: () => void;
    ondelete: () => void;
    notify: (message: string) => void;
  } = $props();

  let search = $state('');
  let dialog = $state<'add' | 'edit' | 'delete' | null>(null);
  let activeId = $state('');
  let deleted = $state('');
  let writing = $state('');
  let actionError = $state('');
  const active = $derived(network.members.find((member) => member.id === activeId));
  const joinUrl = $derived(shareLink(network.id));
  const online = $derived(onlineCount(network));
  const isAuthorized = (member: Member) => !network.private || member.authorized;
  const cidrs = $derived(directCidrs(network));
  const rows = $derived.by(() => {
    const query = search.trim().toLowerCase();
    return network.members
      .map((member) => ({
        member,
        generated: generatedIps(network, member),
        peer: observeMember(network.id, member.id),
      }))
      .filter(({ member, generated, peer }) =>
        [member.name, member.id, ...member.ips, ...generated, peer.physicalIp].some((text) =>
          text.toLowerCase().includes(query),
        ),
      );
  });

  function close() {
    actionError = '';
    dialog = null;
    activeId = '';
  }

  $effect(() => {
    if (tab !== 'nodes') close();
  });

  function openMember(type: 'edit' | 'delete', id: string) {
    actionError = '';
    activeId = id;
    dialog = type;
  }

  async function copyId() {
    try {
      await copyText(network.id);
      notify(t('networkIdCopied'));
    } catch {
      notify(t('networkIdCopyFailed'));
    }
  }

  function saved(id: string) {
    notify(dialog === 'edit' ? t('nodeSettingsSaved') : t('nodeAdded'));
    if (deleted === id) deleted = '';
    close();
  }

  async function removeMember() {
    if (!active) return;
    const { id } = active;
    const { status } = observeMember(network.id, id);
    if (live) {
      if (writing) return;
      writing = id;
      try {
        await writeNetwork('/' + network.id + '/members/' + id, 'DELETE');
      } catch (err) {
        actionError = (err as Error).message;
        return;
      } finally {
        writing = '';
      }
    } else {
      deleted = status === 'offline' || status === 'unknown' ? '' : id;
      network.members = network.members.filter((member) => member.id !== id);
    }
    notify(t('nodeDeleted'));
    close();
  }

  async function authorize(member: Member, checked: boolean) {
    if (writing) return;
    writing = member.id;
    actionError = '';
    try {
      if (live) await writeNetwork('/' + network.id + '/members/' + member.id, 'PATCH', { authorized: checked });
      else member.authorized = checked;
      notify(checked ? t('nodeAuthorized') : t('authorizationRevoked'));
    } catch (err) {
      actionError = (err as Error).message;
    } finally {
      writing = '';
    }
  }

  function simulateRejoin() {
    if (!deleted) return;
    if (!network.members.some((member) => member.id === deleted)) {
      network.members.push({ ...newMember(deleted), authorized: !network.private });
    }
    deleted = '';
    notify(t('nodeRejoined'));
  }

  function connection(status: Observation['status']) {
    switch (status) {
      case 'controller':
        return t('controller');
      case 'lan':
        return t('directLan');
      case 'wan':
        return t('directWan');
      case 'relay':
        return t('relayed');
      case 'offline':
        return t('offlineLocal');
      case 'unknown':
        return '—';
    }
  }

  function nodeVersion(member: Member, peer: Observation) {
    if (peer.version) return peer.version;
    const parts = [member.vMajor, member.vMinor, member.vRev];
    return parts.every((part) => typeof part === 'number' && part >= 0) ? parts.join('.') : '—';
  }
</script>

<div class="network-details">
  {#if settings.ztRunning}
    <section class="detail-hero surface" aria-label={t('networkSummary')}>
      <div class="detail-top">
        <div class="identity-line">
          <h1>{network.name}</h1>
          <div class="privacy-actions">
            <span class="privacy">
              {#if network.private}<LockKeyhole size={12} />{t('privateAccess')}{:else}<Globe
                  size={12}
                />{t('publicAccess')}{/if}
            </span>
            <button type="button" class="btn summary-delete" title={t('deleteNetwork')} onclick={ondelete}>
              <Trash size={13} />{t('delete')}
            </button>
          </div>
        </div>
        <div class="id-line">
          <span class="mono">{network.id}</span>
          <button
            class="mini-icon"
            title={t('copyNetworkId')}
            aria-label={t('copyNetworkId')}
            onclick={copyId}
          >
            <Copy size={15} />
          </button>
          <a
            class="mini-icon"
            href={joinUrl}
            target="_blank"
            rel="noopener noreferrer"
            title={t('shareNetwork')}
            aria-label={t('shareNetwork')}
          >
            <QrCode size={16} />
          </a>
        </div>
      </div>
      {#if network.description}<p class="network-description">{network.description}</p>{/if}
      <div class="summary">
        <dl class="stat-item">
          <dt><Activity size={15} />{t('onlineNodes')}</dt>
          <dd>{observations.available ? online : '—'} / {network.members.length}</dd>
        </dl>
        <dl class="stat-item">
          <dt><Route size={15} />{t('networkCidr')}</dt>
          <dd>
            {#each cidrs as cidr}<span>{cidr}</span>{:else}—{/each}
          </dd>
        </dl>
        <div class="summary-pools">
          {#each network.pools.length ? network.pools : [null] as pool}
            <dl class="stat-item">
              <dt><ArrowRightFromLine size={15} />{t('startIp')}</dt>
              <dd>{pool?.start ?? '—'}</dd>
            </dl>
            <dl class="stat-item">
              <dt><ArrowRightToLine size={15} />{t('endIp')}</dt>
              <dd>{pool?.end ?? '—'}</dd>
            </dl>
          {/each}
        </div>
      </div>
    </section>

    <Tabs.Root value={tab} onValueChange={(next) => ontab(next as NetworkTab)} class="detail-tabs">
      <Tabs.List aria-label={t('manageNetwork')}>
        <Tabs.Trigger value="nodes"><span class="tab-label">{t('nodeManagement')}</span></Tabs.Trigger>
        <Tabs.Trigger value="configuration"><span class="tab-label">{t('networkSettings')}</span></Tabs.Trigger>
        <Tabs.Trigger value="rules"><span class="tab-label">{t('flowRules')}</span></Tabs.Trigger>
      </Tabs.List>
      <Tabs.Content value="nodes">
        <section class="nodes surface" aria-label={t('nodeList')}>
          <div class="nodes-head">
            <div class="input-group search-wrap">
              <Search size={16} />
              <input
                type="search"
                bind:value={search}
                aria-label={t('searchNodes')}
                placeholder={t('searchNodesPlaceholder')}
              />
            </div>
            <button class="btn primary" onclick={() => (dialog = 'add')}>
              <Plus size={16} />{t('addNode')}
            </button>
          </div>
          {#if actionError && !dialog}<p class="form-error" role="alert">{actionError}</p>{/if}
          {#if !observations.available}
            <p class="connection-note" role="status"><Activity size={14} />{t('unknownConnection')}</p>
          {/if}
          {#if deleted}
            <div class="rejoin">
              <span class="mono">{deleted}</span>
              <span>{t('removedFromNetwork')}</span>
              <button onclick={simulateRejoin}>{t('simulateRejoin')}</button>
              <button class="close-rejoin" aria-label={t('dismissNotice')} onclick={() => (deleted = '')}>
                <X size={13} />
              </button>
            </div>
          {/if}
          {#if rows.length}
            <div class="table-scroll">
              <table class="member-table">
                <thead>
                  <tr>
                    <th>{t('authorization')}</th><th>{t('nodeName')}</th><th>{t('nodeId')}</th>
                    <th>{t('virtualIpLatency')}</th><th>{t('physicalIp')}</th>
                    <th>{t('version')}</th><th>{t('status')}</th><th class="member-actions">
                      {t('actions')}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {#each rows as { member, generated, peer } (member.id)}
                    {@const allowed = isAuthorized(member)}
                    {@const label =
                      allowed === null ? '—' : allowed ? t('authorized') : t('pendingAuthorization')}
                    <tr>
                      <td class="auth-cell" data-label={t('authorization')}>
                        <Switch.Root
                          class="ui-switch"
                          bind:checked={() => allowed === true, (checked) => authorize(member, checked)}
                          disabled={!network.private || !!writing}
                          title={label}
                          aria-label={t('nodeAuthorization', { id: member.id })}
                        >
                          <Switch.Thumb class="ui-switch-thumb" />
                        </Switch.Root>
                        <span class="auth-label">{label}</span>
                      </td>
                      <td class="name-cell" data-label={t('nodeName')}>{member.name || '—'}</td>
                      <td class="mono" data-label={t('nodeId')}>{member.id}</td>
                      <td data-label={t('virtualIpLatency')}>
                        <div class="addresses mono">
                          {#each member.ips as ip}<span>{ip}</span>{/each}
                          {#each generated as ip}<span>
                              {ip} <small>{t('generatedAddress')}</small>
                            </span>{/each}
                          {#if !member.ips.length && !generated.length}<span>—</span>{/if}
                          <small>{peer.latency === null ? '—' : peer.latency + ' ms'}</small>
                        </div>
                      </td>
                      <td class="mono" data-label={t('physicalIp')}>{peer.physicalIp || '—'}</td>
                      <td class="mono" data-label={t('version')}>{nodeVersion(member, peer)}</td>
                      <td data-label={t('status')}>
                        <span
                          class="connection"
                          class:offline={peer.status === 'offline' || peer.status === 'unknown'}
                          class:relayed={peer.status === 'relay'}
                          title={t('observedLocally')}
                        >
                          {connection(peer.status)}
                        </span>
                      </td>
                      <td class="member-actions">
                        <ActionMenu
                          label={t('nodeActions', { id: member.id })}
                          items={[
                            { label: t('edit'), icon: Pencil, run: () => openMember('edit', member.id) },
                            {
                              label: t('delete'),
                              icon: Trash,
                              danger: true,
                              run: () => openMember('delete', member.id),
                            },
                          ]}
                        />
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {:else}
            <div class="nodes-empty">
              {#if search.trim()}<Search size={27} strokeWidth={1.5} />
                <h3>{t('noMatchingNodes')}</h3>
                <button class="btn" onclick={() => (search = '')}>{t('clearSearch')}</button>
              {:else}<NetworkIcon size={30} strokeWidth={1.5} />
                <h3>{t('emptyNodes')}</h3>
              {/if}
            </div>
          {/if}
        </section>
      </Tabs.Content>
      <Tabs.Content value="configuration">
        <NetworkEditor {network} {notify} {ondelete} active={tab === 'configuration'} />
      </Tabs.Content>
      <Tabs.Content value="rules">
        <RulesEditor {network} onsave={() => notify(t('rulesSaved'))} />
      </Tabs.Content>
    </Tabs.Root>

    {#if dialog === 'add' || (dialog === 'edit' && active)}
      <MemberEditor
        {network}
        member={dialog === 'edit' ? active : undefined}
        onclose={close}
        onsaved={saved}
      />
    {:else if dialog === 'delete' && active}
      <Modal title={t('deleteNode')} description={network.name} onclose={close}>
        <p class="confirm-text">
          {t('removeNodePrompt', {
            node: active.name ? active.name + ' (' + active.id + ')' : active.id,
          })}
        </p>
        {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}
        <div class="confirm-actions">
          <button class="btn" onclick={close}>{t('cancel')}</button>
          <button class="btn danger" disabled={!!writing} onclick={removeMember}>{t('deleteNode')}</button>
        </div>
      </Modal>
    {/if}
  {:else}
    <div class="surface nodes-empty">
      <ServerOff size={30} />
      <h1>{t('networkUnavailable')}</h1>
      <p>{t('stoppedServiceHelp')}</p>
      <button class="btn" onclick={onback}>{t('backToNetworks')}</button>
    </div>
  {/if}
</div>

<style>
  .network-details {
    display: grid;
    gap: 16px;
    min-width: 0;
  }
  .network-details :global(.detail-tabs) {
    min-width: 0;
  }
  .network-details :global([role='tablist']) {
    display: flex;
    gap: 4px;
    padding-inline: 4px;
    border: 1px solid var(--border);
    border-bottom: 0;
    border-radius: 14px 14px 0 0;
    background: color-mix(in srgb, var(--bg) 50%, var(--surface));
  }
  .network-details :global([role='tabpanel'] > .surface) {
    border-top-left-radius: 0;
    border-top-right-radius: 0;
  }
  .network-details :global([role='tab']) {
    display: grid;
    justify-items: center;
    min-height: var(--network-tab-height);
    padding: 0 12px;
    color: var(--muted);
    font-size: 13px;
    font-weight: 500;
  }
  .tab-label {
    position: relative;
    display: grid;
    align-content: center;
    padding-block: 4px;
  }
  .network-details :global([role='tab']:focus-visible) {
    outline-offset: -3px;
  }
  .network-details :global([role='tab']:hover) {
    color: var(--text);
  }
  .network-details :global([role='tab'][aria-selected='true']) {
    color: var(--accent);
  }
  :global([role='tab'][aria-selected='true']) .tab-label::after {
    content: '';
    position: absolute;
    inset-inline: 0;
    bottom: -1px;
    height: 2px;
    background: currentColor;
  }
  .detail-hero {
    padding: 16px 22px;
  }
  .detail-top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 4px 16px;
  }
  .identity-line,
  .id-line {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
  }
  .identity-line {
    min-width: 0;
    gap: 8px;
  }
  .identity-line h1 {
    margin: 0;
    overflow-wrap: anywhere;
    font-size: 20px;
    line-height: 1.25;
    letter-spacing: -0.025em;
    font-weight: 600;
  }
  .privacy-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .privacy {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border: 1px solid var(--line);
    padding: 3px 6px;
    border-radius: 4px;
    font-size: 12px;
    color: var(--muted);
  }
  .btn.summary-delete {
    min-height: 26px;
    padding: 3px 8px;
    gap: 4px;
    color: var(--danger);
  }
  .id-line {
    gap: 4px;
    color: var(--muted);
    font-size: 12px;
  }
  .id-line .mono {
    margin-right: 4px;
  }
  .network-description {
    margin: 4px 0 0;
    overflow-wrap: anywhere;
    font-size: 13px;
    color: var(--muted);
  }
  .summary,
  .summary-pools {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    row-gap: 10px;
  }
  .summary {
    margin-top: 12px;
    padding-top: 14px;
    border-top: 1px solid var(--border);
  }
  .stat-item,
  .stat-item dd {
    margin: 0;
    min-width: 0;
  }
  .stat-item dt {
    white-space: nowrap;
  }
  .stat-item dd {
    text-align: end;
    font-size: 13px;
    font-weight: 550;
    overflow-wrap: anywhere;
  }
  .stat-item dd span {
    display: block;
  }
  @media (min-width: 920px) {
    .summary {
      grid-template-columns: repeat(4, minmax(0, 1fr));
    }
    .summary-pools {
      grid-column: span 2;
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .summary > .stat-item,
    .summary-pools .stat-item:nth-child(odd) {
      padding-inline-end: 16px;
    }
    .summary > .stat-item + .stat-item,
    .summary-pools .stat-item {
      border-inline-start: 1px solid var(--border);
      padding-inline-start: 16px;
    }
  }
  .nodes {
    min-width: 0;
    overflow: hidden;
  }
  .nodes-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 19px 22px;
  }
  .nodes-head :global(.btn) {
    min-height: 32px;
    white-space: nowrap;
  }
  .connection-note,
  .rejoin {
    display: flex;
    gap: 7px;
    align-items: center;
    padding: 0 22px 13px;
    margin: 0;
    color: var(--muted);
    font-size: 12px;
  }
  .rejoin {
    flex-wrap: wrap;
  }
  .rejoin button {
    border: 0;
    padding: 3px;
    color: var(--accent);
    background: none;
    font: inherit;
    text-decoration: underline;
  }
  .rejoin .close-rejoin {
    margin-left: auto;
    color: var(--muted);
  }
  .table-scroll {
    overflow: auto;
  }
  .member-table {
    width: 100%;
    border-collapse: collapse;
    color: var(--ink);
    text-align: left;
    font-size: 12px;
  }
  .member-table th {
    padding: 10px 14px;
    background: var(--bg);
    color: var(--muted);
    font-weight: 500;
    border-block: 1px solid var(--line);
    text-align: start;
  }
  .member-table td {
    padding: 13px 14px;
    border-bottom: 1px solid var(--line);
  }
  .member-table tr:last-child td {
    border-bottom: 0;
  }
  .member-table tr > :first-child {
    padding-left: 22px;
  }
  .member-table tr > :last-child {
    padding-right: 22px;
  }
  .member-table .member-actions {
    text-align: end;
  }
  .name-cell {
    font-weight: 550;
    overflow-wrap: anywhere;
  }
  .addresses {
    display: grid;
    gap: 2px;
    overflow-wrap: anywhere;
  }
  .addresses small,
  .auth-label {
    font-size: 11px;
    color: var(--muted);
  }
  .auth-cell {
    white-space: nowrap;
  }
  .auth-cell :global(.ui-switch) {
    vertical-align: middle;
  }
  .auth-label {
    margin-left: 5px;
  }
  .connection {
    display: inline-flex;
    align-items: center;
    padding: 4px 7px;
    border: 1px solid transparent;
    border-radius: 4px;
    background: var(--success-soft);
    color: var(--success);
    font-size: 12px;
    line-height: 1.1;
  }
  .connection.offline {
    border-color: var(--line);
    color: var(--muted);
    background: transparent;
  }
  .connection.relayed {
    color: var(--ink);
    background: var(--soft);
  }
  .nodes-empty {
    min-height: 200px;
    padding: 24px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    color: var(--muted);
    text-align: center;
  }
  .nodes-empty h1,
  .nodes-empty h3 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    color: var(--ink);
  }
  .nodes-empty p,
  .confirm-text {
    margin: 0;
    font-size: 13px;
  }
  .confirm-text {
    overflow-wrap: anywhere;
  }
  .confirm-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
  @media (max-width: 768px) {
    .detail-hero {
      padding: 14px 16px;
    }
    .nodes-head {
      padding: 16px;
      gap: 8px;
    }
    .member-table,
    .member-table tbody {
      display: block;
    }
    .member-table thead {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
    .member-table tbody tr {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 10px 18px;
      position: relative;
      padding: 16px;
      border-top: 1px solid var(--line);
    }
    .member-table tr td,
    .member-table tr td:first-child,
    .member-table tr td:last-child {
      white-space: normal;
      overflow-wrap: anywhere;
      padding: 0;
      border: 0;
    }
    .member-table td[data-label]::before {
      display: block;
      content: attr(data-label);
      font-family: inherit;
      color: var(--muted);
      font-size: 11px;
      margin-bottom: 3px;
    }
    .member-table .name-cell {
      order: -1;
      grid-column: 1 / -1;
      padding-inline-end: 42px;
      font-size: 13px;
    }
    .member-table .name-cell::before {
      display: none;
    }
    .member-actions {
      position: absolute;
      right: 12px;
      top: 11px;
    }
    .connection-note,
    .rejoin {
      padding: 0 16px 12px;
    }
  }
  @media (max-width: 600px) {
    .network-details :global([role='tablist']) {
      gap: 0;
      padding-inline: 2px;
    }
    .network-details :global([role='tab']) {
      flex: 1;
      min-width: 0;
      padding-inline: 4px;
    }
  }
</style>
