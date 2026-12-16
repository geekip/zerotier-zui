<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { Switch } from 'bits-ui';
  import {
    Check,
    Globe2,
    Layers3,
    LockKeyhole,
    Network as NetworkIcon,
    Plus,
    Radio,
    Route,
    Settings2,
    SlidersHorizontal,
    Trash2,
    TriangleAlert,
    X,
  } from '@lucide/svelte';
  import { t } from '../settings/state.svelte';
  import { live } from '../api';
  import { networkRead, writeNetwork, type Network } from '../mock/networks.svelte';
  import { generatedIps, parseMemberIp } from '../members/addresses';
  import { consumeNoteFailure } from '../mock/faults.svelte';
  import { canonicalIP, familyOf, networkPrefix, orderedRange } from './ip';

  let {
    network,
    active,
    notify,
    ondelete,
  }: {
    network: Network;
    active: boolean;
    notify: (message: string) => void;
    ondelete: () => void;
  } = $props();
  const families = [4, 6] as const;
  const sections = [
    { id: 'general', label: 'general', icon: Settings2 },
    { id: 'routes', label: 'managedRoutes', icon: Route },
    { id: 'ipv4', label: 'ipv4Assignment', icon: NetworkIcon },
    { id: 'ipv6', label: 'ipv6Assignment', icon: Layers3 },
    { id: 'dns', label: 'mtuDns', icon: SlidersHorizontal },
    { id: 'multicast', label: 'multicast', icon: Radio },
  ] as const;
  let content = $state<HTMLDivElement>();
  let activeSection = $state('general');
  let anchorScroll = -1;

  function goToSection(id: string) {
    const target = document.getElementById('network-config-' + id)!;
    target.focus({ preventScroll: true });
    target.scrollIntoView({ block: 'start' });
    activeSection = id;
    anchorScroll = window.scrollY;
  }

  function trackSection() {
    if (!content || anchorScroll === window.scrollY) return;
    anchorScroll = -1;
    const groups = content.children;
    const offset = parseFloat(getComputedStyle(groups[0]).scrollMarginTop) + 1;
    for (let i = groups.length - 1; i >= 0; i--) {
      if (groups[i].getBoundingClientRect().top <= offset || i === 0) {
        activeSection = sections[i].id;
        break;
      }
    }
  }

  $effect(() => {
    if (!active || !content) return;
    anchorScroll = -1;
    trackSection();
    window.addEventListener('scroll', trackSection);
    return () => window.removeEventListener('scroll', trackSection);
  });

  const editable = () => ({
    name: network.name,
    description: network.description,
    private: network.private,
    routes: network.routes.map((row) => ({ ...row })),
    pools: network.pools.map((row) => ({ ...row })),
    v4: network.v4,
    v6: network.v6,
    rfc4193: network.rfc4193,
    sixplane: network.sixplane,
    mtu: network.mtu,
    dnsDomain: network.dnsDomain,
    dnsServers: [...network.dnsServers],
    multicastLimit: network.multicastLimit,
    broadcast: network.broadcast,
  });
  let previous = untrack(editable);
  let draft = $state(structuredClone(previous));
  // Other tabs can change the network while this card is open. Keep local edits intact.
  $effect(() => {
    const latest = editable();
    untrack(() => {
      for (const key of Object.keys(latest) as (keyof typeof latest)[]) {
        if (JSON.stringify(previous[key]) === JSON.stringify(draft[key])) {
          Object.assign(draft, { [key]: latest[key] });
          Object.assign(previous, { [key]: latest[key] });
        }
      }
    });
  });
  let routeTarget = $state('');
  let routeVia = $state('');
  let range = $state({ 4: { start: '', end: '' }, 6: { start: '', end: '' } });
  let dnsIP = $state('');
  let error = $state<{ section: string; message: string }>();
  let alertElement = $state<HTMLParagraphElement>();
  let descriptionPending = $state(false);
  let busy = $state(false);
  let serverError = $state('');
  async function showError(section: string, message: string) {
    error = { section, message };
    await tick();
    alertElement?.scrollIntoView({ block: 'nearest' });
  }

  function addRoute() {
    const target = networkPrefix(routeTarget.trim());
    const via = routeVia.trim();
    if (!target) {
      showError('routes', t('invalidCidr'));
      return;
    }
    if (via && familyOf(via) !== familyOf(target.split('/')[0])) {
      showError('routes', t('nextHopFamily'));
      return;
    }
    const nextHop = via ? canonicalIP(via) : '';
    if (draft.routes.some((route) => route.target === target && route.via === nextHop)) {
      showError('routes', t('duplicateRoute'));
      return;
    }
    draft.routes.push({ target, via: nextHop });
    routeTarget = routeVia = '';
    error = undefined;
  }

  function addPool(family: 4 | 6) {
    const start = range[family].start.trim();
    const end = range[family].end.trim();
    if (familyOf(start) !== family || familyOf(end) !== family) {
      showError('ipv' + family, t('invalidPoolFamily', { family }));
      return;
    }
    if (!orderedRange(start, end)) {
      showError('ipv' + family, t('invalidRangeOrder'));
      return;
    }
    const pool = { start: canonicalIP(start), end: canonicalIP(end) };
    if (draft.pools.some((existing) => existing.start === pool.start && existing.end === pool.end)) {
      showError('ipv' + family, t('duplicateRange'));
      return;
    }
    draft.pools.push(pool);
    range[family] = { start: '', end: '' };
    error = undefined;
  }

  function addDNS() {
    if (!familyOf(dnsIP.trim())) {
      showError('dns', t('invalidDnsIp'));
      return;
    }
    const address = canonicalIP(dnsIP.trim());
    if (draft.dnsServers.includes(address)) {
      showError('dns', t('duplicateDnsServer'));
      return;
    }
    draft.dnsServers.push(address);
    dnsIP = '';
    error = undefined;
  }

  function nodeName(address: string) {
    const ip = parseMemberIp(address);
    if (!ip) return;
    return network.members.find((member) => member.name && (
      member.ips.some((assigned) => parseMemberIp(assigned) === ip) ||
      generatedIps(network, member).includes(ip)
    ))?.name;
  }

  async function saveDescription() {
    if (live) {
      await submitChanges({ description: draft.description.trim() });
      return;
    }
    const description = draft.description.trim();
    if (description !== network.description && consumeNoteFailure()) {
      descriptionPending = true;
      return;
    }
    network.description = description;
    draft.description = description;
    descriptionPending = false;
    notify(t('networkSettingsSaved'));
  }

  async function submitChanges(changes: Record<string, unknown>) {
    if (busy) return;
    busy = true;
    serverError = '';
    const submitted = $state.snapshot(draft);
    try {
      const result = await writeNetwork('/' + network.id, 'PATCH', changes);
      descriptionPending = result.partial === 'description';
      const current = networkRead.error ? submitted : editable();
      for (const key of Object.keys(submitted) as (keyof typeof submitted)[]) {
        if (!(key in changes || (key === 'pools' && ('pools4' in changes || 'pools6' in changes)))) continue;
        if (key === 'description' && descriptionPending) continue;
        if (JSON.stringify(draft[key]) === JSON.stringify(submitted[key])) {
          Object.assign(draft, { [key]: current[key] });
        }
        Object.assign(previous, { [key]: current[key] });
      }
      if (descriptionPending) serverError = result.message ?? '';
      else notify(t('networkSettingsSaved'));
    } catch (err) {
      serverError = (err as Error).message;
    } finally {
      busy = false;
    }
  }

  async function save() {
    error = undefined;
    serverError = '';
    if (!draft.name.trim()) {
      showError('general', t('requiredNetworkName'));
      return;
    }
    if (routeTarget.trim() || routeVia.trim()) {
      showError('routes', t('pendingRoute'));
      return;
    }
    for (const family of families) {
      if (
        (family === 4 ? draft.v4 : draft.v6) &&
        (range[family].start.trim() || range[family].end.trim())
      ) {
        showError(family === 4 ? 'ipv4' : 'ipv6', t('pendingRange'));
        return;
      }
    }
    if (!Number.isInteger(draft.mtu) || draft.mtu < 1280 || draft.mtu > 10000) {
      showError('dns', t('invalidMtu'));
      return;
    }
    if (dnsIP.trim()) {
      showError('dns', t('pendingDns'));
      return;
    }
    if (!Number.isInteger(draft.multicastLimit) || draft.multicastLimit < 0) {
      showError('multicast', t('invalidMulticastLimit'));
      return;
    }
    draft.name = draft.name.trim();
    draft.dnsDomain = draft.dnsDomain.trim();
    draft.description = draft.description.trim();
    const { pools, ...values } = $state.snapshot(draft);
    if (live) {
      const changes: Record<string, unknown> = Object.fromEntries(Object.entries(values).filter(([key, value]) =>
        JSON.stringify(previous[key as keyof typeof values]) !== JSON.stringify(value)));
      const base: Record<string, unknown> = {};
      for (const key of ['routes', 'dnsServers'] as const) {
        if (key in changes) base[key] = previous[key];
      }
      for (const family of families) {
        const matches = (pool: Network['pools'][number]) => familyOf(pool.start) === family;
        const next = pools.filter(matches);
        if (JSON.stringify(previous.pools.filter(matches)) !== JSON.stringify(next)) {
          changes['pools' + family] = next;
          base['pools' + family] = previous.pools.filter(matches);
        }
      }
      if (Object.keys(base).length) changes.base = base;
      if (Object.keys(changes).length) await submitChanges(changes);
      else notify(t('networkSettingsSaved'));
    } else {
      const { description, ...controllerSettings } = values;
      Object.assign(network, controllerSettings, { pools });
      await saveDescription();
    }
  }
