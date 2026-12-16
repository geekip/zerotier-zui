<script lang="ts">
  import { DropdownMenu } from 'bits-ui';
  import { Ellipsis } from '@lucide/svelte';
  import type { Component } from 'svelte';
  let {
    label,
    items,
  }: {
    label: string;
    items: { label: string; run: () => void; icon?: Component<any>; danger?: boolean }[];
  } = $props();
</script>

<DropdownMenu.Root>
  <DropdownMenu.Trigger
    class="icon-btn menu-trigger"
    aria-label={label}
    title={label}
    onclick={(event) => event.stopPropagation()}
  >
    <Ellipsis size={19} />
  </DropdownMenu.Trigger>
  <DropdownMenu.Portal>
    <DropdownMenu.Content class="popup-menu" sideOffset={6} align="end">
      {#each items as item (item.label)}
        <DropdownMenu.Item class={'menu-item' + (item.danger ? ' destructive' : '')} onSelect={item.run}>
          {#if item.icon}<item.icon size={16} />{/if}{item.label}
        </DropdownMenu.Item>
      {/each}
    </DropdownMenu.Content>
  </DropdownMenu.Portal>
</DropdownMenu.Root>
