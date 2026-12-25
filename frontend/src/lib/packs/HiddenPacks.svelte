<script lang="ts">
  import { slide } from 'svelte/transition'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { formatBytes } from '../ui/format'
  import type { BuildView } from '../types'

  let { packs, onOpen, onShow }: { packs: BuildView[]; onOpen: (id: string) => void; onShow: (id: string) => void } = $props()

  let open = $state(false)
  let sizes = $state<Record<string, number>>({})
  const ids = $derived(packs.map((p) => p.build.id).join('|'))
  $effect(() => {
    if (!open || !ids) return
    App.GetPackSizes(ids.split('|')).then((s) => (sizes = s ?? {})).catch(() => {})
  })
  const total = $derived(packs.reduce((n, p) => n + (sizes[p.build.id] ?? 0), 0))
</script>

{#if packs.length}
  <section class="hp">
    <button class="hp-head" aria-expanded={open} onclick={() => (open = !open)}>
      <i class="ti ti-eye-off" aria-hidden="true"></i> {t('hidden.title', { n: packs.length })}
      {#if open && total > 0}<span class="hp-mute">{formatBytes(total)}</span>{/if}
      <i class="ti ti-chevron-down hp-chev" class:open aria-hidden="true"></i>
    </button>
    {#if open}
      <ul transition:slide={{ duration: 160 }}>
        {#each packs as p (p.build.id)}
          <li>
            <button class="hp-name" onclick={() => onOpen(p.build.id)}>{p.build.name}</button>
            <span class="hp-mute">{sizes[p.build.id] ? formatBytes(sizes[p.build.id]) : ''}</span>
            <button class="btn btn-ghost btn-sm" onclick={() => onShow(p.build.id)}><i class="ti ti-eye"></i> {t('hidden.show')}</button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
{/if}

<style>
  .hp { margin-top: 22px; }
  .hp-head { display: inline-flex; align-items: center; gap: 8px; padding: 7px 10px; border: 0; border-radius: 9px; background: none; color: var(--text-mute); font: 600 13px var(--font-ui); cursor: pointer; }
  .hp-head:hover { background: var(--hover); color: var(--text); }
  .hp-chev { transition: transform .16s; }
  .hp-chev.open { transform: rotate(180deg); }
  .hp-mute { color: var(--text-mute); font-size: 12.5px; font-variant-numeric: tabular-nums; }
  .hp ul { list-style: none; margin: 6px 0 0; padding: 0; border: 1px solid var(--border); border-radius: 12px; }
  .hp li { display: flex; align-items: center; gap: 12px; padding: 8px 12px; }
  .hp li + li { border-top: 1px solid var(--border); }
  .hp-name { flex: 1; min-width: 0; text-align: left; border: 0; background: none; color: var(--text); font: 600 13.5px var(--font-ui); cursor: pointer; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .hp-name:hover { text-decoration: underline; }
</style>
