<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import MiniSkin3D from '../wardrobe/MiniSkin3D.svelte'
  import MascotEditor from './MascotEditor.svelte'
  import '../settings/settings.css'
  import { fileDrop } from '../ui/fileDrop'
  import { App } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { loadMascots, mascotFile, mascots } from './mascots.svelte'
  import type { MascotItem, MascotSettings } from './types'

  let { accountId, onclose }: { accountId: string; onclose: () => void } = $props()

  loadMascots()
  const view = $derived(mascots.view)
  let editing = $state.raw<{ item: MascotItem | null } | null>(null)
  let adding = $state(false)
  const fail = (e: any) => toast(String(e?.message ?? e), 'error', 8000)

  // Повзунок шле десятки значень за секунду: сторінка міняється одразу, а на диск іде останнє.
  let timer: ReturnType<typeof setTimeout> | undefined
  function set(patch: Partial<MascotSettings>) {
    if (!mascots.view) return
    const next = { ...mascots.view.settings, ...patch }
    mascots.view = { ...mascots.view, settings: next }
    clearTimeout(timer)
    timer = setTimeout(() => { App.SaveMascotSettings(next).catch(fail) }, 250)
  }

  async function add(paths: string[]) {
    adding = true
    try { for (const p of paths) await App.AddMascotFile(p) } catch (e) { fail(e) }
    finally { adding = false }
  }
  async function pick() {
    const p = await App.PickMascotFile().catch(() => '')
    if (p) await add([p])
  }
  async function remove(i: MascotItem) {
    if (await confirmDialog(t('mascot.deleteTitle', { name: i.name }), t('mascot.deleteMsg'), { confirmLabel: t('mascot.delete'), cancelLabel: t('cancel'), danger: true })) App.DeleteMascot(i.id).catch(fail)
  }
</script>

