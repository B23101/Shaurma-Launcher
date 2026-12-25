<script lang="ts">
  import { onMount } from 'svelte'
  import StSelect from '../ui/StSelect.svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { variantLabel } from './variantSel'
  import type { MultiView } from '../types'

  // Перемикач варіантів у верхній панелі збірки, поруч із «Назад».
  let { packId, rev = 0, onopen }: { packId: string; rev?: number; onopen: (id: string) => void } = $props()

  let view = $state<MultiView | null>(null)

  // Без тосту: помилку вже показує позначка на банері.
  async function load() {
    try { view = await App.GetMultiBuild(packId) } catch { view = null }
  }
  $effect(() => { void rev; void packId; void load() })
  onMount(() => on('multi:changed', () => void load()))
</script>

{#if view && view.variants.length > 1}
  <StSelect ariaLabel={t('pack.tab.variants')} minWidth="160px" value={packId}
            options={view.variants.map((v) => ({ value: v.id, label: variantLabel(v), icon: 'ti-versions' }))}
            onchange={(id) => { if (id !== packId) onopen(id) }} />
{/if}
