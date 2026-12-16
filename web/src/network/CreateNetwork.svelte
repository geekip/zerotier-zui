<script lang="ts">
  import { Globe, LockKeyhole } from '@lucide/svelte';
  import Modal from '../ui/Modal.svelte';
  import { live } from '../api';
  import defaultRules from './default.flow?raw';
  import { consumeNoteFailure } from '../mock/faults.svelte';
  import { addNetwork, networks, writeNetwork } from '../mock/networks.svelte';
  import { t } from '../settings/state.svelte';
  let { onclose, onsave }: { onclose: () => void; onsave: () => void } = $props();
  let name = $state(''),
    description = $state(''),
    isPrivate = $state(true),
    error = $state(false);
  let createdId = $state('');
  let problem = $state('');
  let partial = $state<'description' | 'source' | 'metadata'>();
  let busy = $state(false);
  const created = $derived(networks.find((network) => network.id === createdId));
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!name.trim()) {
      error = true;
      return;
    }
    if (live) {
      if (busy) return;
      busy = true;
      problem = '';
      try {
        if (!createdId) {
          const result = await writeNetwork('', 'POST', { name: name.trim(), description: description.trim(), private: isPrivate });
          if (result.partial) {
            createdId = result.id;
            partial = result.partial;
            problem = result.message ?? '';
            return;
          }
        } else {
          if (partial !== 'source') {
            const result = await writeNetwork('/' + createdId, 'PATCH', { description: description.trim() });
            if (result.partial) {
              problem = result.message ?? t('descriptionWriteFailed');
              return;
            }
            if (partial === 'metadata') partial = 'source';
          }
          if (partial === 'source') {
            const result = await writeNetwork('/' + createdId + '/rules/source', 'PUT', { source: defaultRules });
            if (result.partial) {
              problem = result.message ?? t('rulesSourceWriteFailed');
              return;
            }
          }
        }
      } catch (err) {
        problem = (err as Error).message;
        return;
      } finally {
        busy = false;
      }
    } else if (createdId) {
      if (!created) return;
      created.description = description.trim();
    } else {
      const missingDescription = description.trim() && consumeNoteFailure();
      const id = addNetwork(name, missingDescription ? '' : description, isPrivate);
      if (missingDescription) {
        createdId = id;
        return;
      }
    }
    onsave();
  }
</script>

<Modal title={t('createNetwork')} {onclose}>
  <form onsubmit={save} class="create-form">
    {#if createdId}<div class="partial-save" role="alert">
        {#if partial === 'metadata'}{t('createdWithoutMetadata')}
        {:else if partial === 'source'}{t('createdWithoutSource')}
        {:else}{live || created ? t('createdWithoutDescription') : t('deletedNetwork')}{/if}
        <code>{createdId}</code>
      </div>{/if}
    <label class="field field-label">
      <span>{t('name')}</span><input
        class="text-input"
        aria-invalid={error}
        aria-describedby={error ? 'network-name-error' : undefined}
        required
        disabled={!!createdId}
        bind:value={name}
        oninput={() => (error = false)}
        placeholder={t('enterNetworkName')}
      />
    </label>
    {#if error}<p id="network-name-error" class="form-error" role="alert">
        {t('requiredNetworkName')}
      </p>{/if}
    <label class="field field-label">
      <span>{t('description')} <small>{t('optional')}</small></span><textarea
        class="text-input"
        rows="2"
        disabled={partial === 'source'}
        bind:value={description}></textarea>
    </label>
    <fieldset class="privacy-options" disabled={!!createdId}>
      <legend class="field-label">{t('access')}</legend>
      <label>
        <input type="radio" name="access" bind:group={isPrivate} value={true} /><span>
          <strong><LockKeyhole size={15} />{t('privateNetwork')}</strong><small>
            {t('privateAccessHelp')}
          </small>
        </span>
      </label>
      <label>
        <input type="radio" name="access" bind:group={isPrivate} value={false} /><span>
          <strong><Globe size={15} />{t('publicNetwork')}</strong><small>
            {t('publicAccessHelp')}
          </small>
        </span>
      </label>
    </fieldset>
    {#if problem}<p class="form-error" role="alert">{problem}</p>{/if}
    <div class="dialog-actions">
      <button type="button" class="btn" onclick={onclose}>
        {createdId ? t('close') : t('cancel')}
      </button><button class="btn primary" type="submit" disabled={busy || (!live && !!createdId && !created)}>
        {createdId ? t(partial === 'source' ? 'saveSource' : partial === 'metadata' ? 'save' : 'saveDescription') : t('createNetwork')}
      </button>
    </div>
  </form>
</Modal>
