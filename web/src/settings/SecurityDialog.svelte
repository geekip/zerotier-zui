<script module lang="ts">
  export type SecurityAction = 'password' | 'enable' | 'disable' | 'login';
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { Check, Copy } from '@lucide/svelte';
  import { Dialog } from 'bits-ui';
  import copyText from 'clipboard-copy';
  import { loginWithCode, makeSecret, setFactor, t, updatePassword } from './state.svelte';

  let {
    kind,
    onclose,
    oncomplete,
    onexpired,
  }: {
    kind: SecurityAction;
    onclose: () => void;
    oncomplete: () => void;
    onexpired?: () => void;
  } = $props();
  const id = $props.id();
  const secret = untrack(() => (kind === 'enable' ? makeSecret() : ''));
  const image = secret ? bindingQr(secret) : undefined;
  async function bindingQr(key: string) {
    const { default: QRCode } = await import('qrcode');
    const uri = 'otpauth://totp/ZUI:admin?secret=' + key + '&issuer=ZUI&digits=6&period=30';
    return QRCode.toDataURL(uri, { width: 176, margin: 4 });
  }
  let current = $state(''),
    next = $state(''),
    repeat = $state(''),
    code = $state('');
  let problem = $state<{ field: string; text: string } | null>(null);
  let keyInput = $state<HTMLInputElement>();
  let copy = $state<'copied' | 'manual' | ''>('');
  const title = $derived(
    kind === 'password'
      ? t('changeManagementPassword')
      : kind === 'enable'
        ? t('setupTwoFactor')
        : kind === 'disable'
          ? t('disableTwoFactor')
          : t('twoStepVerification'),
  );
  const description = $derived(
    kind === 'password'
      ? t('changePasswordHelp')
      : kind === 'enable'
        ? t('setupTwoFactorHelp')
        : kind === 'disable'
          ? t('disableTwoFactorHelp')
          : t('loginCodeHelp'),
  );

  function invalid(field: string, text: string) {
    problem = { field, text };
    document.getElementById(id + '-' + field)?.focus();
  }
  let busy = $state(false);
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    try {
      await submit();
    } catch (err) {
      invalid('request', (err as Error).message);
    } finally {
      busy = false;
    }
  }
  async function submit() {
    problem = null;
    if (kind !== 'login' && !current) return invalid('current', t('currentPasswordRequired'));
    if (kind === 'password') {
      if (!next.trim()) return invalid('next', t('newPasswordRequired'));
      if (next !== repeat) return invalid('repeat', t('passwordsDiffer'));
      if (!(await updatePassword(current, next))) return invalid('current', t('currentPasswordIncorrect'));
    } else {
      if (!/^[0-9]{6}$/.test(code)) return invalid('code', t('sixDigitCodeRequired'));
      const result = kind === 'login' ? await loginWithCode(code) : await setFactor(current, code, secret);
      if (result === 'expired') {
        onexpired?.();
        return;
      }
      if (result === 'password') return invalid('current', t('currentPasswordIncorrect'));
      if (result !== 'ok') return invalid('code', t('codeInvalidOrUsed'));
    }
    oncomplete();
  }
  async function copyKey() {
    try {
      await copyText(secret);
      copy = 'copied';
    } catch {
      keyInput?.focus();
      keyInput?.select();
      copy = 'manual';
    }
  }
</script>

