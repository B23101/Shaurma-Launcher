<script lang="ts">
  import '../../launch/consoleWindow.css'
  import { tip as launcherTip } from '../../friends/tooltip'

  import { App } from '../../wails'
  import { toast } from '../../ui/toast.svelte'
  import { t } from '../../i18n.svelte'
  import PagedConsole from '../../launch/PagedConsole.svelte'
  import type { ConsolePage } from '../../launch/consolePage'
  import { saveLogText, shareLogText } from '../../launch/consoleExport'
  import CrashHelper from '../../launch/CrashHelper.svelte'
  import ConsoleView from '../components/ConsoleView.svelte'
  import ConsoleInput from '../components/ConsoleInput.svelte'
  import { useServerConsole } from '../hooks/useServerConsole.svelte'
  import { onDestroy, untrack } from 'svelte'
  import { remote, remoteOpenConsole, remoteCloseConsole, remoteSend } from '../remoteServers.svelte'
  import type { AIDiagnosis, AIFixResult, RemoteServer } from '../../types'
  import type { LogLine } from '../components/ConsoleView.svelte'

  let {
    serverId = '',
    serverColor = 'var(--orange)',
    standalone = false,
    remoteServer = null,
  }: {
    serverId?: string
    serverColor?: string
    standalone?: boolean
    remoteServer?: RemoteServer | null
  } = $props()

  const isRemote = !!untrack(() => remoteServer)
  const console_ = isRemote ? null : useServerConsole(() => serverId)

  const remoteMine = $derived(!!remoteServer && remote.consoleFor?.ownerId === remoteServer.ownerId && remote.consoleFor?.id === remoteServer.id)
  let remoteCleared = $state(0)
  const remoteLines = $derived<LogLine[]>(remoteMine
    ? remote.lines.slice(remoteCleared).map(l => ({ id: l.i, time: l.t, level: l.l, text: l.x }))
    : [])
  $effect(() => {
    if (!isRemote) return
    const r = remoteServer
    if (r?.ownerOnline && r.canConsole) untrack(() => { if (!remoteMine) void remoteOpenConsole(r) })
    else untrack(() => { if (remoteMine) void remoteCloseConsole() })
  })
  onDestroy(() => { if (isRemote) void remoteCloseConsole() })

  let pageStats = $state({ count: 0, errors: 0, warnings: 0, lastId: 0 })
  let clearedAfter = $state(0)
  let consoleSettings = $state({ consoleWrap: false, consoleFontSize: 12, consoleInfoColor: '#8fd3ff', consoleWarnColor: '#ffd166', consoleErrorColor: '#ff6b6b', consoleAI: true })
  $effect(() => { App.GetSettings().then(s => { consoleSettings = s }).catch(() => {}) })
  const loadPage = (offset: number, limit: number, level: string, query: string, after: number) =>
    App.GetServerConsolePage(serverId, offset, limit, level, query, after)
  const status = $derived(isRemote ? (remoteServer?.state || 'stopped') : console_!.status)
  const installProgress = $derived(console_?.installProgress ?? null)
  const canSend = $derived(!isRemote || (!!remoteServer?.canExec && !remote.ended))
  function clearLines() {
    if (isRemote) remoteCleared = remote.lines.length
    else clearedAfter = pageStats.lastId
  }

  let filter = $state<'all' | 'info' | 'warn' | 'error'>('all')
  let search = $state('')
  let command = $state('')
  let aiState = $state<'idle' | 'thinking' | 'done' | 'basic'>('idle')
  let aiDiag = $state<AIDiagnosis | null>(null)
  let aiBusy = $state(false)
  let aiCollapsed = $state(false)
  let aiDismissed = $state(false)
  let aiActionState = $state<'idle' | 'working' | 'done' | 'failed'>('idle')
  let aiActionResult = $state<AIFixResult | null>(null)
  let ramGb = $state(4)

  const installing = $derived(status === 'installing')
  const running = $derived(status === 'running')
  const errorCount = $derived(isRemote ? remoteLines.filter(l => l.level === 'error').length : pageStats.errors)
  const warnCount = $derived(isRemote ? remoteLines.filter(l => l.level === 'warn').length : pageStats.warnings)


  let starting = false
  async function startServer() {
    if (starting || running || installing) return
    starting = true
    try { await App.StartServer(serverId) }
    catch (e) { toast(String(e), 'error') }
    finally { starting = false }
  }
  async function stopServer() {
    try { await App.StopServer(serverId, true) }
    catch (e) { toast(String(e), 'error') }
  }
  async function killServer() {
    try { await App.StopServer(serverId, false) }
    catch (e) { toast(String(e), 'error') }
  }

  // Кнопка «у вікні» відкриває консоль цього сервера в окремому вікні або повертає її назад.
  function toggleWindow() {
    App.ToggleServerConsoleWindow(serverId).catch((e: any) => toast(String(e), 'error'))
  }

  function sendCmd(cmd: string) {
    if (!running || !canSend) return
    if (isRemote) { void remoteSend(cmd); return }
    App.SendServerCommand(serverId, cmd).catch(e => toast(String(e), 'error'))
  }

  async function analyzeCrash() {
    if (aiBusy) return
    const id = serverId
    aiBusy = true
    aiDismissed = false; aiCollapsed = false
    aiState = 'thinking'; aiDiag = null
    aiActionState = 'idle'; aiActionResult = null
    try {
      const d = await App.DiagnoseServerCrash(id)
      if (id !== serverId) return
      aiDiag = d
      aiState = d.aiResult ? 'done' : 'basic'
      if (d.currentRamMb) ramGb = Math.max(1, Math.round(d.currentRamMb / 1024))
    } catch (e: any) { aiState = 'idle'; toast(String(e), 'error') }
    finally { aiBusy = false }
  }

  async function applyAction() {
    const action = aiDiag?.aiResult?.recommendedAction
    if (!action || aiBusy) return
    aiBusy = true
    aiActionState = 'working'; aiActionResult = null
    try {
      const res = await App.ApplyServerAIFix(serverId, action.type === 'increase_ram' ? { ...action, suggestedRamMb: ramGb * 1024 } : action)
      aiActionResult = res
      aiActionState = res.success ? 'done' : 'failed'
    } catch (e: any) { aiActionState = 'failed'; toast(String(e), 'error') }
    finally { aiBusy = false }
  }

  function copyImportant() {
    App.CopyToClipboard(aiDiag?.aiResult?.copyText || '').then(() => toast(t('console.copied'), 'success', 1600)).catch(() => {})
  }

  // Діагноз стосується збою, який уже стався: новий запуск його прибирає.
  $effect(() => {
    void serverId
    if (status !== 'starting' && status !== 'running') return
    untrack(() => { aiState = 'idle'; aiDiag = null; aiDismissed = false; aiActionState = 'idle'; aiActionResult = null })
  })

  // Текст для копіювання, файлу й mclo.gs: рядки з урахуванням очищення, фільтра та пошуку.
  async function logText(): Promise<string> {
    const all = isRemote ? remoteLines : (await App.GetServerConsoleSnapshot(serverId)).filter(l => l.id > clearedAfter)
    const q = search.toLowerCase()
    return all
      .filter(l => (filter === 'all' || l.level === filter) && (!q || l.text.toLowerCase().includes(q)))
      .map(l => `[${l.time}] [${l.level.toUpperCase()}] ${l.text}`)
      .join('\n')
  }

  async function copyAll() {
    try {
      await App.CopyToClipboard(await logText())
      toast(t('servers.console.copied'), 'success')
    } catch (e) {
      toast(t('error.withMessage', { message: String(e) }), 'error')
    }
  }

  // Очищення буфера перегляду — та сама дія, що «Кошик» у консолі збірок.
  function clearLog() {
    clearLines()
    filter = 'all'
    search = ''
  }

  const emptyText = $derived(installing ? t('servers.console.installing') : running ? t('servers.console.waiting') : t('servers.console.empty'))
