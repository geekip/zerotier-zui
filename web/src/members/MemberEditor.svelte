<script lang="ts">
  import { Switch } from 'bits-ui';
  import { untrack } from 'svelte';
  import { Plus, X } from '@lucide/svelte';
  import { live } from '../api';
  import { writeNetwork, type Member, type Network } from '../mock/networks.svelte';
  import { t } from '../settings/state.svelte';
  import Modal from '../ui/Modal.svelte';
  import { newMember, parseMemberIp } from './addresses';

  let {
    network,
    member,
    onclose,
    onsaved,
  }: {
    network: Network;
    member?: Member;
    onclose: () => void;
    onsaved: (id: string) => void;
  } = $props();

  // The modal owns its draft, so cancelling never changes a member row.
  const initial = untrack(() => member);
  let id = $state(initial?.id ?? '');
  let name = $state(initial?.name ?? '');
  let bridge = $state(initial?.bridge ?? false);
  let autoIp = $state(initial?.autoIp ?? true);
  let ips = $state(initial ? [...initial.ips] : []);
  let address = $state('');
  let error = $state('');
  let busy = $state(false);
  let addressInput: HTMLInputElement;

  function addIp(): boolean {
    const ip = parseMemberIp(address);
    if (!ip) {
      error = t('invalidIp');
    } else if (ips.some((existing) => parseMemberIp(existing) === ip)) {
      error = t('duplicateMemberIp');
    } else {
      ips.push(ip);
      address = '';
      error = '';
      return true;
    }
    addressInput.focus();
    return false;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    const nodeId = id.trim().toLowerCase();
    if (!/^[0-9a-f]{10}$/.test(nodeId)) {
      error = t('invalidNodeId');
      return;
    }
    if (!member && network.members.some((item) => item.id.toLowerCase() === nodeId)) {
      error = t('duplicateNode');
      return;
    }
    if (address.trim() && !addIp()) return;
    const fields = { name: name.trim(), bridge, autoIp, ips: [...ips] };
    if (live) {
      if (busy) return;
      busy = true;
      try {
        const path = '/' + network.id + '/members';
        if (initial) {
          const changes: Record<string, unknown> = Object.fromEntries(Object.entries(fields).filter(([key, value]) =>
            JSON.stringify(initial[key as keyof typeof fields]) !== JSON.stringify(value)));
          if ('ips' in changes) changes.base = { ips: initial.ips };
          if (Object.keys(changes).length) await writeNetwork(path + '/' + nodeId, 'PATCH', changes);
        } else {
          await writeNetwork(path, 'POST', { id: nodeId, ...fields });
        }
      } catch (err) {
        error = (err as Error).message;
        return;
      } finally {
        busy = false;
      }
    } else if (member) Object.assign(member, fields);
    else network.members.push({ ...newMember(nodeId), ...fields });
    onsaved(nodeId);
  }
</script>

<Modal title={member ? t('editNode') : t('addNode')} description={network.name} {onclose}>
  <form class="member-form" onsubmit={save}>
    <label class="field field-label">
      <span>{t('nodeId')}</span>
      <input
        class="text-input mono"
        bind:value={id}
        oninput={() => (error = '')}
        readonly={!!member}
        placeholder="a1b2c3d4e5"
        spellcheck="false"
        autocapitalize="none"
        autocomplete="off"
        required
      />
    </label>
    <label class="field field-label">
      <span>{t('nodeName')}</span>
      <input class="text-input" bind:value={name} autocomplete="off" placeholder={t('optionalName')} />
    </label>
    <div class="switch-row">
      <label class="field-label" for="member-bridge">{t('ethernetBridging')}</label>
      <Switch.Root id="member-bridge" class="ui-switch" bind:checked={bridge}>
        <Switch.Thumb class="ui-switch-thumb" />
      </Switch.Root>
    </div>
    <div class="switch-row">
      <label class="field-label" for="member-autoIp">{t('autoAssignIp')}</label>
      <Switch.Root id="member-autoIp" class="ui-switch" bind:checked={autoIp}>
        <Switch.Thumb class="ui-switch-thumb" />
      </Switch.Root>
    </div>
    <div class="add-ip">
      <label class="field field-label">
        <span>{t('ipAddress')}</span>
        <input
          class="text-input mono"
          bind:this={addressInput}
          bind:value={address}
          oninput={() => (error = '')}
          placeholder={t('ipAddressPlaceholder')}
          spellcheck="false"
          autocomplete="off"
          onkeydown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              addIp();
            }
          }}
        />
      </label>
      <button type="button" class="btn" onclick={addIp} disabled={!address.trim()}>
        <Plus size={15} />{t('add')}
      </button>
    </div>
    {#if ips.length}
      <div class="ip-chips">
        {#each ips as ip (ip)}
          <div class="ip-chip mono">
            {ip}
            <button
              type="button"
              aria-label={t('removeAddress', { address: ip })}
              onclick={() => (ips = ips.filter((item) => item !== ip))}
            >
              <X size={13} />
            </button>
          </div>
        {/each}
      </div>
    {/if}
    {#if error}<p class="form-error" role="alert">{error}</p>{/if}
    <footer>
      <button type="button" class="btn" onclick={onclose}>{t('cancel')}</button>
      <button type="submit" class="btn primary" disabled={busy}>{member ? t('save') : t('addNode')}</button>
    </footer>
  </form>
</Modal>

<style>
  .member-form {
    display: grid;
    gap: 12px;
  }
  .switch-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    min-height: 30px;
  }
  .switch-row label {
    cursor: pointer;
  }
  .add-ip {
    display: flex;
    align-items: flex-end;
    gap: 8px;
  }
  .add-ip .field {
    flex: 1;
  }
  .ip-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .ip-chip {
    display: flex;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--line);
    border-radius: 4px;
    padding: 3px 5px 3px 8px;
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .ip-chip button {
    border: 0;
    color: var(--muted);
    background: transparent;
    display: grid;
    place-items: center;
    padding: 4px;
    border-radius: 4px;
  }
  .ip-chip button:hover {
    background: var(--soft);
    color: var(--ink);
  }
  .form-error {
    margin: 0;
    color: var(--danger);
    font-size: 12px;
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
