<script lang="ts">
  import type { Board } from './play'

  // Дошка для хрестиків-нуликів, яку малюють персонаж і його гість.
  let { board, above = false }: { board: Board; above?: boolean } = $props()
</script>

<svg class="board" class:above viewBox="0 0 100 100" aria-hidden="true" style:left="{board.x}px" style:top="{board.y}px" style:width="{board.size}px">
  <rect x="1" y="1" width="98" height="98" rx="9" />
  <path class="grid" d="M36 10V90M64 10V90M10 36H90M10 64H90" />
  {#each board.cells as mark, i (i)}
    {#if mark}
      <g class={mark} class:won={board.line?.includes(i)} transform="translate({22 + (i % 3) * 28} {22 + Math.floor(i / 3) * 28})">
        {#if mark === 'x'}<path pathLength="1" d="M-8 -8L8 8M8 -8L-8 8" />{:else}<circle pathLength="1" r="8.5" />{/if}
      </g>
    {/if}
  {/each}
</svg>

<style>
  .board { position: absolute; z-index: 0; translate: -50% -50%; pointer-events: none; animation: come .3s ease-out; }
  .above { z-index: 4; }
  rect { fill: var(--bg-card); stroke: var(--border-hi); stroke-width: 2; }
  .grid { stroke: var(--text-dim); stroke-width: 2.5; stroke-linecap: round; }
  g { fill: none; stroke-width: 5; stroke-linecap: round; }
  .x { stroke: var(--orange); }
  .o { stroke: var(--text); }
  g path, g circle { stroke-dasharray: 1; animation: draw .35s ease-out; }
  .won { animation: blink .4s ease-in-out 4 alternate; stroke-width: 8; }
  @keyframes draw { from { stroke-dashoffset: 1; } }
  @keyframes blink { to { opacity: .35; } }
  @keyframes come { from { opacity: 0; scale: .6; } }
</style>
