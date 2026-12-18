<script lang="ts">
  import { t } from '../i18n.svelte'
  import { pad } from './controllerState.svelte'
  import ControllerGlyph, { type GlyphName } from './ControllerGlyph.svelte'

  type Hint = { g: GlyphName[]; label: string }

  // Підказки залежать від того, що в фокусі: діалог, повзунок, список чи звичайний екран.
  const hints = $derived.by((): Hint[] => {
    if (pad.oskTarget) return []
    if (pad.helpOpen) return [{ g: ['east'], label: t('pad.close') }]
    if (pad.modal) return [
      { g: ['dpad'], label: t('pad.move') },
      { g: ['south'], label: t('pad.select') },
      { g: ['east'], label: t('pad.close') },
    ]
    if (pad.ctx === 'range') return [
      { g: ['dpadh'], label: t('pad.change') },
      { g: ['east'], label: t('pad.back') },
    ]
    if (pad.ctx === 'select') return [
      { g: ['dpadh'], label: t('pad.change') },
      { g: ['south'], label: t('pad.open') },
      { g: ['east'], label: t('pad.back') },
    ]
    if (pad.ctx === 'text') return [
      { g: ['south'], label: t('pad.type') },
      { g: ['dpad'], label: t('pad.move') },
      { g: ['east'], label: t('pad.back') },
    ]
    const out: Hint[] = [
      { g: ['south'], label: t('pad.select') },
      { g: ['east'], label: t('pad.back') },
    ]
    if (pad.canMenu) out.push({ g: ['west'], label: pad.xLabel || t('pad.menu') })
    out.push({ g: ['north'], label: t('pad.search') })
    if (pad.hasTabs) out.push({ g: ['lb', 'rb'], label: t('pad.tabs') })
    out.push({ g: ['lt', 'rt'], label: t('pad.sections') })
    out.push({ g: ['select'], label: t('pad.zone') })
    out.push({ g: ['start'], label: t('pad.help') })
    return out
  })

  const visible = $derived(pad.active && hints.length > 0)
  // Місце під смугу резервуємо лише поки вона реально показана.
  $effect(() => {
    const root = document.documentElement
    if (visible) root.dataset.padBar = 'on'; else delete root.dataset.padBar
    return () => { delete root.dataset.padBar }
  })
</script>

{#if visible}
  <div class="pad-bar" role="note" aria-label={t('pad.title')}>
    {#each hints as h (h.label + h.g.join())}
      <span class="pad-hint">
        <span class="pad-hint-g">{#each h.g as g (g)}<ControllerGlyph name={g} />{/each}</span>
        <span class="pad-hint-t">{h.label}</span>
      </span>
    {/each}
  </div>
{/if}

<style>
  .pad-bar {
    position: fixed; left: 0; right: 0; bottom: 0; z-index: 2000000;
    height: var(--pad-bar-h, 46px); box-sizing: border-box;
    display: flex; align-items: center; justify-content: center; gap: 22px; flex-wrap: nowrap;
    padding: 0 18px; overflow: hidden; white-space: nowrap;
    background: color-mix(in srgb, var(--bg-card, #161616) 92%, transparent);
    border-top: 1px solid var(--border, rgba(255,255,255,.08));
    backdrop-filter: blur(10px);
    animation: pad-bar-in .18s ease both;
    pointer-events: none;
  }
  .pad-hint { display: inline-flex; align-items: center; gap: 8px; }
  .pad-hint-g { display: inline-flex; gap: 3px; }
  .pad-hint-t { font-size: 13px; font-weight: 600; color: var(--text); }
  @keyframes pad-bar-in { from { transform: translateY(100%); } to { transform: none; } }
  @media (prefers-reduced-motion: reduce) { .pad-bar { animation: none; } }
  @media (max-width: 760px) { .pad-bar { gap: 12px; } .pad-hint-t { font-size: 12px; } }
</style>
