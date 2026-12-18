<script module lang="ts">
  // Назви за положенням на геймпаді: однакові для всіх виробників.
  export type GlyphName =
    | 'south' | 'east' | 'west' | 'north'
    | 'lb' | 'rb' | 'lt' | 'rt'
    | 'select' | 'start' | 'dpad' | 'dpadh' | 'lstick' | 'rstick'
</script>

<script lang="ts">
  import { pad } from './controllerState.svelte'

  let { name, kind = undefined as undefined | 'xbox' | 'ps' | 'switch' | 'generic', size = 22 }: {
    name: GlyphName
    kind?: 'xbox' | 'ps' | 'switch' | 'generic'
    size?: number
  } = $props()

  const k = $derived(kind ?? pad.kind)

  const FACE: Record<string, Record<string, { t: string; c: string }>> = {
    xbox: {
      south: { t: 'A', c: '#6fc03b' }, east: { t: 'B', c: '#e5534b' },
      west: { t: 'X', c: '#3d8bfd' }, north: { t: 'Y', c: '#f2c230' },
    },
    ps: {
      south: { t: '✕', c: '#6f9bff' }, east: { t: '○', c: '#ff6b6b' },
      west: { t: '□', c: '#ff8ad8' }, north: { t: '△', c: '#4fd6a8' },
    },
    switch: {
      south: { t: 'B', c: '#9aa0a6' }, east: { t: 'A', c: '#9aa0a6' },
      west: { t: 'Y', c: '#9aa0a6' }, north: { t: 'X', c: '#9aa0a6' },
    },
  }

  const SHOULDER: Record<string, Record<string, string>> = {
    xbox: { lb: 'LB', rb: 'RB', lt: 'LT', rt: 'RT' },
    ps: { lb: 'L1', rb: 'R1', lt: 'L2', rt: 'R2' },
    switch: { lb: 'L', rb: 'R', lt: 'ZL', rt: 'ZR' },
  }

  const face = $derived(FACE[k === 'generic' ? 'xbox' : k]?.[name])
  const shoulder = $derived(SHOULDER[k === 'generic' ? 'xbox' : k]?.[name])
</script>

{#if face}
  <span class="pg pg-face" style="--pg:{face.c};--s:{size}px" aria-hidden="true">{face.t}</span>
{:else if shoulder}
  <span class="pg pg-pill" class:trig={name === 'lt' || name === 'rt'} style="--s:{size}px" aria-hidden="true">{shoulder}</span>
{:else if name === 'start' || name === 'select'}
  <span class="pg pg-pill" style="--s:{size}px" aria-hidden="true"><i class="ti {name === 'start' ? 'ti-menu-2' : 'ti-layout-sidebar'}"></i></span>
{:else if name === 'dpad' || name === 'dpadh'}
  <svg class="pg pg-dpad" style="--s:{size}px" viewBox="0 0 24 24" aria-hidden="true">
    {#if name === 'dpad'}
      <path d="M9 2h6v7h7v6h-7v7H9v-7H2V9h7z" fill="currentColor" opacity=".9" />
    {:else}
      <path d="M2 9h20v6H2z" fill="currentColor" opacity=".9" />
      <path d="M12 9v6" stroke="var(--bg-card)" stroke-width="1.5" />
    {/if}
  </svg>
{:else if name === 'lstick' || name === 'rstick'}
  <span class="pg pg-stick" style="--s:{size}px" aria-hidden="true">{name === 'lstick' ? 'L' : 'R'}</span>
{/if}

<style>
  .pg { display: inline-flex; align-items: center; justify-content: center; flex: none; height: var(--s); min-width: var(--s); font-weight: 800; line-height: 1; }
  .pg-face {
    width: var(--s); border-radius: 50%; font-size: calc(var(--s) * .56);
    color: var(--pg); background: color-mix(in srgb, var(--pg) 16%, var(--bg-card, #161616));
    border: 2px solid var(--pg);
  }
  .pg-pill {
    padding: 0 calc(var(--s) * .34); border-radius: calc(var(--s) * .34); font-size: calc(var(--s) * .5);
    color: var(--text); background: var(--bg-card, #161616); border: 2px solid var(--text-mute, #888);
  }
  .pg-pill.trig { border-radius: calc(var(--s) * .2) calc(var(--s) * .2) calc(var(--s) * .5) calc(var(--s) * .5); }
  .pg-pill i { font-size: calc(var(--s) * .62); }
  .pg-dpad { width: var(--s); color: var(--text-mute, #888); }
  .pg-stick {
    width: var(--s); border-radius: 50%; font-size: calc(var(--s) * .48);
    color: var(--text-mute, #888); border: 2px solid var(--text-mute, #888);
  }
</style>
