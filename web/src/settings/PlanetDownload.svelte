<script lang="ts">
  import { onMount } from 'svelte';
  import { FileDown } from '@lucide/svelte';
  import Logo from '../ui/Logo.svelte';
  import { t } from './state.svelte';
  import { sharedWorld, downloadWorld } from './planet.svelte';
  const world = sharedWorld();
  onMount(() => {
    if (world) downloadWorld(world);
  });
</script>

<main class="public-planet">
  <section class="surface">
    <h1 class="brand-title"><Logo title={t('planetRootFile')} /></h1>
    {#if world}<p>
        {t('sampleDownloadHelp')}
      </p>
      <p><code>{t('worldId')} · {world.id}</code></p>
      <button class="btn primary" onclick={() => downloadWorld(world)}>
        <FileDown size={16} />{t('downloadFile')}
      </button>
    {:else}<p>{t('invalidPlanetLink')}</p>{/if}
  </section>
</main>

<style>
  .public-planet {
    display: grid;
    place-items: center;
    padding: 20px 20px 0;
  }
  .public-planet section {
    max-width: 460px;
    border: 1px solid var(--line);
    background: var(--panel);
    border-radius: 14px;
    padding: 32px;
  }
  .public-planet h1 {
    font-size: 28px;
    letter-spacing: -0.04em;
  }
  .public-planet p {
    font-size: 14px;
    color: var(--muted);
    line-height: 1.6;
  }
  .public-planet button {
    margin-top: 12px;
  }
</style>
