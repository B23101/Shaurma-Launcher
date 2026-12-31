<script lang="ts">
  // Напис лаунчера в консолі. Півблоки малюються фігурами, а не шрифтом: у шрифтах між ними лишаються щілини.
  let { text }: { text: string } = $props()
  const art = $derived(/[▀▄█]/.test(text))
  const cells = $derived([...text].flatMap((c, x) => [
    ...(c === '▀' || c === '█' ? [{ x, y: 0 }] : []),
    ...(c === '▄' || c === '█' ? [{ x, y: 1 }] : []),
  ]))
</script>

{#if art}
  <svg class="cb-art" viewBox="0 0 47 2" preserveAspectRatio="xMinYMid meet" shape-rendering="crispEdges" role="img" aria-label="SHAURMA">
    {#each cells as p}<rect x={p.x} y={p.y} width="1" height="1" style="fill:color-mix(in srgb, var(--orange) {100 - p.x * 1.3}%, #ffe0a8)" />{/each}
  </svg>
{:else}
  <span class="cb-sub">{text}</span>
{/if}

<style>
  .cb-art { display: block; height: 100%; aspect-ratio: 23.5; flex: none; }
  .cb-sub { font: 700 11px/1 var(--font-ui); letter-spacing: 3px; color: var(--text-mute); align-self: center; }
</style>