</script>

{#snippet toggle(label: string, value: boolean, set: (value: boolean) => void)}
  <div class="switch-row">
    <span class="field-label">{label}</span>
    <Switch.Root checked={value} onCheckedChange={set} aria-label={label} class="ui-switch">
      <Switch.Thumb class="ui-switch-thumb" />
    </Switch.Root>
  </div>
{/snippet}

{#snippet descriptionField()}
  <label class="field field-label">
    {t('description')}
    <textarea class="text-input" rows="2" bind:value={draft.description}></textarea>
  </label>
{/snippet}

{#snippet sectionError(section: string)}
  {#if error?.section === section}
    <p bind:this={alertElement} class="editor-error" role="alert">
      <TriangleAlert size={16} />{error.message}
    </p>
  {/if}
{/snippet}

<section class="surface config-card" aria-label={t('networkSettings')}>
  {#if descriptionPending}
    <div class="pending-content">
      <p class="partial-notice" role="alert">
        <TriangleAlert size={16} />{t('descriptionWriteFailed')}
      </p>
      {@render descriptionField()}
    </div>
  {:else}
    <div class="editor-grid">
      <nav class="section-nav" aria-label={t('networkSettingsSections')}>
        {#each sections as section}
          <button
            type="button"
            aria-controls={'network-config-' + section.id}
            aria-current={activeSection === section.id ? 'location' : undefined}
            onclick={() => goToSection(section.id)}
          >
            <section.icon size={15} />{t(section.label)}
          </button>
        {/each}
      </nav>
      <div class="editor-sections" bind:this={content}>
        <section
          id="network-config-general"
          class="editor-content"
          tabindex="-1"
          aria-label={t('general')}
        >
          <h3>{t('general')}</h3>
          <label class="field field-label">
            {t('networkId')}
            <input class="text-input mono" readonly value={network.id} />
          </label>
          <label class="field field-label">
            {t('networkName')}
            <input class="text-input" bind:value={draft.name} required />
          </label>
          {@render descriptionField()}
          <fieldset class="permission">
            <legend class="field-label">{t('networkAccess')}</legend>
            <div class="privacy-options">
              <button
                type="button"
                aria-pressed={draft.private}
                class:selected={draft.private}
                onclick={() => (draft.private = true)}
              >
                <LockKeyhole size={16} />{t('privateAccess')}{#if draft.private}<Check
                    size={14}
                  />{/if}
              </button>
              <button
                type="button"
                aria-pressed={!draft.private}
                class:selected={!draft.private}
                onclick={() => (draft.private = false)}
              >
                <Globe2 size={16} />{t('publicAccess')}{#if !draft.private}<Check size={14} />{/if}
              </button>
            </div>
            <p class="hint">{draft.private ? t('privateAccessHint') : t('publicAccessHint')}</p>
          </fieldset>
          {@render sectionError('general')}
        </section>
        <section
          id="network-config-routes"
          class="editor-content"
          tabindex="-1"
          aria-label={t('managedRoutes')}
        >
          <h3>{t('managedRoutes')}</h3>
          <div class="table-scroll">
            <table class="settings-table">
              <thead>
                <tr>
                  <th>{t('destination')}</th><th>{t('nextHop')}</th><th>{t('member')}</th><th></th>
                </tr>
              </thead>
              <tbody>
                {#each draft.routes as route, index}
                  <tr>
                    <td class="mono">{route.target}</td><td class:mono={route.via}>
                      {route.via || t('direct')}
                    </td>
                    <td>{nodeName(route.via) ?? '—'}</td>
                    <td>
                      <button
                        class="remove"
                        aria-label={t('removeRoute', { target: route.target })}
                        onclick={() => draft.routes.splice(index, 1)}
                      >
                        <Trash2 size={15} />
                      </button>
                    </td>
                  </tr>
                {:else}
                  <tr><td class="empty-cell" colspan="4">{t('emptyRoutes')}</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
          <div class="adder">
            <label class="field field-label">
              {t('destinationCidr')}<input
                class="text-input mono"
                bind:value={routeTarget}
                placeholder="10.0.0.0/24"
              />
            </label>
            <label class="field field-label">
              {t('nextHop')}<input
                class="text-input mono"
                bind:value={routeVia}
                placeholder={t('directPlaceholder')}
              />
            </label>
            <button class="btn" type="button" onclick={addRoute}><Plus size={15} />{t('add')}</button>
          </div>
          {@render sectionError('routes')}
        </section>
        {#each families as family}
          {@const title = t(family === 4 ? 'ipv4Assignment' : 'ipv6Assignment')}
          <section
            id={'network-config-ipv' + family}
            class="editor-content"
            tabindex="-1"
            aria-label={title}
          >
            <h3>{title}</h3>
            {#if family === 6}
              {@render toggle(
                'ZeroTier RFC4193 (/128)',
                draft.rfc4193,
                (value) => (draft.rfc4193 = value),
              )}
              {@render toggle(
                'ZeroTier 6PLANE (/80)',
                draft.sixplane,
                (value) => (draft.sixplane = value),
              )}
            {/if}
            {@render toggle(t('automaticAllocation'), family === 4 ? draft.v4 : draft.v6, (value) => {
              if (family === 4) draft.v4 = value;
              else draft.v6 = value;
              error = undefined;
            })}
            {#if family === 4 ? draft.v4 : draft.v6}
              <div class="table-scroll">
                <table class="settings-table">
                  <thead><tr><th>{t('startIp')}</th><th>{t('endIp')}</th><th></th></tr></thead>
                  <tbody>
                    {#each draft.pools.filter((pool) => familyOf(pool.start) === family) as pool}
                      <tr>
                        <td class="mono">{pool.start}</td><td class="mono">{pool.end}</td><td>
                          <button
                            class="remove"
                            aria-label={t('removeRange', { start: pool.start })}
                            onclick={() => draft.pools.splice(draft.pools.indexOf(pool), 1)}
                          >
                            <Trash2 size={15} />
                          </button>
                        </td>
                      </tr>
                    {:else}
                      <tr><td class="empty-cell" colspan="3">{t('emptyRanges')}</td></tr>
                    {/each}
                  </tbody>
                </table>
              </div>
              <div class="adder">
                <label class="field field-label">
                  {t('startIp')}<input
                    class="text-input mono"
                    bind:value={range[family].start}
                    placeholder={family === 4 ? '10.0.0.10' : 'fd00::10'}
                  />
                </label>
                <label class="field field-label">
                  {t('endIp')}<input
                    class="text-input mono"
                    bind:value={range[family].end}
                    placeholder={family === 4 ? '10.0.0.250' : 'fd00::ff'}
                  />
                </label>
                <button type="button" class="btn" onclick={() => addPool(family)}>
                  <Plus size={15} />{t('add')}
                </button>
              </div>
            {:else}
              <p class="hint">{t('hiddenRangesHelp')}</p>
            {/if}
            {@render sectionError('ipv' + family)}
          </section>
        {/each}
        <section id="network-config-dns" class="editor-content" tabindex="-1" aria-label={t('mtuDns')}>
          <h3>{t('mtuDns')}</h3>
          <label class="field field-label">
            MTU<input class="text-input" type="number" min="1280" max="10000" bind:value={draft.mtu} />
            <span class="hint">{t('mtuHelp')}</span>
          </label>
          <label class="field field-label">
            {t('dnsSearchDomain')}<input class="text-input" bind:value={draft.dnsDomain} placeholder="home.arpa" />
            <span class="hint">{t('dnsClientRequirements')}</span>
          </label>
          <div class="adder dns-adder">
            <label class="field field-label">
              {t('dnsServerIp')}<input
                class="text-input mono"
                placeholder="192.0.2.53"
                bind:value={dnsIP}
                onkeydown={(event) => {
                  if (event.key === 'Enter') addDNS();
                }}
              />
            </label>
            <button class="btn" onclick={addDNS}><Plus size={15} />{t('add')}</button>
          </div>
          {#if draft.dnsServers.length}
            <div class="dns-tags">
              {#each draft.dnsServers as ip, index}
                {@const name = nodeName(ip)}
                <span class="dns-tag mono">
                  <span>{ip}{name ? `(${name})` : ''}</span><button
                    aria-label={t('removeDnsAddress', { address: ip })}
                    onclick={() => draft.dnsServers.splice(index, 1)}
                  >
                    <X size={13} />
                  </button>
                </span>
              {/each}
            </div>
          {/if}
          {@render sectionError('dns')}
        </section>
        <section
          id="network-config-multicast"
          class="editor-content"
          tabindex="-1"
          aria-label={t('multicast')}
        >
          <h3>{t('multicast')}</h3>
          <label class="field field-label">
            {t('multicastLimit')}<input class="text-input" type="number" min="0" bind:value={draft.multicastLimit} />
          </label>
          {@render toggle(t('enableBroadcast'), draft.broadcast, (value) => (draft.broadcast = value))}
          {@render sectionError('multicast')}
        </section>
      </div>
    </div>
  {/if}
  {#if serverError}<p class="editor-error" role="alert">{serverError}</p>{/if}
  <footer class="editor-actions">
    <button class="btn delete-network" onclick={ondelete}>{t('deleteNetwork')}</button>
    {#if descriptionPending}
      <button class="btn primary" disabled={busy} onclick={saveDescription}>{t('retryDescription')}</button>
    {:else}
      <button class="btn primary" disabled={busy} onclick={save}>{t('saveSettings')}</button>
    {/if}
  </footer>
</section>

<style>
  .config-card {
    --anchor-offset: calc(var(--topbar-height) + 12px);
    min-width: 0;
  }
  .pending-content {
    padding: 16px 18px;
  }
  .editor-grid {
    display: grid;
    grid-template-columns: 154px minmax(0, 1fr);
    align-items: start;
    padding-inline: 18px;
  }
  .section-nav {
    position: sticky;
    top: var(--anchor-offset);
    display: flex;
    flex-direction: column;
    gap: 2px;
    max-height: calc(100dvh - var(--anchor-offset) - 12px);
    overflow: auto;
    margin-block-start: 16px;
    padding-inline-end: 10px;
    background: var(--surface);
  }
  .section-nav button {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 9px;
    border-radius: 5px;
    font-size: 12px;
    text-align: start;
    color: var(--muted);
  }
  .section-nav button:hover,
  .section-nav button[aria-current] {
    color: var(--ink);
    background: var(--soft);
  }
  .section-nav button:focus-visible {
    outline-offset: -2px;
  }
  .editor-sections {
    display: grid;
    min-width: 0;
    gap: 28px;
    padding-block: 16px;
    padding-inline-start: 22px;
    border-inline-start: 1px solid var(--line);
  }
  .editor-content,
  .editor-error {
    scroll-margin-top: var(--anchor-offset);
  }
  .editor-content {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }
  h3 {
    margin: 0;
    padding-bottom: 8px;
    color: var(--ink);
    border-bottom: 1px solid var(--line);
    font-size: 14px;
    font-weight: 600;
  }
  .permission {
    border: 0;
    margin: 0;
    padding: 0;
    min-width: 0;
  }
  .permission .privacy-options {
    display: flex;
    gap: 6px;
    margin: 6px 0;
  }
  .privacy-options button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 9px;
    border-radius: 5px;
    border: 1px solid var(--line);
    background: var(--panel);
    color: var(--muted);
    font: inherit;
    font-size: 12px;
  }
  .privacy-options button.selected {
    background: var(--soft);
    color: var(--ink);
  }
  .hint {
    margin: 0;
    color: var(--muted);
    font-size: 11px;
    line-height: 1.6;
  }
  .editor-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    padding: 12px 18px;
    border-top: 1px solid var(--line);
  }
  .delete-network {
    color: var(--danger);
  }
  .partial-notice {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    margin: 0 0 14px;
    padding: 8px 10px;
    border: 1px solid color-mix(in srgb, var(--warning) 24%, var(--panel));
    border-radius: 6px;
    background: color-mix(in srgb, var(--warning) 8%, var(--panel));
    color: var(--ink);
    font-size: 12px;
    line-height: 1.5;
  }
  .partial-notice :global(svg) {
    flex: none;
    margin-top: 1px;
    color: var(--warning);
  }
  .switch-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    min-height: 34px;
    padding: 3px 0;
    border-bottom: 1px solid var(--line);
    font-size: 13px;
  }
  .table-scroll {
    max-width: 100%;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: 5px;
  }
  .settings-table {
    width: 100%;
    border-spacing: 0;
    text-align: left;
    font-size: 12px;
  }
  .settings-table th {
    background: var(--bg);
    color: var(--muted);
    font-weight: 500;
  }
  .settings-table td,
  .settings-table th {
    padding: 7px 9px;
    white-space: nowrap;
    text-align: start;
  }
  .settings-table td {
    border-top: 1px solid var(--line);
  }
  .settings-table td:last-child {
    text-align: end;
  }
  .settings-table td.empty-cell {
    padding: 16px;
    color: var(--muted);
    text-align: center;
  }
  .remove,
  .dns-tag button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
    background: transparent;
    border: 0;
    padding: 4px;
    border-radius: 4px;
  }
  .remove:hover,
  .dns-tag button:hover {
    color: var(--danger);
    background: var(--bg);
  }
  .adder {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
    align-items: end;
    gap: 8px;
  }
  .dns-adder {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .dns-tags {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .dns-tag {
    max-width: 100%;
    font-size: 12px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 4px 2px 7px;
    border: 1px solid var(--line);
    border-radius: 4px;
  }
  .dns-tag span {
    overflow-wrap: anywhere;
  }
  .editor-error {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    margin: 0;
    color: var(--danger);
    font-size: 12px;
    line-height: 1.5;
  }
  .editor-error :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  @media (max-width: 680px) {
    .config-card {
      --anchor-offset: calc(var(--topbar-height) + 58px);
    }
    .editor-grid {
      grid-template-columns: minmax(0, 1fr);
      gap: 14px;
      padding-block: 16px;
    }
    .section-nav {
      top: var(--topbar-height);
      z-index: 2;
      flex-direction: row;
      max-height: none;
      margin-block-start: 0;
      padding: 5px 0;
      border-bottom: 1px solid var(--line);
    }
    .editor-sections {
      padding: 0;
      border-inline-start: 0;
    }
    .section-nav button {
      flex: none;
      white-space: nowrap;
    }
  }
  @media (max-width: 480px) {
    .adder:not(.dns-adder) {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .adder:not(.dns-adder) :global(.btn) {
      grid-column: 1 / -1;
      justify-self: start;
    }
    .permission .privacy-options {
      flex-wrap: wrap;
    }
  }
</style>
