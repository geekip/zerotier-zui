<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { X } from '@lucide/svelte';
  import type { Snippet } from 'svelte';
  import { t } from '../settings/state.svelte';
  let {
    title,
    description = '',
    onclose,
    wide = false,
    children,
  }: {
    title: string;
    description?: string;
    onclose: () => void;
    wide?: boolean;
    children: Snippet;
  } = $props();
</script>

<Dialog.Root
  open={true}
  onOpenChange={(open) => {
    if (!open) onclose();
  }}
>
  <Dialog.Portal>
    <Dialog.Overlay class="modal-overlay" />
    <Dialog.Content
      class={'modal-card' + (wide ? ' wide' : '')}
      aria-describedby={description ? undefined : null}
    >
      <div class="modal-head">
        <div>
          <Dialog.Title class="modal-title">{title}</Dialog.Title>
          {#if description}<Dialog.Description class="modal-description">
              {description}
            </Dialog.Description>{/if}
        </div>
        <Dialog.Close class="icon-btn" aria-label={t('close')}><X size={18} /></Dialog.Close>
      </div>
      <div class="modal-body">{@render children()}</div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
