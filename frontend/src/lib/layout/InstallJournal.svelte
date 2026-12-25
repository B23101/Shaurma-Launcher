<script lang="ts">
  import { slide } from 'svelte/transition'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { errText } from '../friends/shareStore.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import type { InstallJob } from '../types'
  import '../settings/settings.css'

  let { limit = 0 }: { limit?: number } = $props()

  let jobs = $state<InstallJob[]>([])
  let openId = $state('')
  let busy = $state('')

  const load = () => App.ListInstalls().then((l) => (jobs = l ?? [])).catch(() => {})
  $effect(() => {
    void load()
    return on('installs:changed', load)
  })
  const shown = $derived(limit > 0 ? jobs.slice(0, limit) : jobs)

  const ICONS: Record<string, string> = {
    pack: 'ti-package', update: 'ti-refresh', minecraft: 'ti-cube', migrate: 'ti-transfer-in', server: 'ti-server-bolt',
  }
  const TAG: Record<string, string> = { running: 'on', paused: 'warn', done: 'ok', failed: 'bad', interrupted: 'warn', cancelled: '' }
  const label = (prefix: string, name: string) => {
    const k = `ij.${prefix}.${name}`
    const v = t(k)
    return v === k ? name : v
  }
  const time = (ms: number) => new Date(ms).toLocaleString([], { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })
  function took(from: number, to?: number): string {
    if (!to || to < from) return ''
    const s = Math.round((to - from) / 1000)
    return s < 60 ? `${s} ${t('share.unit.s')}` : `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
  }

  async function act(id: string, run: () => Promise<void>) {
    if (busy) return
    busy = id
    try { await run() } catch (e) { toast(errText(e), 'error', 8000) } finally { busy = '' }
  }
  const retry = (j: InstallJob) => act(j.id, () => App.RetryInstall(j.id))
  const copy = (j: InstallJob) => act(j.id, async () => {
    await App.CopyToClipboard(await App.GetInstallReport(j.id))
    toast(t('ij.reportCopied'), 'success')
  })
  const upload = (j: InstallJob) => act(j.id, async () => {
    App.OpenExternal(await App.UploadConsoleLog(await App.GetInstallReport(j.id)))
  })
</script>

{#if shown.length === 0}
  <div class="st-empty">{t('ij.empty')}</div>
{:else}
  <ul class="ij">
    {#each shown as j (j.id)}
      {@const opened = openId === j.id}
      <li class="ij-item" class:open={opened}>
        <button class="ij-head" aria-expanded={opened} onclick={() => (openId = opened ? '' : j.id)}>
          <i class="ti {ICONS[j.kind] ?? 'ti-download'} ij-ic" aria-hidden="true"></i>
          <span class="ij-tx">
            <span class="ij-name">{j.title || j.target}</span>
            <span class="ij-sub">{label('kind', j.kind)} · {time(j.startedAt)}</span>
          </span>
          <span class="st-tag {TAG[j.state]}">{j.state === 'running' && j.percent >= 0 ? `${j.percent}%` : label('state', j.state)}</span>
          <i class="ti ti-chevron-down ij-chev" aria-hidden="true"></i>
        </button>
        {#if opened}
          <div class="ij-body" transition:slide={{ duration: 160 }}>
            {#if j.error}<p class="ij-err">{j.error}</p>{/if}
            {#if j.rolledBack}<p class="ij-ok"><i class="ti ti-arrow-back-up"></i> {t('ij.rolledBack')}</p>{/if}
            <ol class="ij-stages">
              {#each j.stages as s, i (s.at + s.name)}
                {@const last = i === j.stages.length - 1}
                <li class:bad={last && (j.state === 'failed' || j.state === 'interrupted')} class:now={last && j.state === 'running'}>
                  <span>{label('stage', s.name)}</span>
                  <span class="ij-took">{took(s.at, last ? j.endedAt : j.stages[i + 1].at)}</span>
                </li>
              {/each}
            </ol>
            {#if j.file && j.state !== 'done'}<p class="ij-file">{t('ij.lastFile')}: {j.file}</p>{/if}
            <div class="ij-acts">
              {#if j.canRetry}
                <button class="btn btn-primary btn-sm" disabled={!!busy} onclick={() => retry(j)}><i class="ti {busy === j.id ? 'ti-loader-2 spin' : 'ti-refresh'}"></i> {t('ij.retry')}</button>
              {/if}
              <button class="btn btn-ghost btn-sm" disabled={!!busy} onclick={() => copy(j)}><i class="ti ti-copy"></i> {t('ij.report')}</button>
              <button class="st-iconbtn" disabled={!!busy} aria-label={t('ij.upload')} use:launcherTip={t('ij.upload')} onclick={() => upload(j)}><i class="ti ti-share"></i></button>
            </div>
          </div>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .ij { list-style: none; margin: 0; padding: 0; }
  .ij-item + .ij-item { border-top: 1px solid var(--border); }
  .ij-head { display: flex; align-items: center; gap: 12px; width: 100%; padding: 11px 16px; background: none; border: 0; color: var(--text);
    font: inherit; text-align: left; cursor: pointer; }
  .ij-head:hover { background: var(--hover); }
  .ij-head:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; }
  .ij-ic { font-size: 18px; color: var(--text-mute); }
  .ij-tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .ij-name { font-weight: 600; font-size: 13.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ij-sub { font-size: 12px; color: var(--text-mute); }
  .ij-chev { color: var(--text-mute); transition: transform .16s; }
  .ij-item.open .ij-chev { transform: rotate(180deg); }
  .ij-body { padding: 0 16px 14px 46px; display: flex; flex-direction: column; gap: 10px; font-size: 13px; }
  .ij-body p { margin: 0; overflow-wrap: anywhere; }
  .ij-err { color: var(--red); }
  .ij-ok { color: var(--green); }
  .ij-file { color: var(--text-mute); font-size: 12px; }
  .ij-stages { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
  .ij-stages li { display: flex; align-items: center; gap: 9px; }
  .ij-stages li::before { content: ''; width: 7px; height: 7px; border-radius: 50%; background: var(--green); flex: none; }
  .ij-stages li.bad::before { background: var(--red); }
  .ij-stages li.now::before { background: var(--orange); }
  .ij-took { margin-left: auto; color: var(--text-mute); font-variant-numeric: tabular-nums; }
  .ij-acts { display: flex; align-items: center; gap: 8px; }
</style>