<UiModal open title={t('mascot.title')} subtitle={t('mascot.subtitle')} icon="ti-mood-smile" width="820px" {onclose}>
  {#if !view}<SkeletonRows count={5} height={60} />
  {:else}
    {@const s = view.settings}
    <div class="lib" data-drop-text={t('mascot.drop')} use:fileDrop={{ onfiles: add, disabled: !!editing }}>
      <button class="add" onclick={() => (editing = { item: null })}><i class="ti ti-user-plus"></i><b>{t('mascot.newCharacter')}</b><small>{t('mascot.newCharacterSub')}</small></button>
      <button class="add" onclick={pick} disabled={adding}><i class="ti {adding ? 'ti-loader spin' : 'ti-photo-plus'}"></i><b>{t('mascot.addFile')}</b><small>{t('mascot.addFileSub')}</small></button>
      {#each view.items as i (i.id)}
        <article class:on={s.mode === 'one' && s.current === i.id}>
          <button class="pic" onclick={() => set({ on: true, current: i.id, mode: 'one' })} aria-label={t('mascot.show', { name: i.name })}>
            {#if i.kind === 'image'}<img src={mascotFile(i.file)} alt="" loading="lazy" />
            {:else if i.kind === 'character'}<MiniSkin3D slim={!!i.slim} textureUrl={mascotFile(i.file)} capeTextureUrl={mascotFile(i.cape)} />
            {:else}<i class="ti ti-cube-3d-sphere"></i>{/if}
          </button>
          <footer>
            <b title={i.name}>{i.name}</b>
            <button class="ibtn" onclick={() => (editing = { item: i })} aria-label={t('mascot.edit')} title={t('mascot.edit')}><i class="ti ti-pencil"></i></button>
            <button class="ibtn" onclick={() => remove(i)} aria-label={t('mascot.delete')} title={t('mascot.delete')}><i class="ti ti-trash"></i></button>
          </footer>
        </article>
      {/each}
    </div>

    {#if view.items.length}
      <div class="rows">
        <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.on')}</div></div>
          <div class="st-row-ctl"><button type="button" class="toggle" class:on={s.on} role="switch" aria-checked={s.on} aria-label={t('mascot.on')} onclick={() => set({ on: !s.on })}></button></div></div>
        <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.mode')}</div>{#if s.mode === 'season'}<div class="st-row-hint">{t('mascot.seasonHint')}</div>{/if}</div>
          <div class="st-row-ctl"><StSelect ariaLabel={t('mascot.mode')} value={s.mode} minWidth="230px" options={(['one', 'season', 'day', 'open'] as const).map((m) => ({ value: m, label: t('mascot.mode.' + m) }))} onchange={(v) => set({ mode: v as MascotSettings['mode'] })} /></div></div>
        <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.side')}</div></div>
          <div class="st-row-ctl"><StSelect ariaLabel={t('mascot.side')} value={s.side} minWidth="230px" options={(['left', 'center', 'right'] as const).map((m) => ({ value: m, label: t('mascot.side.' + m) }))} onchange={(v) => set({ side: v as MascotSettings['side'] })} /></div></div>
        {#each [['size', 15, 100, '%'], ['opacity', 10, 100, '%'], ['offsetX', -400, 400, ' px'], ['offsetY', -400, 400, ' px']] as const as [key, min, max, unit] (key)}
          <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.' + key)}</div></div>
            <div class="st-row-ctl range"><input type="range" {min} {max} value={s[key]} aria-label={t('mascot.' + key)} oninput={(e) => set({ [key]: Number(e.currentTarget.value) })} /><b>{s[key]}{unit}</b></div></div>
        {/each}
        <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.flip')}</div></div>
          <div class="st-row-ctl"><button type="button" class="toggle" class:on={s.flip} role="switch" aria-checked={s.flip} aria-label={t('mascot.flip')} onclick={() => set({ flip: !s.flip })}></button></div></div>
        {#if view.items.some((i) => i.kind === 'character' && !i.still)}
          <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.roam')}</div><div class="st-row-hint">{t('mascot.roamHint')}</div></div>
            <div class="st-row-ctl"><button type="button" class="toggle" class:on={s.roam} role="switch" aria-checked={s.roam} aria-label={t('mascot.roam')} onclick={() => set({ roam: !s.roam })}></button></div></div>
          {#if s.roam}
            <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.roamSize')}</div></div>
              <div class="st-row-ctl range"><input type="range" min="80" max="260" value={s.roamSize} aria-label={t('mascot.roamSize')} oninput={(e) => set({ roamSize: Number(e.currentTarget.value) })} /><b>{s.roamSize} px</b></div></div>
          {/if}
          <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.talk')}</div></div>
            <div class="st-row-ctl"><StSelect ariaLabel={t('mascot.talk')} value={s.talk} minWidth="230px" options={(['off', 'rare', 'normal', 'often'] as const).map((m) => ({ value: m, label: t('mascot.talk.' + m) }))} onchange={(v) => set({ talk: v as MascotSettings['talk'] })} /></div></div>
          <div class="st-row"><div class="st-row-text"><div class="st-row-name">{t('mascot.ai')}</div><div class="st-row-hint">{t('mascot.aiHint')}</div></div>
            <div class="st-row-ctl"><button type="button" class="toggle" class:on={s.ai} role="switch" aria-checked={s.ai} aria-label={t('mascot.ai')} onclick={() => set({ ai: !s.ai })}></button></div></div>
        {/if}
      </div>
    {/if}

    <details>
      <summary>{t('mascot.how')}</summary>
      <ol>{#each [1, 2, 3, 4, 5, 6, 7, 8] as n (n)}<li>{t('mascot.how' + n)}</li>{/each}</ol>
    </details>
  {/if}
</UiModal>

{#if editing}{#key editing}<MascotEditor item={editing.item} {accountId} onclose={() => (editing = null)} />{/key}{/if}

<style>
  .lib { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 10px; }
  .lib > * { height: 188px; box-sizing: border-box; border-radius: 14px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text); overflow: hidden; }
  .add { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 6px; padding: 14px; border-style: dashed; border-color: var(--border-hi); text-align: center; cursor: pointer; }
  .add:hover { border-color: var(--orange); }
  .add i { font-size: 28px; color: var(--orange); }
  .add b { font: 700 13px var(--font-ui); }
  .add small { font: 500 11.5px/1.35 var(--font-ui); color: var(--text-mute); }
  article { display: flex; flex-direction: column; }
  article.on { border-color: var(--orange); }
  .pic { flex: 1; min-height: 0; display: grid; grid-template: minmax(0, 1fr) / minmax(0, 1fr); place-items: center; padding: 8px; border: 0; background: none; color: var(--text-mute); cursor: pointer; }
  .pic:hover { background: var(--hover); }
  .pic img { width: 100%; height: 100%; min-height: 0; object-fit: contain; }
  .pic > i { font-size: 52px; }
  footer { display: flex; align-items: center; gap: 2px; padding: 6px 6px 6px 12px; border-top: 1px solid var(--border); }
  footer b { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 600 12.5px var(--font-ui); }
  .ibtn { display: grid; place-items: center; width: 28px; height: 28px; border: 0; border-radius: 8px; background: none; color: var(--text-mute); font-size: 15px; cursor: pointer; }
  .ibtn:hover { background: var(--hover); color: var(--text); }
  .rows { margin-top: 16px; }
  .toggle { padding: 0; }
  .range { display: flex; align-items: center; gap: 12px; }
  .range input { width: 210px; }
  .range b { width: 58px; text-align: right; font: 600 12px var(--font-mono); }
  details { margin-top: 14px; font-size: 12.5px; color: var(--text-mute); }
  summary { cursor: pointer; color: var(--text); font-weight: 600; }
  ol { margin: 8px 0 0; padding-left: 20px; line-height: 1.6; }
</style>
