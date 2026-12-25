<script lang="ts">
  import '../multi/multi.css'
  import '../settings/settings.css'
  import { slide } from 'svelte/transition'
  import StSelect from '../ui/StSelect.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { errText, variantLabel } from '../multi/variantSel'
  import type { VariantInfo } from '../types'

  let { id, variants, taken, running, ondone }:
    { id: string; variants: VariantInfo[]; taken: string[]; running: boolean; ondone: () => void } = $props()

  let from = $state('')
  let world = $state('')
  let worlds = $state<string[]>([])
  let busy = $state(false)

  async function pick(v: string) {
    from = v
    world = ''
    worlds = []
    try {
      const list = (await App.ListVariantWorlds(v)) ?? []
      if (from !== v) return
      worlds = list
      if (list.length === 1) world = list[0]
    } catch (e) { toast(errText(e), 'error', 6000) }
  }
  // svelte-ignore state_referenced_locally
  if (variants.length === 1) void pick(variants[0].id)

  async function copy() {
    if (taken.includes(world) && !(await confirmDialog(t('multi.worldExists', { name: world }), t('multi.worldExistsMsg'), { confirmLabel: t('multi.copy'), cancelLabel: t('cancel') }))) return
    busy = true
    try {
      await App.CopyWorldFrom(id, from, world)
      toast(t('multi.worldCopied'), 'success')
      ondone()
    } catch (e) { toast(errText(e), 'error', 6000) }
    busy = false
  }
</script>

<section class="st-card" transition:slide={{ duration: 180 }}>
  <div class="st-row stack">
    <div class="st-row-text"><div class="st-row-name">{t('multi.copyWorld')}</div></div>
    <div class="st-row-ctl">
      <StSelect ariaLabel={t('multi.pickVariant')} placeholder={t('multi.pickVariant')} value={from}
                options={variants.map((v) => ({ value: v.id, label: variantLabel(v) }))} onchange={pick} />
      <StSelect ariaLabel={t('multi.world')} placeholder={t('multi.world')} emptyText={t('multi.noWorlds')} disabled={!from} value={world}
                options={worlds.map((w) => ({ value: w, label: w }))} onchange={(v) => (world = v)} />
      <button class="btn btn-primary btn-sm" disabled={busy || running || !world} onclick={copy}>
        {#if busy}<i class="ti ti-loader spin"></i>{/if} {t('multi.copy')}
      </button>
    </div>
  </div>
</section>
