<script lang="ts">
  import { t } from '../settings/preferences.svelte';

  let { page, standalone = false }: {
    page: 'login' | 'home' | 'nodes' | 'configuration' | 'rules' | 'planet';
    standalone?: boolean;
  } = $props();
</script>

{#snippet bar(width: string, height = 12)}
  <span class="bone" style:width style:height={height + 'px'}></span>
{/snippet}

{#snippet list()}
  <div class="table-tools">
    {@render bar('min(245px, 58%)', 34)}{@render bar('90px', 32)}
  </div>
  <div class="list" style:--columns={page === 'nodes' ? 8 : 5}>
    {#each [0, 1, 2, 3] as row}
      <div class="row" class:heading={row === 0}>
        {#each Array(page === 'nodes' ? 8 : 5) as _}
          {@render bar(row === 0 ? '48%' : '74%')}
        {/each}
      </div>
    {/each}
  </div>
{/snippet}

<span class="reader-status" role="status">{t('loadingPage')}</span>
<div aria-hidden="true" data-skeleton={page} class:login-screen={page === 'login'}>
  {#if page === 'login' || page === 'planet'}
    <div class="login-card">
      <div class="between">{@render bar('72px', 30)}{#if page === 'login'}{@render bar('24px', 24)}{/if}</div>
      <div class="form-lines">
        {@render bar('100%', page === 'login' ? 34 : 12)}
        {@render bar(page === 'login' ? '100%' : '45%', 39)}
        {@render bar('76%')}
      </div>
    </div>
  {:else}
    {#if standalone}
      <div class="topbar"><div class="bar-inner">{@render bar('48px', 22)}{@render bar('26px', 22)}</div></div>
    {/if}
    <div class:workspace={standalone}>
      {#if page === 'home'}
        <div class="surface metrics">
          {#each [1, 2, 3] as _}<div>{@render bar('64px')}{@render bar('22px', 22)}</div>{/each}
        </div>
        <div class="surface network-table-panel">{@render list()}</div>
      {:else}
        <div class="surface overview">
          <div class="between">{@render bar('min(42%, 200px)', 24)}{@render bar('min(38%, 155px)', 16)}</div>
          <div class="stats">
            {#each [1, 2, 3, 4] as _}<div class="between">{@render bar('62px')}{@render bar('48px')}</div>{/each}
          </div>
        </div>
        <div class="surface detail-panel">
          <div class="tab-strip">{#each [1, 2, 3] as _}{@render bar('70px')}{/each}</div>
          {#if page === 'nodes'}
            {@render list()}
          {:else if page === 'configuration'}
            <div class="config">
              <div class="section-links">
                {#each [1, 2, 3, 4, 5, 6, 7] as _}{@render bar('65%')}{/each}
              </div>
              <div class="fields">
                {@render bar('70px', 16)}
                {#each [1, 2, 3] as _}<div class="field-lines">{@render bar('54px')}{@render bar('100%', 34)}</div>{/each}
              </div>
            </div>
          {:else}
            <div class="rule-lines">
              {#each ['72%', '12%', '34%', '42%', '10%'] as width}{@render bar(width)}{/each}
            </div>
            <div class="between rule-actions">{@render bar('86px', 32)}{@render bar('120px', 32)}</div>
          {/if}
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .reader-status {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .bone {
    display: block;
    max-width: 100%;
    min-width: 0;
    border-radius: 4px;
    background: var(--soft);
  }
  @media (prefers-reduced-motion: no-preference) {
    .bone { animation: pulse 1.6s ease-in-out infinite alternate; }
  }
  @keyframes pulse { to { opacity: .45; } }
  [data-skeleton='planet'] { padding: 40px 20px 16px; }
  .form-lines, .fields, .field-lines, .section-links, .rule-lines {
    display: grid;
    align-content: start;
    gap: 16px;
  }
  .form-lines { margin-top: 27px; }
  .between {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
  }
  .row {
    display: grid;
    grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
    gap: 16px;
    padding: 20px 22px;
    border-top: 1px solid var(--border);
  }
  .heading { padding-block: 12px; background: var(--bg); }
  .overview { padding: 16px 22px; margin-bottom: 16px; }
  .stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 16px;
    margin-top: 12px;
    padding-top: 14px;
    border-top: 1px solid var(--border);
  }
  .detail-panel { overflow: hidden; }
  .tab-strip {
    display: flex;
    align-items: center;
    min-height: var(--network-tab-height);
    gap: 22px;
    padding-inline: 16px;
    border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg) 50%, var(--surface));
  }
  .config { display: grid; grid-template-columns: 172px minmax(0, 1fr); }
  .section-links, .fields, .rule-lines, .rule-actions { padding: 18px; }
  .section-links { border-inline-end: 1px solid var(--border); gap: 20px; }
  .field-lines { gap: 7px; }
  .rule-lines { gap: 8px; }
  .rule-actions { border-top: 1px solid var(--border); }
  @media (max-width: 919px) {
    .stats { grid-template-columns: 1fr; gap: 12px; }
  }
  @media (max-width: 768px) {
    [data-skeleton='nodes'] .row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    [data-skeleton='nodes'] .heading { display: none; }
    .overview, .row { padding: 16px; }
  }
  @media (max-width: 680px) {
    .row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .heading { display: none; }
    .config { grid-template-columns: 1fr; }
    .section-links {
      display: flex;
      border-inline-end: 0;
      border-bottom: 1px solid var(--border);
    }
  }
</style>
