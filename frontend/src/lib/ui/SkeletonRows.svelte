<script lang="ts">
  import { t } from '../i18n.svelte'

  // Заготовки рядків: місце під увесь список займається одразу, тож прокрутка правильна ще до появи даних.
  let { count, height = 66, gap = 8, icon = 40, grid = 0, label = t('loading') }: {
    count: number
    height?: number
    gap?: number
    /** Сторона значка; 0 — без нього. */
    icon?: number
    /** Найменша ширина плитки; 0 — звичайний список. */
    grid?: number
    label?: string
  } = $props()

  // Малюються лише ті, що вміщуються на екран, решта — порожнє місце.
  const shown = $derived(Math.min(count, Math.ceil(window.innerHeight / (height + gap)) * (grid ? Math.ceil(window.innerWidth / grid) : 1)))
  const rest = $derived(grid ? 0 : (count - shown) * (height + gap))
</script>

<div class="sk" class:grid={grid > 0} role="status" aria-busy="true" aria-label={label} style:gap="{gap}px" style:grid-template-columns={grid ? `repeat(auto-fill, minmax(${grid}px, 1fr))` : null} style:padding-bottom="{rest}px">
  {#each { length: shown } as _, i (i)}
    <div class="row" style:height="{height}px" style:animation-delay="{(i % 12) * 70}ms">
      {#if icon}<span class="ic" style:width="{icon}px" style:height="{icon}px"></span>{/if}
      <span class="tx"><i style:width="{34 + ((i * 17) % 26)}%"></i><i class="thin" style:width="{22 + ((i * 29) % 34)}%"></i></span>
    </div>
  {/each}
</div>

<style>
  .sk { display: flex; flex-direction: column; }
  .sk.grid { display: grid; }
  .row { flex: none; box-sizing: border-box; display: flex; align-items: center; gap: 14px; padding: 0 16px; border: 1px solid var(--border); border-radius: var(--r-md); background: var(--bg-panel); animation: breathe 1.4s ease-in-out infinite alternate; }
  .ic { flex: none; border-radius: 10px; background: var(--hover-strong); }
  .tx { flex: 1; display: flex; flex-direction: column; gap: 9px; }
  .tx i { height: 11px; max-width: 320px; border-radius: 6px; background: var(--hover-strong); }
  .tx .thin { height: 8px; max-width: 240px; opacity: .7; }
  @keyframes breathe { from { opacity: 1; } to { opacity: .5; } }
  @media (prefers-reduced-motion: reduce) { .row { animation: none; } }
</style>
