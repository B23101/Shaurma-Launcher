<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  import { onMount, onDestroy } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import ModFolderPick from './ModFolderPick.svelte'
  import { t } from '../i18n.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import type { ModFolderFile, ModSourceView, ModSourcesView, ModSourcesProgress, SavedModSource } from '../types'

  let {
    packId = '',
    running = false,
    onclose,
    onchanged,
  }: {
    packId?: string
    running?: boolean
    onclose: () => void
    onchanged?: () => void
  } = $props()

  let view = $state<ModSourcesView>({ sources: [], locked: false })
  let saved = $state<SavedModSource[]>([])
  let loading = $state(true)
  let busy = $state(false)
  let progress = $state<{ percent: number; file: string; action: string } | null>(null)
  let offs: Array<() => void> = []

  // Вибір модів у теці: id порожній — тека ще не прикріплена.
  let folder = $state<{ id: string; path: string; files: ModFolderFile[]; mirror: boolean } | null>(null)
  let chosen = $state<Set<string>>(new Set())

  async function load() {
    try {
      const [v, s] = await Promise.all([App.GetModSources(packId), App.GetSavedModSources()])
      view = v ?? { sources: [], locked: false }
      saved = s ?? []
    } catch (e: any) { toast(String(e), 'error') }
    finally { loading = false }
  }

  // Дія з джерелами: під час неї вікно не закривається, а після — оновлюються обидва списки.
  async function run(fn: () => Promise<ModSourcesView | void>, done = ''): Promise<boolean> {
    if (busy) return false
    busy = true
    try {
      const v = await fn()
      if (v) view = v
      saved = (await App.GetSavedModSources()) ?? []
      if (done) toast(done, 'success')
      onchanged?.()
      return true
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000); return false }
    finally { busy = false; progress = null }
  }

  const added = () => t(running ? 'modsrc.addedLive' : 'modsrc.added')

  async function addFile() {
    const path = await App.PickModSourceFile().catch((e: any) => { toast(String(e), 'error'); return '' })
    if (path) await run(() => App.AddModSource(packId, 'file', path), added())
  }

  async function openFolder(id: string, path: string) {
    busy = true
    try {
      const files = (id ? await App.GetModSourceFiles(packId, id) : await App.InspectModFolder(packId, path)) ?? []
      chosen = new Set(files.filter((f) => f.use).map((f) => f.key))
      folder = { id, path, files, mirror: false }
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
    finally { busy = false }
  }
  async function addFolder() {
    const path = await App.PickModSourceFolder().catch((e: any) => { toast(String(e), 'error'); return '' })
    if (path) await openFolder('', path)
  }

  async function saveFolder() {
    const f = folder
    if (!f) return
    const usable = f.files.filter((x) => !x.older && (x.status === 'mod' || x.status === 'unknown'))
    const skip = usable.filter((x) => !chosen.has(x.key)).map((x) => x.key)
    const extra = usable.filter((x) => x.status === 'unknown' && chosen.has(x.key)).map((x) => x.key)
    const ok = await run(() => f.id ? App.SetModSourceFiles(packId, f.id, skip, extra)
      : f.mirror ? App.AddModSource(packId, 'folder', f.path) : App.AddModFolder(packId, f.path, skip, extra), f.id ? '' : added())
    if (ok) folder = null
  }

  async function remove(s: ModSourceView) {
    const copies = s.kind !== 'folder'
    const ok = await confirmDialog(t('modsrc.detachTitle'), t(!copies ? 'modsrc.detachBody' : running ? 'modsrc.detachBodyLive' : 'modsrc.detachBodyFile'), { danger: copies })
    if (ok) await run(() => App.RemoveModSource(packId, s.id))
  }

  async function syncNow() {
    await run(async () => {
      const r = await App.SyncModSources(packId)
      const changed = r.copied + r.restored + r.removed + r.moved
      if (changed > 0 || !r.deferred) toast(changed > 0 ? t('modsrc.syncedN', { n: changed }) : t('modsrc.upToDate'), 'success')
      if (r.deferred) toast(t('modsrc.deferredN', { n: r.deferred }), 'info')
      if (r.errors?.length) toast(r.errors[0], 'error')
      return App.GetModSources(packId)
    })
  }

  // Копія відкріпленого джерела лишається в збірці звичайним модом.
  const keepMod = (name: string) => run(async () => {
    await App.CancelPendingMod(packId, name)
    return App.GetModSources(packId)
  })

  function actionText(a: string): string {
    if (a === 'copy') return t('modsrc.copying')
    if (a === 'remove') return t('modsrc.removing')
    return t('modsrc.checking')
  }

  onMount(() => {
    load()
    offs.push(on('mods:sources:progress', (d: ModSourcesProgress) => {
      if (d?.packId === packId && busy) progress = { percent: d.percent, file: d.file, action: d.action }
    }))
    offs.push(on('mods:changed', (id: string) => { if (id === packId && !busy) load() }))
  })
  onDestroy(() => { offs.forEach(f => f()); offs = [] })

  const hasFolder = $derived(view.locked)
  const removing = $derived(view.removing ?? [])
  const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
  // Уже прикріплені збережені джерела видно у списку збірки з зіркою.
  const offered = $derived(saved.filter((x) => !view.sources.some((s) => s.kind === x.kind && same(s.path, x.path))))
  const base = (p: string) => p.replace(/[\\/]+$/, '').split(/[\\/]/).pop() ?? p
  const titleOf = (s: ModSourceView) => s.title || s.fileName || base(s.path)
  const canSave = $derived(!!folder && (folder.mirror || chosen.size > 0 || !!folder.id))
</script>

{#snippet face(icon: string | undefined, kind: string)}
  <span class="ms-ic" class:dir={kind !== 'file'}>{#if icon}<img src={icon} alt="" />{:else}<i class="ti {kind === 'file' ? 'ti-puzzle' : kind === 'folder' ? 'ti-folders' : 'ti-folder'}"></i>{/if}</span>
{/snippet}

<UiModal
  open={true}
  title={folder ? t('modsrc.folderTitle') : t('modsrc.title')}
  subtitle={folder ? folder.path : t('modsrc.subtitle')}
  icon={folder ? 'ti-folder' : 'ti-link'}
  color="var(--violet)"
  width="720px"
  locked={busy}
  onclose={() => { if (busy) return; if (folder) folder = null; else onclose() }}
>
  <div class="ms-body" aria-busy={busy}>
    {#if folder}
      {#if !folder.id && !hasFolder && view.sources.length === 0}
        <div class="ms-mode">
          <span class="ms-seg" role="group">
            <button type="button" class:on={!folder.mirror} aria-pressed={!folder.mirror} onclick={() => (folder!.mirror = false)}>{t('modsrc.modePick')}</button>
            <button type="button" class:on={folder.mirror} aria-pressed={folder.mirror} onclick={() => (folder!.mirror = true)}>{t('modsrc.modeMirror')}</button>
          </span>
          <span class="ms-dim">{t(folder.mirror ? 'modsrc.mirrorHint' : 'modsrc.pickHint')}</span>
        </div>
      {:else}
        <span class="ms-dim">{t('modsrc.pickHint')}</span>
      {/if}
      {#if !folder.mirror}<ModFolderPick files={folder.files} bind:chosen />{/if}
    {:else if loading}
      <p class="ms-empty"><i class="ti ti-loader spin"></i></p>
    {:else}
      {#if hasFolder}<div class="ms-note"><i class="ti ti-lock"></i> {t('modsrc.folderLocked')}</div>{/if}
      {#if view.sources.length === 0 && removing.length === 0}
        <div class="ms-empty"><span class="ms-empty-ic"><i class="ti ti-link"></i></span><p>{t('modsrc.empty')}</p></div>
      {:else}
        {#if offered.length}<h4>{t('modsrc.here')}</h4>{/if}
        <div class="ms-list">
          {#each view.sources as s (s.id)}
            <div class="ms-row" class:missing={s.missing || s.problem}>
              {@render face(s.icon, s.kind)}
              <div class="ms-info">
                <div class="ms-name">
                  <b>{titleOf(s)}</b>
                  {#if s.version}<span class="ms-ver">{s.version}</span>{/if}
                  {#if s.kind === 'pick'}<span class="ms-badge">{t('modsrc.pickN', { n: s.files?.length ?? 0 })}</span>{/if}
                  {#if s.kind === 'folder'}<span class="ms-badge">{t('modsrc.kindFolder')}</span>{/if}
                  {#if s.missing}<span class="ms-badge warn">{t('modsrc.missing')}</span>
                  {:else if s.problem}<span class="ms-badge warn">{t(`modsrc.st.${s.problem}`)}</span>{/if}
                </div>
                <div class="ms-path" use:launcherTip={s.path}>{s.path}</div>
              </div>
              {#if s.kind === 'pick' && !s.missing}
                <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => openFolder(s.id, s.path)}><i class="ti ti-list-check"></i> {t('modsrc.edit')}</button>
              {/if}
              <button class="ms-act star" class:on={s.starred} aria-pressed={!!s.starred} aria-label={t(s.starred ? 'modsrc.unstar' : 'modsrc.star')} disabled={busy}
                      onclick={() => run(() => App.StarModSource(packId, s.id, !s.starred))} use:launcherTip={t(s.starred ? 'modsrc.unstar' : 'modsrc.star')}>
                <i class="ti {s.starred ? 'ti-star-filled' : 'ti-star'}"></i>
              </button>
              <button class="ms-act del" aria-label={t('modsrc.detach')} disabled={busy} onclick={() => remove(s)} use:launcherTip={t('modsrc.detach')}>
                <i class="ti ti-unlink"></i>
              </button>
            </div>
          {/each}
          {#each removing as name (name)}
            <div class="ms-row leaving">
              {@render face('', 'file')}
              <div class="ms-info">
                <div class="ms-name"><b>{name}</b></div>
                <div class="ms-path"><i class="ti ti-clock"></i> {t('modsrc.removingAfter')}</div>
              </div>
              <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => keepMod(name)}>{t('modsrc.keep')}</button>
            </div>
          {/each}
        </div>
      {/if}

      {#if offered.length}
        <h4><i class="ti ti-star-filled"></i> {t('modsrc.saved')}</h4>
        <div class="ms-list">
          {#each offered as x (x.id)}
            <div class="ms-row flat" class:missing={x.missing}>
              {@render face(x.icon, x.kind)}
              <div class="ms-info">
                <div class="ms-name">
                  <b>{x.title}</b>
                  {#if x.version}<span class="ms-ver">{x.version}</span>{/if}
                  {#if x.kind !== 'file' && !x.missing}<span class="ms-badge">{t('modsrc.pickN', { n: x.count })}</span>{/if}
                  {#if x.missing}<span class="ms-badge warn">{t('modsrc.missing')}</span>{/if}
                </div>
                <div class="ms-path" use:launcherTip={x.path}>{x.path}</div>
              </div>
              <button class="btn btn-ghost btn-sm" disabled={busy || x.missing || hasFolder || (x.kind === 'folder' && view.sources.length > 0)}
                      onclick={() => run(() => App.AddSavedModSource(packId, x.id), added())}><i class="ti ti-plus"></i> {t('modsrc.use')}</button>
              <button class="ms-act star on" aria-label={t('modsrc.unstar')} disabled={busy} onclick={() => run(() => App.DeleteSavedModSource(x.id))} use:launcherTip={t('modsrc.unstar')}>
                <i class="ti ti-star-filled"></i>
              </button>
            </div>
          {/each}
        </div>
      {/if}
    {/if}

    {#if progress}
      <div class="ms-progress" role="progressbar" aria-valuenow={progress.percent} aria-valuemin="0" aria-valuemax="100">
        <div class="ms-progress-top">
          <span>{actionText(progress.action)}{#if progress.file}: <b>{progress.file}</b>{/if}</span>
          <span>{progress.percent}%</span>
        </div>
        <div class="ms-bar"><div class="ms-bar-fill" style={`width:${progress.percent}%`}></div></div>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    {#if folder}
      <button class="btn btn-ghost" onclick={() => (folder = null)} disabled={busy}>{t('modsrc.back')}</button>
      <button class="btn btn-primary" onclick={saveFolder} disabled={busy || !canSave}>
        {#if busy}<i class="ti ti-loader spin"></i>{/if}
        {folder.mirror ? t('modsrc.use') : t(folder.id ? 'modsrc.saveN' : 'modsrc.addN', { n: chosen.size })}
      </button>
    {:else}
      <button class="btn btn-ghost" onclick={addFile} disabled={busy || hasFolder} use:launcherTip={hasFolder ? t('modsrc.folderExclusive') : ''}>
        <i class="ti ti-file-plus"></i> {t('modsrc.addFile')}
      </button>
      <button class="btn btn-ghost" onclick={addFolder} disabled={busy || hasFolder} use:launcherTip={hasFolder ? t('modsrc.folderExclusive') : ''}>
        <i class="ti ti-folder-plus"></i> {t('modsrc.addFolder')}
      </button>
      {#if view.sources.length > 0}
        <button class="btn btn-ghost" onclick={syncNow} disabled={busy}><i class="ti ti-refresh" class:spin={busy}></i> {t('modsrc.syncNow')}</button>
      {/if}
      <button class="btn btn-primary" onclick={onclose} disabled={busy}>{t('modsrc.close')}</button>
    {/if}
  {/snippet}
</UiModal>

<style>
  .ms-body { display: flex; flex-direction: column; gap: 12px; }
  h4 { display: flex; align-items: center; gap: 6px; margin: 4px 0 -4px; font-size: 12.5px; font-weight: 700; color: var(--text-mute); }
  h4 i { color: var(--yellow); }
  .ms-empty { display: flex; flex-direction: column; align-items: center; gap: 12px; margin: 0; padding: 28px 40px; text-align: center; color: var(--text-mute); }
  .ms-empty p { margin: 0; max-width: 380px; line-height: 1.5; }
  .ms-empty-ic { width: 52px; height: 52px; display: grid; place-items: center; border-radius: 15px; font-size: 24px; color: var(--violet); background: color-mix(in srgb, var(--violet) 14%, transparent); }
  .ms-note { display: flex; gap: 8px; align-items: center; padding: 10px 12px; border-radius: 10px;
    background: color-mix(in srgb, var(--violet) 14%, transparent); font-size: 13px; }
  .ms-mode { display: flex; flex-direction: column; align-items: flex-start; gap: 8px; }
  .ms-dim { font-size: 12.5px; color: var(--text-mute); }
  .ms-seg { display: inline-flex; padding: 3px; gap: 2px; border-radius: 10px; background: var(--bg-panel); border: 1px solid var(--border); }
  .ms-seg button { height: 28px; padding: 0 13px; border: 0; border-radius: 7px; background: none; color: var(--text-mute); font: 600 12.5px var(--font-ui); cursor: pointer; }
  .ms-seg button.on { background: var(--violet); color: #fff; }
  .ms-seg button:focus-visible { outline: 2px solid var(--orange); outline-offset: 2px; }

  .ms-list { display: flex; flex-direction: column; border: 1px solid var(--border); border-radius: 13px; overflow: hidden; }
  .ms-row { display: flex; align-items: center; gap: 12px; min-height: 62px; box-sizing: border-box; padding: 9px 10px 9px 12px; background: var(--bg-card); }
  .ms-row + .ms-row { border-top: 1px solid var(--border); }
  .ms-row.flat { background: none; }
  .ms-row.missing .ms-ic { filter: grayscale(1); opacity: .6; }
  .ms-row.leaving .ms-info, .ms-row.leaving .ms-ic { opacity: .55; }
  .ms-ic { flex: none; width: 42px; height: 42px; display: grid; place-items: center; overflow: hidden; border-radius: 11px; font-size: 20px; color: var(--violet); background: color-mix(in srgb, var(--violet) 13%, var(--bg-input)); }
  .ms-ic.dir { color: var(--orange); background: rgba(var(--orange-rgb), .13); }
  .ms-ic img { width: 100%; height: 100%; object-fit: cover; }
  .ms-info { flex: 1; min-width: 0; }
  .ms-name { display: flex; align-items: center; gap: 8px; min-width: 0; font-size: 14px; }
  .ms-name b { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 650; }
  .ms-ver { flex: none; max-width: 120px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 500 11.5px var(--font-mono); color: var(--text-mute); }
  .ms-path { margin-top: 3px; font: 500 11.5px var(--font-mono); color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ms-badge { flex: none; padding: 2px 8px; border-radius: 6px; font-size: 11px; font-weight: 600; color: var(--text-mute); background: var(--hover-strong); }
  .ms-badge.warn { color: var(--orange); background: rgba(var(--orange-rgb), .16); }
  .ms-act { flex: none; width: 34px; height: 34px; display: grid; place-items: center; border: 0; border-radius: 9px; background: none; color: var(--text-mute); font-size: 17px; cursor: pointer; transition: background .14s, color .14s; }
  .ms-act + .ms-act { margin-left: -8px; }
  .ms-act:hover:not(:disabled) { background: var(--hover-strong); color: var(--text); }
  .ms-act:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; }
  .ms-act:disabled { opacity: .5; cursor: default; }
  .ms-act.star.on, .ms-act.star:hover:not(:disabled) { color: var(--yellow); }
  .ms-act.del:hover:not(:disabled) { color: var(--red); background: color-mix(in srgb, var(--red) 13%, transparent); }

  .ms-progress { padding: 10px 12px; border-radius: 10px; background: color-mix(in srgb, var(--violet) 12%, transparent); }
  .ms-progress-top { display: flex; justify-content: space-between; gap: 8px; font-size: 13px; margin-bottom: 6px; }
  .ms-progress-top span:first-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ms-bar { height: 6px; border-radius: 999px; background: var(--hover-strong); overflow: hidden; }
  .ms-bar-fill { height: 100%; background: var(--violet); transition: width .15s ease; }
</style>
