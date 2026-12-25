<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { recallCount, rememberCount } from '../ui/listMemory'
  import { tip as launcherTip } from '../friends/tooltip'

  import Portal from '../ui/Portal.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import '../settings/settings.css'
  import { onDestroy } from 'svelte'
  import { t } from '../i18n.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { smartImage } from '../ui/smartImage'
  import { windowVisibility } from '../ui/visible.svelte'
  import type { ScreenshotEntry, NewScreenshotEvent } from '../types'
  import ScreenshotEditor from './ScreenshotEditor.svelte'

  let { packId, packName = '' } = $props<{ packId: string; packName?: string }>()

  let entries = $state<ScreenshotEntry[]>([])
  let loading = $state(true)
  let lastSignature = $state('')
  let thumbCache = $state<Record<string, string>>({})

  function thumbKey(entry: ScreenshotEntry): string {
    return entry.fileName + ':' + (entry.modifiedTs || 0)
  }

  async function load() {
    try {
      entries = await App.ListScreenshots(packId)
      rememberCount('shots:' + packId, entries?.length ?? 0)
    } catch {
      entries = []
    }
    loading = false
  }

  const thumbConcurrency = 4
  let thumbQueue: string[] = []
  let thumbActive = 0
  let thumbGen = 0
  let lastListKey = ''

  function enqueueThumb(entry: ScreenshotEntry) {
    const key = thumbKey(entry)
    if (thumbCache[key] || thumbQueue.includes(key)) return
    thumbQueue.push(key)
    pumpThumbQueue()
  }

  function pumpThumbQueue() {
    const gen = thumbGen
    while (thumbActive < thumbConcurrency && thumbQueue.length > 0) {
      const key = thumbQueue.shift()!
      thumbActive++
      const fileName = key.slice(0, key.lastIndexOf(':'))
      App.GetScreenshotThumbnail(packId, fileName)
        .then(url => {
          if (gen === thumbGen) thumbCache = { ...thumbCache, [key]: url }
        })
        .catch(() => {
        })
        .finally(() => {
          thumbActive--
          pumpThumbQueue()
        })
    }
  }

  $effect(() => {
    const key = entries.map(thumbKey).join('|')
    if (key === lastListKey) return
    lastListKey = key
    thumbGen++
    thumbQueue = []
    const valid = new Set(entries.map(thumbKey))
    const pruned: Record<string, string> = {}
    for (const k of Object.keys(thumbCache)) if (valid.has(k)) pruned[k] = thumbCache[k]
    if (Object.keys(pruned).length !== Object.keys(thumbCache).length) {
      thumbCache = pruned
    }
  })

  // Лазі-завантаження мініатюри: запит іде лише коли картка наближається до в'юпорту (rootMargin 400px) — при сотні скріншотів не.
  function lazyThumb(node: HTMLElement, entry: ScreenshotEntry) {
    let io: IntersectionObserver | null = null
    function ensure() {
      if (io) return
      if (thumbCache[thumbKey(entry)] || thumbQueue.includes(thumbKey(entry))) return
      io = new IntersectionObserver(es => {
        for (const e of es) {
          if (e.isIntersecting) {
            enqueueThumb(entry)
            break
          }
        }
      }, { rootMargin: '400px' })
      io.observe(node)
    }
    ensure()
    return {
      update(next: ScreenshotEntry) {
        entry = next
        io?.disconnect()
        io = null
        ensure()
      },
      destroy() {
        io?.disconnect()
      }
    }
  }

  const unsubNew = on('gallery:new-screenshot', (data: NewScreenshotEvent) => {
    if (data.packId !== packId) return
    if (entries.some(e => e.fileName === data.entry.fileName)) return
    entries = [data.entry, ...entries]
  })

  let pollTimer: ReturnType<typeof setInterval> | undefined
  async function pollTick() {
    if (!windowVisibility.visible) return
    try {
      const sig = await App.ScreenshotsSignature(packId)
      if (sig !== lastSignature) {
        lastSignature = sig
        await load()
      }
    } catch {
    }
  }

  $effect(() => {
    if (!packId) return
    loading = true
    load().then(() => { App.ScreenshotsSignature(packId).then(s => lastSignature = s).catch(() => {}) })
    pollTimer = setInterval(pollTick, 4000)
    return () => { if (pollTimer) clearInterval(pollTimer) }
  })

  onDestroy(() => { unsubNew() })

  function fmtDate(rfc: string): string {
    const d = new Date(rfc)
    if (isNaN(d.getTime())) return ''
    return d.toLocaleString(undefined, { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })
  }

  let ctxMenu = $state<{ entry: ScreenshotEntry; x: number; y: number } | null>(null)

  function openCtx(e: MouseEvent, entry: ScreenshotEntry) {
    e.preventDefault()
    const W = 220, H = 260
    ctxMenu = {
      entry,
      x: Math.max(4, Math.min(e.clientX, window.innerWidth - W - 8)),
      y: Math.max(4, Math.min(e.clientY, window.innerHeight - H - 8)),
    }
  }

  $effect(() => {
    if (!ctxMenu) return
    const close = () => { ctxMenu = null }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') ctxMenu = null }
    window.addEventListener('click', close)
    window.addEventListener('blur', close)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('click', close)
      window.removeEventListener('blur', close)
      window.removeEventListener('keydown', onKey)
    }
  })

  async function ctxAction(act: string, entry: ScreenshotEntry) {
    ctxMenu = null
    switch (act) {
      case 'open':
        openEditor(entry)
        break
      case 'copy':
        try {
          await App.CopyScreenshotToClipboard(packId, entry.fileName)
          toast(t('gallery.copied'), 'success')
        } catch (e: any) {
          toast(t('error.withMessage', { message: e }), 'error')
        }
        break
      case 'copyPath':
        try {
          await App.CopyScreenshotPathToClipboard(packId, entry.fileName)
          toast(t('gallery.pathCopied'), 'success')
        } catch (e: any) {
          toast(t('error.withMessage', { message: e }), 'error')
        }
        break
      case 'reveal':
        try { await App.RevealScreenshot(packId, entry.fileName) } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
        break
      case 'openViewer':
        try { await App.OpenScreenshotInDefaultApp(packId, entry.fileName) } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
        break
      case 'rename':
        openRename(entry)
        break
      case 'details':
        openDetails(entry)
        break
      case 'delete':
        await deleteEntry(entry)
        break
    }
  }

  let renamePrompt = $state<{ entry: ScreenshotEntry } | null>(null)
  let renameValue = $state('')

  function openRename(entry: ScreenshotEntry) {
    renameValue = entry.fileName
    renamePrompt = { entry }
  }

  async function submitRename() {
    const p = renamePrompt
    if (!p) return
    renamePrompt = null
    const name = renameValue.trim()
    if (!name || name === p.entry.fileName) return
    try {
      await App.RenameScreenshot(packId, p.entry.fileName, name)
      toast(t('gallery.renamed'), 'success')
      await load()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  let detailsPrompt = $state<{ entry: ScreenshotEntry } | null>(null)
  let detailsTitle = $state('')
  let detailsDesc = $state('')

  function openDetails(entry: ScreenshotEntry) {
    detailsTitle = entry.title ?? ''
    detailsDesc = entry.description ?? ''
    detailsPrompt = { entry }
  }

  async function submitDetails() {
    const p = detailsPrompt
    if (!p) return
    detailsPrompt = null
    try {
      await App.SetScreenshotMeta(packId, p.entry.fileName, detailsTitle.trim(), detailsDesc.trim())
      toast(t('gallery.saved'), 'success')
      await load()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function deleteEntry(entry: ScreenshotEntry) {
    const ok = await confirmDialog(
      t('gallery.deleteConfirm', { name: entry.title || entry.fileName }),
      t('gallery.deleteConfirmHint'),
      { confirmLabel: t('gallery.delete'), cancelLabel: t('cancel'), danger: true }
    )
    if (!ok) return
    try {
      await App.DeleteScreenshot(packId, entry.fileName)
      entries = entries.filter(e => e.fileName !== entry.fileName)
      toast(t('gallery.deleted'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  let editing = $state<ScreenshotEntry | null>(null)

  function openEditor(entry: ScreenshotEntry) {
    editing = entry
  }

  function closeEditor() {
    editing = null
  }

  async function onEditorSaved() {
    await load()
  }
</script>

{#if loading && entries.length === 0}
  <SkeletonRows count={recallCount('shots:' + packId, 6)} grid={200} height={180} gap={14} icon={0} label={t('gallery.loading')} />
{:else if entries.length === 0}
  <div class="card">
    <div style="padding:36px 24px;text-align:center;color:var(--text-mute)">
      <i class="ti ti-photo-off empty-float" style="font-size:32px;opacity:.5;display:block;margin-bottom:10px"></i>
      <div style="font-size:13px;font-weight:700;color:var(--text);margin-bottom:4px">{t('gallery.empty')}</div>
      <div style="font-size:12px">{t('gallery.emptyHint')}</div>
    </div>
  </div>
{:else}
  <div class="gal-grid">
    {#each entries as entry, i (entry.fileName)}
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="gal-card rise-in" use:lazyThumb={entry} style="animation-delay:{Math.min(i, 8) * 20}ms" onclick={() => openEditor(entry)} oncontextmenu={(e) => openCtx(e, entry)}>
        <div class="gal-thumb">
          {#if thumbCache[thumbKey(entry)]}
            <img src={thumbCache[thumbKey(entry)]} alt={entry.fileName} loading="lazy" use:smartImage />
          {:else}
            <i class="ti ti-photo"></i>
          {/if}
        </div>
        <div class="gal-meta">
          <div class="gal-title" use:launcherTip={entry.title || entry.fileName}>{entry.title || entry.fileName}</div>
          <div class="gal-date">{fmtDate(entry.modified)}</div>
        </div>
        <button aria-label={t('gallery.editDetails')} class="gal-more" use:launcherTip={t('gallery.editDetails')} onclick={(e: any) => { e.stopPropagation(); openCtx(e, entry) }}>
          <i class="ti ti-dots-vertical"></i>
        </button>
      </div>
    {/each}
  </div>
{/if}

{#if ctxMenu}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="ctx-menu" style="left:{ctxMenu.x}px;top:{ctxMenu.y}px" oncontextmenu={(e) => e.preventDefault()}>
    <button type="button" class="ctx-item" onclick={() => ctxAction('open', ctxMenu!.entry)}>
      <i class="ti ti-edit"></i> {t('gallery.edit')}
    </button>
    <button type="button" class="ctx-item" onclick={() => ctxAction('copy', ctxMenu!.entry)}>
      <i class="ti ti-copy"></i> {t('gallery.copy')}
    </button>
    <button type="button" class="ctx-item" onclick={() => ctxAction('copyPath', ctxMenu!.entry)}>
      <i class="ti ti-link"></i> {t('gallery.copyPath')}
    </button>
    <button type="button" class="ctx-item" onclick={() => ctxAction('reveal', ctxMenu!.entry)}>
      <i class="ti ti-folder-open"></i> {t('gallery.reveal')}
    </button>
    <button type="button" class="ctx-item" onclick={() => ctxAction('openViewer', ctxMenu!.entry)}>
      <i class="ti ti-photo-search"></i> {t('gallery.openInViewer')}
    </button>
    <button type="button" class="ctx-item" onclick={() => ctxAction('details', ctxMenu!.entry)}>
      <i class="ti ti-notes"></i> {t('gallery.editDetails')}
    </button>
    <button type="button" class="ctx-item" onclick={() => ctxAction('rename', ctxMenu!.entry)}>
      <i class="ti ti-pencil"></i> {t('gallery.rename')}
    </button>
    <button type="button" class="ctx-item danger" onclick={() => ctxAction('delete', ctxMenu!.entry)}>
      <i class="ti ti-trash"></i> {t('gallery.delete')}
    </button>
  </div>
{/if}

{#if renamePrompt}
  <UiModal open={true} onclose={() => renamePrompt = null} size="sm" icon="ti-pencil" title={t('gallery.rename')}>
    <div class="rl-name" style="margin-bottom:8px">{t('gallery.renameTo')}</div>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="st-input mono grow" value={renameValue} oninput={(e: any) => renameValue = e.target.value}
           onkeydown={(e: any) => { if (e.key === 'Enter') submitRename() }} autofocus />
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => renamePrompt = null}>{t('gallery.cancel')}</button>
      <button class="btn btn-primary" onclick={submitRename} disabled={!renameValue.trim()}>{t('gallery.save')}</button>
    {/snippet}
  </UiModal>
{/if}

{#if detailsPrompt}
  <UiModal open={true} onclose={() => detailsPrompt = null} icon="ti-file-description" title={t('gallery.editDetails')}>
    <div class="rl-name" style="margin-bottom:6px">{t('gallery.title')}</div>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="st-input grow" placeholder={t('gallery.titlePlaceholder')} value={detailsTitle}
           oninput={(e: any) => detailsTitle = e.target.value} style="margin-bottom:14px" autofocus />
    <div class="rl-name" style="margin-bottom:6px">{t('gallery.description')}</div>
    <textarea class="st-input grow" placeholder={t('gallery.descriptionPlaceholder')} rows="4"
              value={detailsDesc}
              oninput={(e: any) => detailsDesc = e.target.value}></textarea>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => detailsPrompt = null}>{t('gallery.cancel')}</button>
      <button class="btn btn-primary" onclick={submitDetails}>{t('gallery.save')}</button>
    {/snippet}
  </UiModal>
{/if}

{#if editing}
  <Portal>
    <ScreenshotEditor
      packId={packId}
      entry={editing}
      onClose={closeEditor}
      onSaved={onEditorSaved}
    />
  </Portal>
{/if}

<style>

  .gal-grid {
    display:grid; grid-template-columns:repeat(auto-fill, minmax(200px, 1fr)); gap:14px;
  }
  .gal-card { content-visibility: auto; contain-intrinsic-size: auto 180px; }
  .gal-card {
    position:relative; border-radius:var(--r-md); overflow:hidden; cursor:pointer;
    background:var(--bg-input); border:1px solid var(--border); transition:border-color .15s, transform .15s;
  }
  .gal-card:hover { border-color:var(--border-hi); transform:translateY(-2px); }
  .gal-thumb {
    aspect-ratio:16/9; display:flex; align-items:center; justify-content:center;
    background:#000; color:var(--text-dim); font-size:26px; overflow:hidden;
  }
  .gal-thumb img {
    width:100%; height:100%; object-fit:cover; display:block;
    animation:gal-thumb-in .25s ease-out both;
  }
  @keyframes gal-thumb-in {
    from { opacity:0; transform:scale(.96); }
    to   { opacity:1; transform:none; }
  }
  @media (prefers-reduced-motion: reduce) {
    .gal-thumb img { animation:none; }
  }
  .gal-meta { padding:8px 10px; }
  .gal-title { font-size:12px; font-weight:700; color:var(--text); overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .gal-date { font-size:var(--fs-min); color:var(--text-mute); margin-top:2px; font-family:var(--font-mono); }
  .gal-more {
    position:absolute; top:6px; right:6px; width:26px; height:26px; border-radius:8px; border:none;
    background:rgba(0,0,0,.55); color:#fff; opacity:0; cursor:pointer; display:flex; align-items:center; justify-content:center;
    transition:opacity .15s, background .15s; font-size:13px;
  }
  .gal-card:hover .gal-more { opacity:1; }
  .gal-more:hover { background:rgba(0,0,0,.8); }
</style>
