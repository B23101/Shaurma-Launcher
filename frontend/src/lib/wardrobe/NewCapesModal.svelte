<script lang="ts">
  // Плащі, які гравцеві видали: показуються один раз, на персонажі з його скіном.
  import { onMount } from 'svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import type { ActiveLook, ShaurmaCape } from '../types'
  import type { WardrobeViewerHandle } from './wardrobe3d'
  import { errText } from '../friends/shareStore.svelte'

  let { accountId, windowActive, onworn }: { accountId: string; windowActive: boolean; onworn: () => void } = $props()

  let capes = $state<ShaurmaCape[]>([])
  let picked = $state('')
  let look = $state<ActiveLook | null>(null)
  let busy = $state(false)
  let box = $state<HTMLDivElement | null>(null)
  let viewer = $state<WardrobeViewerHandle | null>(null)

  const cape = $derived(capes.find((c) => c.id === picked) ?? capes[0])
  const heading = $derived(capes.length > 1 ? t('capes.new.many', { n: capes.length }) : t('capes.new.one'))

  let asking = false
  async function check() {
    if (asking || capes.length) return
    asking = true
    try {
      const fresh = await App.GetNewShaurmaCapes()
      if (!fresh.length) return
      look = await App.GetWardrobeActiveLook(accountId).catch(() => null)
      capes = fresh
      picked = fresh[0].id
      if (!windowActive) App.NotifyEvent({ event: 'cape_granted', title: heading, body: fresh.map((c) => c.title).join(', ') }).catch(() => {})
    } catch { /* немає акаунта чи зв'язку: спитаємо після наступного з'єднання */ } finally { asking = false }
  }
  onMount(() => {
    void check()
    const off = [on('capes:granted', check), on('friends:conn', (state: string) => { if (state === 'online') void check() })]
    return () => off.forEach((f) => f())
  })

  $effect(() => {
    if (!box) return
    let gone = false
    let made: WardrobeViewerHandle | null = null
    const host = box
    import('./wardrobe3d').then((m) => m.createWardrobeViewer(host, -0.45)).then((v) => { // спиною: видно плащ
      if (gone) v.dispose()
      else made = viewer = v
    }).catch(() => {})
    return () => { gone = true; made?.dispose(); viewer = null }
  })
  $effect(() => { viewer?.setLook({ skin: look?.skinDataUrl || null, cape: cape?.texture || null, slim: !!look?.slimArms }) })

  function close() {
    App.MarkShaurmaCapesSeen(capes.map((c) => c.id)).catch(() => {})
    capes = []
  }
  async function wear() {
    if (!cape || busy) return
    const { id, title } = cape
    busy = true
    try {
      await App.SelectShaurmaCape('shaurma', id)
      close()
      toast(t('capes.new.worn', { name: title }), 'success')
      onworn()
    } catch (e) { toast(errText(e), 'error') } finally { busy = false }
  }
</script>

<UiModal open={capes.length > 0} title={heading} icon="ti-shirt" size="sm" locked={busy} onclose={close}>
  <div class="nc-model" bind:this={box}></div>
  {#if capes.length > 1}
    <div class="nc-list" role="radiogroup" aria-label={heading}>
      {#each capes as c (c.id)}
        <button type="button" class="nc-cape" class:on={c.id === cape?.id} role="radio" aria-checked={c.id === cape?.id} onclick={() => (picked = c.id)}>
          <span class="nc-cloth" style:background-image={c.texture ? `url('${c.texture}')` : ''}></span>
          <span class="nc-name">{c.title}</span>
        </button>
      {/each}
    </div>
  {:else}
    <div class="nc-title">{cape?.title ?? ''}</div>
  {/if}
  {#snippet footer()}
    <button class="btn btn-ghost" disabled={busy} onclick={close}>{t('capes.new.ok')}</button>
    <button class="btn btn-primary" disabled={busy} onclick={wear}><i class="ti {busy ? 'ti-loader-2 spin' : 'ti-shirt'}"></i> {t('capes.new.try')}</button>
  {/snippet}
</UiModal>

<style>
  .nc-model { height: 280px; cursor: grab; }
  .nc-model:active { cursor: grabbing; }
  .nc-title { text-align: center; font: 700 16px var(--font-ui); color: var(--text); }
  .nc-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(92px, 1fr)); gap: 8px; max-height: 210px; overflow-y: auto; }
  .nc-cape { display: grid; justify-items: center; gap: 7px; padding: 10px 6px; border: 1px solid var(--border); border-radius: 12px; background: var(--hover); color: var(--text); font: 600 11.5px var(--font-ui); cursor: pointer; transition: border-color .15s, background .15s; }
  .nc-cape:hover { background: var(--hover-strong); }
  .nc-cape.on { border-color: var(--orange); }
  /* Лице плаща: клаптик 10×16 з розгортки 64×32. */
  .nc-cloth { width: 40px; height: 64px; border-radius: 3px; background-color: var(--bg-input); background-size: 640% 200%; background-position: 1.852% 6.25%; image-rendering: pixelated; }
  .nc-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
