<script lang="ts">
  import { Switch } from 'bits-ui';
  import { tick } from 'svelte';
  import { t, twoFactorEnabled } from './state.svelte';
  import SecurityDialog, { type SecurityAction } from './SecurityDialog.svelte';

  let action = $state<Exclude<SecurityAction, 'login'> | null>(null);
  let completed = $state<typeof action>(null);
  let trigger: HTMLElement | null = null;

  function open(next: Exclude<SecurityAction, 'login'>) {
    trigger = document.activeElement as HTMLElement;
    completed = null;
    action = next;
  }
  async function close() {
    action = null;
    await tick();
    trigger?.focus();
  }
</script>

<div class="setting-row">
  <span>{t('managementPassword')}</span>
  <button class="btn" type="button" onclick={() => open('password')}>
    {t('changePassword')}
  </button>
</div>
<div class="setting-row">
  <span>{t('twoFactor')}</span>
  <Switch.Root
    type="button"
    class="ui-switch"
    aria-label={t('twoFactor')}
    bind:checked={() => twoFactorEnabled(), (enabled) => open(enabled ? 'enable' : 'disable')}
  >
    <Switch.Thumb class="ui-switch-thumb" />
  </Switch.Root>
</div>
{#if completed}
  <p class="security-result" role="status">
    {completed === 'password'
      ? t('passwordChanged')
      : completed === 'enable'
        ? t('twoFactorEnabled')
        : t('twoFactorDisabled')}
  </p>
{/if}
{#if action}
  <SecurityDialog
    kind={action}
    onclose={close}
    oncomplete={() => {
      completed = action;
      void close();
    }}
  />
{/if}

<style>
  .security-result {
    margin: 8px 0 0;
    font-size: 12px;
    color: var(--ink);
  }
</style>
