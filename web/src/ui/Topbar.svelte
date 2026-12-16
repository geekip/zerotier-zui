<script lang="ts">
  import { live } from '../api';
  import { DropdownMenu } from 'bits-ui';
  import { Check, ChevronRight, FlaskConical } from '@lucide/svelte';
  import { settings, t } from '../settings/state.svelte';
  import { observations } from '../mock/networks.svelte';
  import { faults, type Fault } from '../mock/faults.svelte';
  import SettingsMenu from './SettingsMenu.svelte';
  import Logo from './Logo.svelte';
  let {
    height = $bindable(),
    onhome,
    onsettings,
    onlogout,
    onfixture,
  }: {
    height: number;
    onhome: () => void;
    onsettings: (trigger: HTMLButtonElement | null) => void;
    onlogout: () => void;
    onfixture: (empty: boolean) => void;
  } = $props();
  const choices = $derived([
    { value: 'none', label: t('normal') },
    { value: 'notes', label: t('mockNoteFailure') },
    { value: 'replace', label: t('mockPlanetReplaceFailure') },
    { value: 'restart', label: t('mockPlanetRestartFailure') },
  ]);
</script>

<header class="topbar" bind:offsetHeight={height}>
  <div class="bar-inner">
    <h1 class="wordmark">
      <button class="brand-title" onclick={onhome} aria-label={t('returnHome')}>
        <Logo title={settings.title} />
      </button>
    </h1>
    <div class="right-tools">
      {#if !live}<DropdownMenu.Root>
        <DropdownMenu.Trigger class="mock-badge" aria-label={t('mockEnvironment')}>
          <FlaskConical size={14} />{t('mockEnvironment')}
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content class="popup-menu" align="end" sideOffset={12}>
            <DropdownMenu.Item
              class="menu-item"
              onSelect={() => (observations.available = !observations.available)}
            >
              {observations.available ? t('simulatePeerFailure') : t('restorePeers')}
            </DropdownMenu.Item>
            <DropdownMenu.Sub>
              <DropdownMenu.SubTrigger class="menu-item">
                {t('nextWriteOutcome')}<ChevronRight class="push" size={14} />
              </DropdownMenu.SubTrigger>
              <DropdownMenu.Portal>
                <DropdownMenu.SubContent class="popup-menu" sideOffset={4}>
                  <DropdownMenu.RadioGroup
                    value={faults.next}
                    onValueChange={(value) => (faults.next = value as Fault)}
                  >
                    {#each choices as choice}<DropdownMenu.RadioItem
                        class="menu-item"
                        value={choice.value}
                      >
                        {choice.label}{#if choice.value === faults.next}<Check
                            class="push"
                            size={14}
                          />{/if}
                      </DropdownMenu.RadioItem>{/each}
                  </DropdownMenu.RadioGroup>
                </DropdownMenu.SubContent>
              </DropdownMenu.Portal>
            </DropdownMenu.Sub>
            <DropdownMenu.Separator class="menu-separator" />
            <DropdownMenu.Item class="menu-item" onSelect={() => onfixture(true)}>
              {t('clearDemoNetworks')}
            </DropdownMenu.Item>
            <DropdownMenu.Item class="menu-item" onSelect={() => onfixture(false)}>
              {t('restoreSampleNetworks')}
            </DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>{/if}
      <SettingsMenu {onsettings} {onlogout} />
    </div>
  </div>
</header>
