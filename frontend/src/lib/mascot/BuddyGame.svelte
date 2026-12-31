<script lang="ts">
  import { t } from '../i18n.svelte'
  import { buddy, closeGame, move, startGame } from './buddy.svelte'

  // Хрестики-нулики з персонажем: гравець ставить свою позначку клацанням по клітинці.
  let { name }: { name: string } = $props()
  const g = $derived(buddy.game!)
</script>

<header><b>{name}</b><span aria-label={t('mascot.game.score')}>{g.lost} : {g.won}</span><button class="shut" onclick={closeGame} aria-label={t('mascot.game.close')}><i class="ti ti-x"></i></button></header>
<p aria-live="polite">{g.say}</p>
<div class="cells" class:wait={!g.mine}>
  <svg viewBox="0 0 100 100" aria-hidden="true"><path pathLength="1" d="M33.33 3V97M66.67 3V97M3 33.33H97M3 66.67H97" /></svg>
  {#each g.cells as mark, i (i)}
    <button disabled={!g.mine || !!mark || !!g.over} class:won={g.line?.includes(i)} onclick={() => move(i)}
      aria-label={t('mascot.game.cell', { row: Math.floor(i / 3) + 1, col: (i % 3) + 1 }) + (mark ? ': ' + (mark === 'x' ? '✕' : '○') : '')}>
      {#if mark || (g.mine && !g.over)}
        <svg class="{mark || g.you}" class:hint={!mark} viewBox="-14 -14 28 28" aria-hidden="true">
          {#if (mark || g.you) === 'x'}<path pathLength="1" d="M-8 -8L8 8M8 -8L-8 8" />{:else}<circle pathLength="1" r="8.5" />{/if}
        </svg>
      {/if}
    </button>
  {/each}
</div>
<button class="btn {g.over ? 'btn-primary' : 'btn-ghost'} again" onclick={startGame}>{t(g.over ? 'mascot.game.again' : 'mascot.game.restart')}</button>

<style>
  header { display: flex; align-items: center; gap: 8px; padding: 6px 6px 4px 13px; }
  header b { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 700 13px var(--font-ui); }
  header span { font: 700 13px var(--font-mono); color: var(--text-mute); }
  .shut { display: grid; place-items: center; width: 26px; height: 26px; border: 0; border-radius: 8px; background: none; color: var(--text-mute); font-size: 14px; cursor: pointer; }
  .shut:hover { background: var(--hover); color: var(--text); }
  /* Висота на два рядки: дошка не стрибає від довжини репліки. */
  p { margin: 0; min-height: 36px; padding: 0 13px; font: 500 13px/1.4 var(--font-ui); overflow-wrap: anywhere; }
  /* Рядки й стовпці рівні за будь-якого вмісту: позначки стоять точно між лініями. */
  .cells { position: relative; display: grid; grid-template: repeat(3, minmax(0, 1fr)) / repeat(3, minmax(0, 1fr)); aspect-ratio: 1; margin: 6px 14px 14px; }
  .cells > svg { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; fill: none; stroke: var(--border-hi); stroke-width: 2; stroke-linecap: round; }
  .cells button { display: grid; place-items: center; min-width: 0; min-height: 0; margin: 4px; padding: 0; border: 0; border-radius: 10px; background: none; color: var(--text); cursor: pointer; }
  .cells button:disabled { cursor: default; }
  .cells button:not(:disabled):hover { background: var(--hover); }
  .cells button:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; }
  .cells button svg { display: block; width: 74%; aspect-ratio: 1; fill: none; stroke-width: 3.6; stroke-linecap: round; }
  .x path, .o circle { stroke-dasharray: 1; animation: draw .3s ease-out; }
  svg.x { stroke: var(--orange); }
  svg.o { stroke: var(--text); }
  .hint { opacity: 0; }
  button:hover .hint, button:focus-visible .hint { opacity: .25; }
  .won svg { animation: blink .4s ease-in-out 4 alternate; stroke-width: 5; }
  .again { margin: 0 14px 14px; justify-content: center; }
  @keyframes draw { from { stroke-dashoffset: 1; } }
  @keyframes blink { to { opacity: .35; } }
</style>
