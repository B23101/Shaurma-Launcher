<script lang="ts">
  import './multi.css'
  import '../settings/settings.css'
  import { onMount } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { errText } from './variantSel'
  import type { MultiView } from '../types'

  let { id, onclose, ondone }: { id: string; onclose: () => void; ondone: () => void } = $props()

  let view = $state<MultiView | null>(null)
  let working = $state(false)

  const me = $derived(view?.variants.find((v) => v.id === id) ?? null)
  // Що зникне разом зі збіркою: для головної — вся мультизбірка.
  const affected = $derived.by(() => {
    if (!view || !me) return []
    if (me.root) return view.variants.filter((v) => v.id !== id)
    const out = view.variants.filter((v) => v.parent === id)
    for (let i = 0; i < out.length; i++) out.push(...view.variants.filter((v) => v.parent === out[i].id))
    return out
  })

  onMount(() => { App.GetMultiBuild(id).then((v) => (view = v)).catch((e) => { toast(errText(e), 'error', 6000); onclose() }) })

  async function run(mode: 'reparent' | 'detach' | 'all') {
    if (working) return
    working = true
    try {
      await App.DeleteVariants(id, mode)
      ondone()
    } catch (e) {
      toast(errText(e), 'error', 8000)
      working = false
    }
  }
</script>

<UiModal open title={t('multi.deleteTitle', { name: me?.name ?? id })} icon="ti-trash" color="var(--red)" size="lg" locked={working} {onclose}>
  <p>{t(me?.root ? 'multi.mainHasVariants' : 'multi.hasVariants')} {affected.map((v) => v.label || v.name).join(', ')}</p>
  <div class="st-card-body">
    {#if !me?.root}
      <div class="st-row">
        <div class="st-row-text"><div class="st-row-name">{t('multi.del.reparent')}</div><div class="st-row-hint">{t('multi.del.reparentHint')}</div></div>
        <div class="st-row-ctl"><button class="btn btn-primary btn-sm" disabled={working} onclick={() => run('reparent')}>{t('multi.del.choose')}</button></div>
      </div>
    {/if}
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t(me?.root ? 'multi.del.split' : 'multi.del.detach')}</div><div class="st-row-hint">{t(me?.root ? 'multi.del.splitHint' : 'multi.del.detachHint')}</div></div>
      <div class="st-row-ctl"><button class="btn {me?.root ? 'btn-primary' : 'btn-ghost'} btn-sm" disabled={working} onclick={() => run('detach')}>{t('multi.del.choose')}</button></div>
    </div>
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t('multi.del.all')}</div><div class="st-row-hint">{t('multi.del.allHint')}</div></div>
      <div class="st-row-ctl"><button class="btn btn-danger btn-sm" disabled={working} onclick={() => run('all')}>{t('multi.del.choose')}</button></div>
    </div>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={working}>{t('cancel')}</button>
  {/snippet}
</UiModal>
