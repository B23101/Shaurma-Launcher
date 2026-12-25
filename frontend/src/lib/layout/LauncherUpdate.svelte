<script lang="ts">
  import { marked } from 'marked'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { formatBytes } from '../ui/format'
  import { sanitizeHtml } from '../ui/sanitizeHtml'
  import { errText } from '../friends/shareStore.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import type { LauncherUpdateView } from '../types'

  let view = $state<LauncherUpdateView | null>(null)
  let open = $state(false)
  let restarting = $state(false)
  let notes = $state<string | null>(null)
  let notesOf = ''
  let toasted = ''

  function apply(v: LauncherUpdateView) {
    view = v
    if (v.state === 'ready' && toasted !== v.version) {
      toasted = v.version ?? ''
      toast(t('lupd.readyToast', { v: v.version ?? '' }), 'success', 12000, { label: t('lupd.btn.ready'), onClick: () => void show() })
    }
  }
  $effect(() => {
    App.GetLauncherUpdate().then((v) => {
      if (!v) return
      apply(v)
      if (v.updatedFrom) toast(t('lupd.updated', { v: v.current }), 'success', 10000, { label: t('lupd.notes'), onClick: () => App.OpenExternal(`https://github.com/B23101/Shaurma-Launcher/releases/tag/v${v.current}`) })
    }).catch(() => {})
    return on('launcher:update', apply)
  })

  async function show() {
    open = true
    const v = view?.version ?? ''
    if (!v || notesOf === v) return
    notesOf = v
    notes = null
    try { notes = sanitizeHtml(marked.parse(await App.GetLauncherNotes(v)) as string) } catch { notes = ''; notesOf = '' }
  }

  async function restart() {
    if (restarting) return
    restarting = true
    try { await App.UpdateNow() } catch (e) { restarting = false; toast(errText(e), 'error', 8000) }
  }
  const download = () => App.DownloadLauncherUpdate().catch((e) => toast(errText(e), 'error', 8000))
  // Завантаження зірвалось — качаємо знову; файли вже є, а не вдалося встановлення — пробуємо поставити.
  const retry = () => App.DownloadLauncherUpdate().catch(restart)
</script>

{#if view?.state}
  <button class="lu-btn {view.state}" onclick={show} aria-label={t('lupd.title')}>
    {#if view.state === 'downloading'}
      <i class="ti ti-download"></i> {view.percent}%
      <span class="lu-bar" style="width:{view.percent}%"></span>
    {:else}
      <i class="ti {view.state === 'failed' ? 'ti-alert-triangle' : 'ti-arrow-big-up-lines'}"></i> {t('lupd.btn.' + view.state)}
    {/if}
  </button>
{/if}

{#if open && view?.state}
  <UiModal open title={view.state === 'failed' ? t('lupd.failed', { v: view.version ?? '' }) : t('lupd.available', { v: view.version ?? '' })}
           icon="ti-arrow-big-up-lines" size="lg" locked={restarting} onclose={() => (open = false)}>
    <div class="lu-ver"><span>{view.current}</span><i class="ti ti-arrow-right"></i><b>{view.version}</b></div>
    {#if view.state === 'downloading'}
      <div class="lu-track" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={view.percent}><span style="width:{view.percent}%"></span></div>
      <p class="lu-note">{t('lupd.downloading')} · {formatBytes((view.size ?? 0) * view.percent / 100)} / {formatBytes(view.size ?? 0)}</p>
    {:else if view.state === 'failed'}
      <p class="lu-err">{view.error}</p>
    {:else}
      <p class="lu-note">{view.state === 'ready' ? t('lupd.ready') : t('lupd.size', { size: formatBytes(view.size ?? 0) })}</p>
    {/if}
    <h4>{t('lupd.notes')}</h4>
    <div class="lu-notes">
      {#if notes === null}<i class="ti ti-loader-2 spin"></i>{:else if notes}{@html notes}{:else}{t('lupd.noNotes')}{/if}
    </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => (open = false)} disabled={restarting}>{t('lupd.later')}</button>
      {#if view?.state === 'available'}
        <button class="btn btn-primary" onclick={download}><i class="ti ti-download"></i> {t('lupd.download')}</button>
      {:else if view?.state === 'failed'}
        <button class="btn btn-primary" onclick={retry} disabled={restarting}><i class="ti ti-refresh"></i> {t('lupd.retry')}</button>
      {:else}
        <button class="btn btn-primary" onclick={restart} disabled={restarting || view?.state !== 'ready'}>
          <i class="ti {restarting ? 'ti-loader-2 spin' : 'ti-rotate-clockwise'}"></i> {t('lupd.restart')}
        </button>
      {/if}
    {/snippet}
  </UiModal>
{/if}

<style>
  .lu-btn { position: relative; overflow: hidden; display: flex; align-items: center; gap: 7px; height: 40px; padding: 0 13px; flex: none;
    border: 1px solid var(--border); border-radius: 12px; background: var(--hover); color: var(--text); font: 700 12.5px var(--font-ui);
    cursor: pointer; --wails-draggable: no-drag; }
  .lu-btn:hover { border-color: var(--orange); }
  .lu-btn.ready { background: var(--orange); border-color: transparent; color: var(--accent-ink); }
  .lu-btn.failed { color: var(--red); }
  .lu-bar { position: absolute; left: 0; bottom: 0; height: 3px; background: var(--orange); transition: width .3s; }
  .lu-ver { display: flex; align-items: center; gap: 10px; font-size: 15px; color: var(--text-mute); }
  .lu-ver b { color: var(--orange); }
  .lu-track { height: 8px; margin-top: 14px; border-radius: 8px; background: var(--hover); overflow: hidden; }
  .lu-track span { display: block; height: 100%; background: var(--orange); transition: width .3s; }
  .lu-note { margin: 10px 0 0; font-size: 13px; color: var(--text-mute); }
  .lu-err { margin: 10px 0 0; font-size: 13px; color: var(--red); overflow-wrap: anywhere; }
  h4 { margin: 18px 0 8px; font-size: 13.5px; }
  .lu-notes { max-height: 300px; overflow: auto; padding: 4px 14px; border: 1px solid var(--border); border-radius: 12px; font-size: 13.5px; line-height: 1.55; }
  .lu-notes :global(h3) { margin: 12px 0 6px; font-size: 13.5px; }
  .lu-notes :global(ul) { margin: 0 0 10px; padding-left: 18px; }
</style>