</script>

<div class="sct" class:standalone style="--pcol:{serverColor}">
  <div class="cw-tools">
    <div class="cw-seg" role="tablist">
      <button class="cw-chip" class:active={filter === 'all'} onclick={() => filter = 'all'}>{t('servers.console.all')} <small>{isRemote ? remoteLines.length : pageStats.count}</small></button>
      <button class="cw-chip" class:active={filter === 'info'} onclick={() => filter = 'info'}>{t('console.filter.info')}</button>
      <button class="cw-chip warn" class:active={filter === 'warn'} onclick={() => filter = 'warn'}>{t('console.filter.warn')} <small>{warnCount}</small></button>
      <button class="cw-chip err" class:active={filter === 'error'} onclick={() => filter = 'error'}>{t('console.filter.error')} <small>{errorCount}</small></button>
    </div>
    <div class="cw-search">
      <i class="ti ti-search"></i>
      <input placeholder={t('servers.console.search')} aria-label={t('servers.console.search')} bind:value={search} />
      {#if search}<button type="button" onclick={() => (search = '')} aria-label={t('browser.clearSearch')}><i class="ti ti-x"></i></button>{/if}
    </div>
    <div class="cw-right">
      {#if standalone}
        {#if running}
          <button class="btn btn-ghost btn-sm" onclick={stopServer}><i class="ti ti-player-stop"></i> {t('servers.console.stop')}</button>
        {:else if !installing}
          <button class="btn btn-primary btn-sm" onclick={startServer}><i class="ti ti-player-play"></i> {t('servers.console.start')}</button>
        {/if}
        {#if running || installing || status === 'starting'}
          <button class="btn btn-ghost btn-sm sct-danger" onclick={killServer} use:launcherTip={t('servers.console.kill')}><i class="ti ti-x"></i> {t('servers.console.killShort')}</button>
        {/if}
      {:else if isRemote}
        {#if remote.secure === true}
          <span class="st-tag ok" use:launcherTip={t('servers.remote.encryptedTip')}><i class="ti ti-lock"></i> {t('servers.remote.encrypted')}</span>
        {:else if remote.secure === false}
          <span class="st-tag" use:launcherTip={t('servers.remote.viaVpsTip')}><i class="ti ti-lock-open"></i> {t('servers.remote.viaVps')}</span>
        {/if}
        {#if remote.ended && remoteServer}
          <button class="btn btn-ghost btn-sm" onclick={() => remoteServer && remoteOpenConsole(remoteServer)} use:launcherTip={t('servers.remote.reconnect')} aria-label={t('servers.remote.reconnect')}><i class="ti ti-refresh"></i></button>
        {/if}
      {:else}
        <button class="btn btn-ghost btn-sm" onclick={toggleWindow} use:launcherTip={t('servers.console.separateWindow')} aria-label={t('servers.console.separateWindow')}>
          <i class="ti ti-arrows-maximize"></i>
        </button>
      {/if}
      <div class="tool-cluster"><button onclick={copyAll} use:launcherTip={t('servers.console.copyLogs')} aria-label={t('servers.console.copyLogs')}><i class="ti ti-copy"></i></button>
      <button onclick={() => saveLogText(logText)} use:launcherTip={t('console.saveLog')} aria-label={t('console.saveLog')}><i class="ti ti-download"></i></button>
      <button onclick={() => shareLogText(logText)} use:launcherTip={t('console.shareLog')} aria-label={t('console.shareLog')}><i class="ti ti-cloud-upload"></i></button>
      <button onclick={clearLog} use:launcherTip={t('servers.console.clearView')} aria-label={t('servers.console.clearView')}><i class="ti ti-trash"></i></button></div>
    </div>
  </div>

  {#if installing && installProgress}
    <div class="sct-install">
      <div class="sct-install-head">
        <i class="ti ti-server" style="color:var(--pcol, var(--orange))"></i>
        <span class="sct-install-stage">{installProgress.stage === 'java' ? 'Java' : t('servers.metrics.core')}</span>
        <span class="sct-install-msg">{installProgress.message}</span>
        {#if installProgress.percent >= 0}<span class="sct-install-pct">{installProgress.percent}%</span>{/if}
      </div>
      <div class="sct-install-bar">
        {#if installProgress.percent >= 0}
          <div class="sct-install-fill" style="width:{installProgress.percent}%"></div>
        {:else}
          <div class="sct-install-fill sct-install-indet"></div>
        {/if}
      </div>
    </div>
  {/if}

  {#if isRemote}
  <ConsoleView
    lines={remoteLines}
    {filter}
    {search}
    emptyIcon={running ? 'ti-terminal' : 'ti-server-off'}
    {emptyText}
  />
  {:else}
    <PagedConsole load={loadPage} {filter} {search} after={clearedAfter}
      wrap={consoleSettings.consoleWrap} fontSize={consoleSettings.consoleFontSize}
      colorInfo={consoleSettings.consoleInfoColor} colorWarn={consoleSettings.consoleWarnColor} colorError={consoleSettings.consoleErrorColor}
      onStats={(p: ConsolePage) => { pageStats = { count: p.count, errors: p.errors, warnings: p.warnings, lastId: p.lastId } }} />
  {/if}

  {#if !isRemote && !aiDismissed && (status === 'crashed' || aiState !== 'idle')}
    <CrashHelper phase={aiState} diag={aiDiag} busy={aiBusy} actionState={aiActionState} actionResult={aiActionResult}
      aiEnabled={consoleSettings.consoleAI} canAnalyze={!!serverId} bind:collapsed={aiCollapsed} bind:ramGb
      onanalyze={analyzeCrash} onapply={applyAction} onrelaunch={startServer} oncopy={copyImportant}
      ondismiss={() => { aiState = 'idle'; aiDismissed = true }} />
  {/if}

  <ConsoleInput
    serverId={isRemote ? '' : serverId}
    bind:value={command}
    disabled={!running || !canSend}
    placeholder={isRemote && !remoteServer?.canExec ? t('servers.remote.readOnly')
      : running ? t('servers.console.commandPlaceholder') : t('servers.console.empty')}
    onsubmit={sendCmd}
  />
</div>

<style>
  .sct {
    display: flex; flex-direction: column; height: 100%; width: 100%;
    min-width: 0; min-height: 0;
    background: var(--bg-panel); border-radius: 14px; overflow: hidden;
    border: 1px solid var(--border);
  }
  .sct.standalone { border: none; border-radius: 0; background: var(--bg-app); }
  .sct-danger { color: var(--red) !important; border-color: rgba(239, 68, 68, .3) !important; }
  .sct-danger:hover { background: rgba(239, 68, 68, .1) !important; }

  .sct-install {
    padding: 10px 14px; border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--pcol, var(--orange)) 5%, var(--bg-panel));
  }
  .sct-install-head { display: flex; align-items: center; gap: 6px; margin-bottom: 6px; }
  .sct-install-head i { font-size: 14px; }
  .sct-install-stage { font: 700 11px/1 var(--font-ui); color: var(--pcol, var(--orange)); padding: 2px 6px; border-radius: 4px; background: color-mix(in srgb, var(--pcol, var(--orange)) 12%, transparent); }
  .sct-install-msg { font: 500 11px/1 var(--font-ui); color: var(--text); flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sct-install-pct { font: 600 var(--fs-min) var(--font-mono); color: var(--pcol, var(--orange)); }
  .sct-install-bar { width: 100%; height: 4px; border-radius: 2px; background: var(--hover); overflow: hidden; }
  .sct-install-fill { height: 100%; border-radius: 2px; background: var(--pcol, var(--orange)); transition: width .3s ease; }
  .sct-install-fill.sct-install-indet { width: 40%; animation: sct-install-slide 1.8s ease-in-out infinite; }
  @keyframes sct-install-slide { 0% { transform: translateX(-100%); } 100% { transform: translateX(350%); } }
</style>
