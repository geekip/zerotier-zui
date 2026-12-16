<script lang="ts">
  import { DropdownMenu } from 'bits-ui';
  import {
    Check,
    ChevronRight,
    Languages,
    LogOut,
    Menu,
    Monitor,
    Moon,
    Settings,
    Sun,
  } from '@lucide/svelte';
  import {
    preferences,
    t,
    setTheme,
    setLanguage,
    type Theme,
    type Language,
  } from '../settings/preferences.svelte';
  let {
    onsettings,
    onlogout,
  }: { onsettings?: (trigger: HTMLButtonElement | null) => void; onlogout?: () => void } = $props();
  let trigger = $state<HTMLButtonElement | null>(null);
  let startingDialog = false;
  const themes = ['auto', 'light', 'dark'] as const;
  const languages = ['auto', 'zh', 'en'] as const;
  const themeLabel = (value: Theme) =>
    value === 'auto' ? t('systemPreference') : value === 'light' ? t('light') : t('dark');
  const languageLabel = (value: Language) =>
    value === 'auto' ? t('systemPreference') : value === 'zh' ? t('chinese') : t('english');
</script>

<DropdownMenu.Root>
  <DropdownMenu.Trigger
    bind:ref={trigger}
    class="icon-btn top-settings"
    aria-label={t('openSettingsMenu')}
    title={t('settings')}
  >
    <Menu size={16} />
  </DropdownMenu.Trigger>
  <DropdownMenu.Portal>
    <DropdownMenu.Content
      class="popup-menu"
      align="end"
      sideOffset={10}
      onCloseAutoFocus={(event) => {
        if (startingDialog) {
          event.preventDefault();
          startingDialog = false;
        }
      }}
    >
      {#if onsettings}
        <DropdownMenu.Item
          class="menu-item"
          onSelect={() => {
            startingDialog = true;
            onsettings?.(trigger);
          }}
        >
          <Settings size={15} />{t('settings')}
        </DropdownMenu.Item>
        <DropdownMenu.Separator class="menu-separator" />
      {/if}
      <DropdownMenu.Sub>
        <DropdownMenu.SubTrigger class="menu-item">
          <Sun size={16} />{t('theme')}<ChevronRight class="push" size={14} />
        </DropdownMenu.SubTrigger>
        <DropdownMenu.Portal>
          <DropdownMenu.SubContent class="popup-menu" sideOffset={4}>
            <DropdownMenu.RadioGroup
              value={preferences.theme}
              onValueChange={(v) => setTheme(v as Theme)}
            >
              {#each themes as theme}
                <DropdownMenu.RadioItem class="menu-item" value={theme}>
                  {#if theme === 'auto'}<Monitor size={15} />{:else if theme === 'light'}<Sun
                      size={15}
                    />{:else}<Moon size={15} />{/if}
                  {themeLabel(theme)}{#if preferences.theme === theme}<Check
                      class="push"
                      size={15}
                    />{/if}
                </DropdownMenu.RadioItem>
              {/each}
            </DropdownMenu.RadioGroup>
          </DropdownMenu.SubContent>
        </DropdownMenu.Portal>
      </DropdownMenu.Sub>
      <DropdownMenu.Sub>
        <DropdownMenu.SubTrigger class="menu-item">
          <Languages size={16} />{t('language')}<ChevronRight class="push" size={14} />
        </DropdownMenu.SubTrigger>
        <DropdownMenu.Portal>
          <DropdownMenu.SubContent class="popup-menu" sideOffset={4}>
            <DropdownMenu.RadioGroup
              value={preferences.language}
              onValueChange={(v) => setLanguage(v as Language)}
            >
              {#each languages as language}
                <DropdownMenu.RadioItem class="menu-item" value={language}>
                  {languageLabel(language)}{#if preferences.language === language}<Check
                      class="push"
                      size={15}
                    />{/if}
                </DropdownMenu.RadioItem>
              {/each}
            </DropdownMenu.RadioGroup>
          </DropdownMenu.SubContent>
        </DropdownMenu.Portal>
      </DropdownMenu.Sub>
      {#if onlogout}
        <DropdownMenu.Separator class="menu-separator" />

        <DropdownMenu.Item class="menu-item" onSelect={onlogout}>
          <LogOut size={16} />{t('signOut')}
        </DropdownMenu.Item>
      {/if}
    </DropdownMenu.Content>
  </DropdownMenu.Portal>
</DropdownMenu.Root>
