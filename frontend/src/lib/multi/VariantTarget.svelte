<script lang="ts">
  import './multi.css'
  import { onMount, type Snippet } from 'svelte'
  import VariantTree from './VariantTree.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { variantLabel } from './variantSel'
  import type { MultiView } from '../types'

  // Який варіант піде в експорт чи до друзів: типовий із розділу «Варіанти» або інший, вибраний тут.
  let { packId, packName, use, children }: {
    packId: string
    packName: string
    use: 'export' | 'share'
    children: Snippet<[string, string, Snippet]>
  } = $props()

  let view = $state<MultiView | null>(null)
  let chosen = $state('')
  let open = $state(false)
  const target = $derived(view?.variants.find((v) => v.id === chosen) ?? null)

  onMount(async () => {
    try {
      view = await App.GetMultiBuild(packId)
      chosen = (use === 'export' ? view.exportId : view.shareId) || packId
    } catch { chosen = packId }
  })
</script>

{#snippet picker()}
  {#if view && target && view.variants.length > 1}
    <div class="mv-target">
      <div class="mv-target-row">
        <i class="ti ti-versions"></i>
        <span>{t('multi.targetIs')} <b>{variantLabel(target)}</b></span>
        <button type="button" class="btn btn-ghost btn-sm" aria-expanded={open} onclick={() => (open = !open)}>{t('multi.targetChange')}</button>
      </div>
      {#if open}<VariantTree {view} current={chosen} onpick={(id) => { chosen = id; open = false }} />{/if}
    </div>
  {/if}
{/snippet}

{#if chosen}
  {#key chosen}{@render children(chosen, target?.name ?? packName, picker)}{/key}
{/if}
