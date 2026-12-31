<script lang="ts">
  import { onMount } from 'svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { errText, variantLabel } from './variantSel'
  import type { MultiView } from '../types'

  // Позначка «Варіант» на банері. Заразом доводить відкритий варіант до стану основи.
  let { packId, variant, rev = 0, onopen, onsynced }:
    { packId: string; variant: boolean; rev?: number; onopen: () => void; onsynced: () => void } = $props()

  let view = $state<MultiView | null>(null)
  const me = $derived(view?.variants.find((v) => v.id === packId) ?? null)
  const attention = $derived(!!me?.conflicts?.length || !!me?.problems?.some((p) => p.kind !== 'skipped')
    || !!view?.shared.some((s) => s.conflicts > 0 && s.members.includes(packId)))

  async function load() {
    try { view = await App.GetMultiBuild(packId) } catch (e) { toast(errText(e), 'error', 6000) }
  }
  $effect(() => { if (rev) void load() })

  onMount(() => {
    void (async () => {
      await load()
      if (!view || view.variants.length < 2) return
      try {
        if (await App.SyncVariant(packId)) onsynced()
      } catch (e) { toast(errText(e), 'error', 8000) }
      await load()
    })()
    const off = [
      on('multi:changed', () => void load()),
      on('multi:shared', (d: any) => {
        if (!view || d?.group !== view.root || !d.params) return
        toast(t('multi.sharedSent', { n: d.params }), 'success', 8000, {
          label: t('multi.undo'),
          onClick: () => void App.UndoSharedChange(d.group, d.path).then(load).catch((e) => toast(errText(e), 'error', 6000)),
        })
      }),
    ]
    return () => off.forEach((f) => f())
  })
</script>

{#if variant || attention}
  <button type="button" class="ib-lock ib-variant" class:warn={attention} onclick={onopen}
          use:launcherTip={t(attention ? 'multi.attention' : 'multi.openTab')}>
    <i class="ti {attention ? 'ti-alert-triangle' : 'ti-versions'}"></i> {variant ? t('multi.tag', { name: me ? variantLabel(me) : '…' }) : t('pack.tab.variants')}
  </button>
{/if}
