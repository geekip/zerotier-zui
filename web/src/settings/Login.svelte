<script lang="ts">
  import { ArrowRight, Eye, EyeOff, KeyRound, Play } from '@lucide/svelte';
  import { live } from '../api';
  import { tick } from 'svelte';
  import SettingsMenu from '../ui/SettingsMenu.svelte';
  import Logo from '../ui/Logo.svelte';
  import SecurityDialog from './SecurityDialog.svelte';
  import {
    auth,
    settings,
    t,
    loginWithPassword,
    demoAvailable,
    demoPassword,
    controlZui,
  } from './state.svelte';

  let password = $state('');
  let second = $state(false);
  let visible = $state(false);
  let error = $state<'required' | 'password' | 'expired' | null>(null);
  let passwordInput = $state<HTMLInputElement>();

  let requestError = $state('');
  let busy = $state(false);
  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!password) {
      error = 'required';
      passwordInput?.focus();
      return;
    }
    if (busy) return;
    let result;
    busy = true;
    requestError = '';
    try {
      result = await loginWithPassword(password);
    } catch (err) {
      requestError = (err as Error).message;
      return;
    } finally {
      busy = false;
    }
    if (result === 'invalid') {
      error = 'password';
      passwordInput?.focus();
      return;
    }
    password = '';
    error = null;
    second = result === 'totp';
  }
  async function closeChallenge(expired = false) {
    second = false;
    error = expired ? 'expired' : null;
    await tick();
    passwordInput?.focus();
  }
</script>

<main class="login-screen" aria-label={t('adminSignIn')}>
  <section class="login-card">
    <div class="login-heading">
      <h1 class="brand-title"><Logo title={settings.title} /></h1>
      <SettingsMenu />
    </div>
    {#if settings.zuiRunning}
      <form novalidate onsubmit={submit}>
        <div>
          <div class="input-group">
            <KeyRound size={16} />
            <input
              bind:this={passwordInput}
              bind:value={password}
              type={visible ? 'text' : 'password'}
              autocomplete="current-password"
              required
              placeholder={t('managementPassword')}
              aria-label={t('managementPassword')}
              aria-describedby={error ? 'login-error' : 'login-help'}
              aria-invalid={!!error}
              oninput={() => (error = null)}
            />
            <button
              class="reveal"
              type="button"
              aria-label={visible ? t('hidePassword') : t('showPassword')}
              onclick={() => (visible = !visible)}
            >
              {#if visible}<EyeOff size={15} />{:else}<Eye size={15} />{/if}
            </button>
          </div>
          {#if error}<p id="login-error" class="login-error" role="alert">
              {error === 'expired'
                ? t('challengeExpired')
                : error === 'required'
                  ? t('enterManagementPassword')
                  : t('incorrectPassword')}
            </p>{/if}
        </div>
        {#if requestError || (live && auth.error)}<p role="alert" class="login-error">{requestError || auth.error}</p>{/if}
        <button class="btn primary login-action" type="submit" disabled={busy}>
          {t('signIn')}<ArrowRight size={16} />
        </button>
      </form>
      {#if demoAvailable()}
        <div class="demo-access">
          <p id="login-help">{t('demoPassword')} <code>{demoPassword}</code></p>
          <button class="try-demo" onclick={() => loginWithPassword(demoPassword)}>
            {t('tryDemo')}
          </button>
        </div>
      {:else}
        <p class="login-help" id="login-help">
          {t(live ? 'serverPasswordHelp' : 'configuredPasswordHelp')}
        </p>
      {/if}
    {:else}
      <p class="login-help" role="status">
        {live ? t(auth.restartUrl ? 'liveRestarting' : 'liveStopped') : t('zuiStopped')}
      </p>
      {#if live}
        {#if auth.restartUrl}<a href={auth.restartUrl}>{auth.restartUrl}</a>{/if}
      {:else}
      <button class="btn primary login-action" onclick={() => controlZui('start')}>
        {t('startSimulatedZui')}<Play size={16} />
      </button>
      {/if}
    {/if}
  </section>
</main>

{#if second && settings.zuiRunning}
  <SecurityDialog
    kind="login"
    oncomplete={() => (second = false)}
    onclose={() => closeChallenge()}
    onexpired={() => closeChallenge(true)}
  />
{/if}

<style>
  .login-heading {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  .login-heading h1 {
    margin: 0;
    font-size: 30px;
    line-height: 1.1;
    font-weight: 650;
    letter-spacing: -0.05em;
    overflow-wrap: anywhere;
  }
  form {
    display: grid;
    gap: 15px;
    margin-top: 27px;
  }
  .reveal {
    display: grid;
    place-items: center;
    padding: 4px 2px;
    border: none;
    background: transparent;
    color: var(--muted);
  }
  .login-action {
    width: 100%;
    height: 39px;
    justify-content: space-between;
  }
  .demo-access {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    margin-top: 21px;
  }
  .demo-access p,
  .try-demo,
  .login-help,
  .login-error {
    font-size: 12px;
    line-height: 1.6;
  }
  .demo-access p,
  .login-help {
    color: var(--muted);
  }
  .demo-access p {
    margin: 0;
  }
  .demo-access code {
    color: var(--ink);
  }
  .try-demo {
    padding: 0;
    background: none;
    border: 0;
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .login-help {
    margin: 21px 0 0;
  }
  .login-help + .login-action {
    margin-top: 15px;
  }
  .login-error {
    margin: 6px 0 0;
    color: var(--danger);
  }
</style>
