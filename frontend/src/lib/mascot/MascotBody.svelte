<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { TossView } from './toss'

  // Рухома частина талісмана: зсув, поворот, сплющування, зірочки й підпис над головою.
  let { v, dazed = false, flip = false, name = '', children, extra = undefined }: {
    v: TossView; dazed?: boolean; flip?: boolean; name?: string; children: Snippet; extra?: Snippet
  } = $props()

  // Сплющування йде вздовж екрана, а не тіла: лежачий плющиться до підлоги так само, як і той, що стоїть.
  const bodyMove = $derived.by(() => {
    const sx = 1 + v.squash * 0.7, sy = 1 - v.squash
    if (!v.pivot) return `translate(${v.x}px, ${v.y}px) rotate(${v.angle}rad) scale(${sx}, ${sy})`
    return `translate(${v.pivot.x + (v.x - v.pivot.x) * sx}px, ${v.pivot.y + (v.y - v.pivot.y) * sy}px) scale(${sx}, ${sy}) rotate(${v.angle}rad)`
  })
</script>

<div class="toss" style:transform-origin={v.origin} style:transform={bodyMove}>
  <div class="face" class:flip>{@render children()}</div>
  {@render extra?.()}
</div>
{#if v.head && (dazed || name)}
  <div class="over" style:left="calc(50% + {v.head.left}px)" style:bottom="{v.head.up}px" style:transform="translate({v.head.x}px, {v.head.y}px)">
    {#if dazed}{#each [0, 1, 2, 3] as n (n)}<i class="ti ti-star-filled" style:animation-delay="{n * -0.3}s"></i>{/each}{/if}
    {#if name}<b>{name}</b>{/if}
  </div>
{/if}

<style>
  .toss { height: 100%; transform-origin: 50% 100%; will-change: transform; }
  .face { height: 100%; }
  .flip { transform: scaleX(-1); }
  .over { position: absolute; width: 0; height: 0; }
  .over b { position: absolute; bottom: 14px; translate: -50% 0; padding: 3px 9px; border-radius: 8px; background: var(--bg-card); color: var(--text); font: 600 12px var(--font-ui); white-space: nowrap; }
  .over i { position: absolute; margin: -9px; font-size: 18px; color: #ffd23f; animation: orbit 1.2s linear infinite; }
  @keyframes orbit {
    0%, 100% { transform: translate(46px, 0) scale(.85); } 25% { transform: translate(0, 13px) scale(1.15); }
    50% { transform: translate(-46px, 0) scale(.85); } 75% { transform: translate(0, -13px) scale(.55); opacity: .6; }
  }
</style>
