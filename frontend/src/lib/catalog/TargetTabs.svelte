<script lang="ts">
  // Packs / Servers switch used by every install-target dialog of the content browser.
  import { t } from '../i18n.svelte'

  let {
    value,
    onchange,
    packsId = 'packs',
    serversId = 'servers',
    showPacks = true,
  } = $props<{
    value: string
    onchange: (id: string) => void
    packsId?: string
    serversId?: string
    showPacks?: boolean
  }>()
</script>

<div class="tt" role="tablist">
  {#if showPacks}
    <button type="button" role="tab" aria-selected={value === packsId} class="tt-tab" class:on={value === packsId} onclick={() => onchange(packsId)}>
      <i class="ti ti-box"></i> <span>{t('browser.target.packs')}</span>
    </button>
  {/if}
  <button type="button" role="tab" aria-selected={value === serversId} class="tt-tab" class:on={value === serversId} onclick={() => onchange(serversId)}>
    <i class="ti ti-server"></i> <span>{t('browser.target.servers')}</span>
  </button>
</div>

<style>
  .tt {
    display: flex; gap: 4px; padding: 3px; margin-bottom: 10px; flex-shrink: 0;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: 11px;
  }
  .tt-tab {
    flex: 1; min-width: 0;
    display: inline-flex; align-items: center; justify-content: center; gap: 6px;
    min-height: 32px; padding: 0 10px;
    font: 650 12px/1 var(--font-ui); color: var(--text-mute);
    background: transparent; border: none; border-radius: 8px; cursor: pointer;
    transition: color .15s ease, background-color .15s ease;
  }
  .tt-tab:hover { color: var(--text); background: var(--hover); }
  .tt-tab.on { color: var(--orange); background: rgba(var(--orange-rgb), .14); }
  .tt-tab:focus-visible { outline: 2px solid rgba(var(--orange-rgb), .6); outline-offset: 1px; }
  .tt-tab i { font-size: 14px; }
  .tt-tab span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
