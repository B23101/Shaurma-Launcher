<script lang="ts">
  import { onMount } from 'svelte'
  import { t } from '../i18n.svelte'
  import ControllerGlyph from '../ui/ControllerGlyph.svelte'

  let {
    pages,
    current,
    onselect,
    onsearch,
    onhelp,
    onexit,
  }: {
    pages: { id: string; icon: string; label: string }[]
    current: string
    onselect: (id: string) => void
    onsearch: () => void
    onhelp: () => void
    onexit: () => void
  } = $props()

  const fmt = () => new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })
  let clock = $state(fmt())
  onMount(() => {
    const id = window.setInterval(() => { clock = fmt() }, 15000)
    return () => window.clearInterval(id)
  })
</script>

<nav class="bp-nav" aria-label={t('pad.sections')}>
  <span class="bp-g"><ControllerGlyph name="lt" size={26} /></span>
  <div class="bp-tabs">
    {#each pages as p (p.id)}
      <button class="bp-tab" class:active={current === p.id} aria-current={current === p.id ? 'page' : undefined} onclick={() => onselect(p.id)}>
        <i class="ti {p.icon}"></i><span>{p.label}</span>
      </button>
    {/each}
  </div>
  <span class="bp-g"><ControllerGlyph name="rt" size={26} /></span>
  <span class="bp-spacer"></span>
  <button class="bp-tab bp-search" aria-label={t('pad.search')} onclick={onsearch}>
    <ControllerGlyph name="north" size={22} /><i class="ti ti-search"></i>
  </button>
  <button class="bp-tab bp-ico" aria-label={t('pad.help')} onclick={onhelp}><i class="ti ti-help-circle"></i></button>
  <button class="bp-tab bp-ico" aria-label={t('pad.bp.off')} onclick={onexit}><i class="ti ti-layout-sidebar"></i></button>
  <span class="bp-clock">{clock}</span>
</nav>

<style>
  .bp-nav {
    display: flex; align-items: center; gap: 14px; flex: none; box-sizing: border-box;
    height: 76px; padding: 0 28px;
    background: linear-gradient(180deg, color-mix(in srgb, var(--bg-card, #161616) 94%, transparent), transparent);
  }
  .bp-tabs { display: flex; align-items: center; gap: 6px; min-width: 0; overflow: hidden; }
  .bp-g { display: inline-flex; opacity: .85; }
  .bp-tab {
    display: inline-flex; align-items: center; gap: 10px; height: 48px; padding: 0 20px; border: 0; border-radius: 14px;
    font: inherit; font-size: 17px; font-weight: 700; color: var(--text-mute); background: transparent; cursor: pointer; white-space: nowrap;
  }
  .bp-tab i { font-size: 22px; }
  .bp-tab.active { color: var(--text); background: color-mix(in srgb, var(--orange) 18%, transparent); box-shadow: inset 0 -3px 0 var(--orange); }
  .bp-spacer { flex: 1; }
  .bp-search { gap: 8px; padding: 0 14px; }
  .bp-ico { padding: 0 12px; }
  .bp-clock { font-size: 20px; font-weight: 800; color: var(--text); font-variant-numeric: tabular-nums; white-space: nowrap; }
  @media (max-width: 1300px) { .bp-tab:not(.active):not(.bp-ico):not(.bp-search) span { display: none; } }
</style>