{#snippet passwordField(field: string, label: string, value: string, change: (v: string) => void)}
  <div class="security-field">
    <label class="field-label" for={id + '-' + field}>{label}</label>
    <input
      class="text-input"
      id={id + '-' + field}
      type="password"
      required
      autocomplete={field === 'current' ? 'current-password' : 'new-password'}
      {value}
      oninput={(event) => change(event.currentTarget.value)}
      aria-invalid={problem?.field === field}
      aria-describedby={problem?.field === field ? id + '-error' : undefined}
    />
    {#if problem?.field === field}<p id={id + '-error'} class="security-error" role="alert">
        {problem.text}
      </p>{/if}
  </div>
{/snippet}

<Dialog.Root
  open
  onOpenChange={(open) => {
    if (!open) onclose();
  }}
>
  <Dialog.Portal>
    <Dialog.Overlay class="modal-overlay security-overlay" />
    <Dialog.Content class="modal-card security-dialog">
      <div class="modal-head">
        <div>
          <Dialog.Title class="modal-title">{title}</Dialog.Title>
          <Dialog.Description class="modal-description">{description}</Dialog.Description>
        </div>
      </div>
      <div class="modal-body">
        <form class="security-form" novalidate onsubmit={save} oninput={() => (problem = null)}>
          {#if kind !== 'login'}
            {@render passwordField('current', t('currentPassword'), current, (v) => (current = v))}
          {/if}
          {#if kind === 'password'}
            {@render passwordField('next', t('newPassword'), next, (v) => (next = v))}
            {@render passwordField('repeat', t('confirmNewPassword'), repeat, (v) => (repeat = v))}
          {:else}
            {#if kind === 'enable'}
              <div class="security-binding">
                {#await image then url}<img src={url} alt={t('authenticatorQrAlt')} />{:catch}<p>
                    {t('manualKeyHelp')}
                  </p>{/await}
                <div class="security-field">
                  <label class="field-label" for={id + '-key'}>{t('setupKey')}</label>
                  <div class="security-key">
                    <input
                      class="text-input mono"
                      id={id + '-key'}
                      bind:this={keyInput}
                      value={secret}
                      readonly
                      spellcheck="false"
                    />
                    <button
                      class="icon-btn"
                      type="button"
                      aria-label={t('copyKey')}
                      title={t('copyKey')}
                      onclick={copyKey}
                    >
                      {#if copy === 'copied'}<Check size={16} />{:else}<Copy size={16} />{/if}
                    </button>
                  </div>
                  {#if copy}<p class="copy-feedback" role="status">
                      {copy === 'copied' ? t('keyCopied') : t('manualKeyCopy')}
                    </p>{/if}
                </div>
              </div>
            {/if}
            <div class="security-field">
              <label class="field-label" for={id + '-code'}>{t('verificationCode')}</label>
              <input
                class="text-input"
                id={id + '-code'}
                bind:value={code}
                type="text"
                required
                inputmode="numeric"
                autocomplete="one-time-code"
                maxlength="6"
                pattern={'[0-9]{6}'}
                aria-invalid={problem?.field === 'code'}
                aria-describedby={problem?.field === 'code' ? id + '-error' : undefined}
              />
              {#if problem?.field === 'code'}<p id={id + '-error'} class="security-error" role="alert">
                  {problem.text}
                </p>{/if}
            </div>
          {/if}
          {#if kind === 'login'}
            <details class="recovery">
              <summary>{t('lostAuthenticator')}</summary>
              <p>
                {t('recoveryHelp')}
              </p>
            </details>
          {/if}
          {#if problem?.field === 'request'}<p class="security-error" role="alert">{problem.text}</p>{/if}
          <div class="dialog-actions">
            <button class="btn" type="button" onclick={onclose}>{t('cancel')}</button>
            <button class="btn primary" type="submit" disabled={busy}>
              {kind === 'password'
                ? t('savePassword')
                : kind === 'enable'
                  ? t('verifyEnable')
                  : kind === 'disable'
                    ? t('verifyDisable')
                    : t('verifySignIn')}
            </button>
          </div>
        </form>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.security-overlay) {
    z-index: 111;
  }
  :global(.security-dialog) {
    width: min(430px, calc(100vw - 28px));
    z-index: 112;
  }
  .security-form,
  .security-field,
  .security-binding {
    display: grid;
    gap: 12px;
  }
  .security-field {
    gap: 6px;
    min-width: 0;
  }
  .security-error,
  .copy-feedback,
  .recovery {
    margin: 0;
    font-size: 12px;
    line-height: 1.5;
  }
  .security-error {
    color: var(--danger);
  }
  .copy-feedback,
  .recovery {
    color: var(--muted);
  }
  .recovery summary {
    cursor: pointer;
  }
  .security-binding {
    justify-items: center;
  }
  .security-binding img {
    width: 144px;
    height: 144px;
    image-rendering: pixelated;
  }
  .security-binding .security-field {
    width: 100%;
  }
  .security-key {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .security-key button {
    flex: none;
  }
  .security-form .dialog-actions {
    margin-top: 4px;
  }
</style>
