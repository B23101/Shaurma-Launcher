<script lang="ts">
  import CrashHelper from './CrashHelper.svelte'
  import { downloadStageLabel } from './launchStages'
  import { highlightMatch, levelLabel } from './consoleText'
  import { escapeHtml } from '../ui/html'
  import { tip as launcherTip } from '../friends/tooltip'

  import './consoleWindow.css'
  import WindowButtons from '../ui/WindowButtons.svelte'
  import PagedConsole from './PagedConsole.svelte'
  import type { ConsolePage } from './consolePage'
  import { onMount, onDestroy } from 'svelte'
  import { t, setLanguage } from '../i18n.svelte'
  import RichT from '../ui/RichT.svelte'
  import { tp } from '../settings/nav'
  import { syncAppearance, loadConsoleFonts, consoleFontValues, consoleFontStack as consoleFontStackShared, fontFamilyFromPath, registerBundledFonts } from '../ui/theme.svelte'
  import { App, on, Window, Application } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import Toasts from '../ui/Toasts.svelte'
  import ConfirmModal from '../ui/ConfirmModal.svelte'
  import { packAsset } from '../packs/packAssets.svelte'
  import steveHead from '../../assets/images/steve-head.png'
  import type {
    Settings, ConsoleContext, AIDiagnosis, AIFixResult, AIRecommendedAction,
    LaunchProgress, SyncProgress, BuildProgress, ConsoleAIEvent
  } from '../types'

  let { standalone = false, packID = '', packIconUrl = '', packColor = '', packIcon = '' }: { standalone?: boolean; packID?: string; packIconUrl?: string; packColor?: string; packIcon?: string } = $props()

  let settings = $state<Settings>({
    language: 'uk', accent: 'orange', accentCustom: '#ff8a00', theme: 'dark', font: 'inter', fontPath: '',
    animationsEnabled: true,
    sidebarWidth: 220, sidebarScale: 1, sidebarOnlyPinned: false,
    themeCustomBg: '#0f0f0f', themeCustomCard: '#161616', themeCustomText: '#ffffff',
    autoUpdate: true, updateChannel: 'stable',
    startupMode: 'window', closeAction: 'quit', minimizeAction: 'taskbar', gameLaunchAction: 'keep', gameLaunchDelaySec: 0, gameExitAction: 'restore', restoreOnCrash: true,
    showConsole: false, saveLogs: true,
    instanceDir: '', javaPath: '', maxRAM: 4096, javaArgs: '', activeAccountId: '',    consoleMaxLines: 10000, consoleInfoColor: '#8fd3ff', consoleWarnColor: '#ffd166', consoleErrorColor: '#ff6b6b', consoleWrap: false, consoleFontSize: 12, consoleFontFamily: 'mono',
    consoleFontMode: 'all', consoleInfoFont: 'mono', consoleWarnFont: 'mono', consoleErrorFont: 'mono', consoleFontPath: '',
    consoleAI: false, consoleAIKey: '', showConsoleOnLaunch: false, showConsoleOnCrash: true, showConsoleOnClose: false, disableAutoRepair: false,
    maxConcurrentDownloads: 10, maxRetries: 6, httpTimeoutSec: 60,
    preLaunchCommand: '', wrapperCommand: '', postExitCommand: '', envVars: '',
    fullscreen: false, windowWidth: 854, windowHeight: 480, confirmOnStop: false,
    showRamWarnings: true,
    showServerWarnings: true,
    serverWarnIgnoreRam: false, serverWarnIgnoreJava: false, serverWarnIgnoreDisk: false, serverWarnIgnoreCrash: false,
    showGameTime: false, recordGameTime: true, showTotalGameTime: false, gameTimeInHours: false,
    showSessionTime: true, showGameTimeOnPage: true,
    tempModsDeleteByDefault: false,
    discordRpcEnabled: true, discordRPCDetails: '{pack}', discordRPCState: '{list}',
    cleanupAfterPackDelete: false
  })

  let pageStats = $state({ count: 0, errors: 0 })
  let consoleRevision = $state(0)
  const loadPage = (offset: number, limit: number, level: string, query: string, after: number) =>
    App.GetConsolePage(packID || '', offset, limit, level, query, after)
  let ctx = $state<ConsoleContext>({ instanceId: '', name: '', mcVersion: '', loader: '', running: false, ramMb: 4096 })
  const glIcon = $derived(packAsset(ctx.iconUrl || packIconUrl))
  const glIconFallback = $derived(ctx.icon || packIcon || 'ti-puzzle')
  const glColor = $derived(ctx.color || packColor || 'var(--orange)')
  let gameRunning = $state(false)
  let gameCrashed = $state(false)
  let lastExitCode = $state(0)
  let launchProgress = $state<LaunchProgress | null>(null)
  let filter = $state<'all' | 'info' | 'warn' | 'error'>('all')
  let search = $state('')
  let loaded = $state(false)

  let aiState = $state<'idle' | 'thinking' | 'done' | 'basic'>('idle')
  let aiDiag = $state<AIDiagnosis | null>(null)
  let aiCollapsed = $state(false)
  let consoleTab = $state<'console' | 'crashfile'>('console')
  let aiDismissed = $state(false)
  let aiBusy = $state(false)
  let aiActionState = $state<'idle' | 'working' | 'done' | 'failed'>('idle')
  let aiActionResult = $state<AIFixResult | null>(null)
  let ramValue = $state(8)

  let accHeads = $state<Record<string, string>>({})
  $effect(() => {
    const accs = ctx.accounts || []
    if (!accs.length) return
    let cancelled = false
    ;(async () => {
      const next: Record<string, string> = {}
      await Promise.all(accs.map(async (acc) => {
        try {
          const url = await App.GetAccountHead(acc.uuid || '', acc.accountName, !!acc.licensed)
          if (acc.accountId && url) next[acc.accountId] = url
        } catch { }
      }))
      if (!cancelled) accHeads = next
    })()
    return () => { cancelled = true }
  })
  function headForAcc(accId?: string): string {
    return (accId && accHeads[accId]) || steveHead
  }

  const consoleFontSize = $derived(Math.max(9, Math.min(24, settings.consoleFontSize || 12)))
  const LINE_H = $derived(consoleFontSize + 10)
  const consoleFontStack = $derived(consoleFontStackShared(settings.consoleFontFamily || 'mono'))

  // Шрифт рядка: у режимі 'perType' (налаштування → Консоль → «Окремо для кожного типу») INFO/WARN/ERROR рендеряться різними шрифтами.
  function lineFont(lvl: string): string {
    if (lvl === 'banner') return "ui-monospace, 'JetBrains Mono', 'Cascadia Mono', Consolas, Menlo, 'DejaVu Sans Mono', monospace"
    const f = settings.consoleFontMode === 'perType'
      ? (lvl === 'error' ? settings.consoleErrorFont : lvl === 'warn' ? settings.consoleWarnFont : settings.consoleInfoFont) || 'mono'
      : settings.consoleFontFamily || 'mono'
    return consoleFontStackShared(f)
  }
  let unsubs: (() => void)[] = []
  let disposed = false

  // Перечит знімка буфера + контексту (після фокусу на збірку або перемикання акаунта в консолі).
  async function reloadConsole(targetID?: string) {
    aiActionState = 'idle'
    aiActionResult = null
    accMenuOpen = false
    try {
      consoleRevision++
      const prevId = ctx.instanceId
      const c = await App.GetConsoleContext(targetID ?? '')
      ctx = c
      gameRunning = c.running
      gameCrashed = !!c.crashed
      lastExitCode = c.lastExitCode || 0
      if (c.diagnosis) {
        aiDiag = c.diagnosis
        aiState = diagState(c.diagnosis)
        aiDismissed = false
      } else if (targetID && prevId !== targetID) {
        aiState = 'idle'
        aiDiag = null
        aiDismissed = false
      }
      if (c.running) ramValue = Math.max(1, Math.round(c.ramMb / 1024))
      launchProgress = c.launching
        ? { instanceId: c.instanceId, stage: (c.launchStage || 'checking') as LaunchProgress['stage'], message: c.launchMessage, percent: c.launchPercent, done: false }
        : null
    } catch { }
  }

  const consoleAction = $derived.by((): 'download' | 'update' | 'play' | 'syncing' | 'launching' | 'disabled' => {
    if (!ctx.instanceId) return 'disabled'
    if (standalone && !packID && !ctx.active && !gameRunning) return 'disabled'
    if (launchProgress) return 'launching'
    const st = ctx.status
    if (st === 'downloading' || st === 'updating' || (ctx.progress && (st === 'ready' || st === 'needs-update' || st === 'not-installed'))) return 'syncing'
    if (st === 'not-installed') return 'download'
    if (st === 'needs-update') return 'update'
    if (st === 'error') return 'disabled'
    if (!st) return 'disabled'
    return 'play'
  })

  function statusLabel(st?: string): string {
    switch (st) {
      case 'not-installed': return t('console.status.notInstalled')
      case 'needs-update': return t('console.status.needsUpdate')
      case 'ready': return t('console.status.ready')
      case 'downloading': return t('console.status.downloading')
      case 'updating': return t('console.status.updating')
      case 'error': return t('console.status.error')
      case 'running': return t('console.gameRunning')
      default: return t('console.notRunning')
    }
  }

  // Підпис стадії запуску (launch:progress) — короткі, людські.
  function launchStageLabel(stage?: string): string {
    switch (stage) {
      case 'checking': return t('launch.stage.checking')
      case 'worker_update': return t('launch.stage.workerUpdate')
      case 'java': return t('launch.stage.java')
      case 'loader': return t('launch.stage.loader')
      case 'starting': return t('launch.stage.starting')
      default: return t('console.launching')
    }
  }


  let cancellingInstall = $state(false)

  async function cancelLaunchClick() {
    if (cancellingInstall) return
    if (!ctx.instanceId) return
    cancellingInstall = true
    try {
      await App.CancelGameInstall(ctx.instanceId)
    } catch (e) {
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    } finally {
      cancellingInstall = false
    }
  }

  async function cancelSyncClick() {
    const id = ctx.instanceId
    if (!id || cancellingInstall) return
    cancellingInstall = true
    try {
      await App.CancelDownload(id)
    } catch (e) {
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    } finally {
      cancellingInstall = false
    }
  }

  // Головна дія панелі запуску: збірка не встановлена → Завантажити, є оновлення → Оновити, інакше → Запустити.
  async function primaryConsoleAction() {
    const id = ctx.instanceId
    if (!id || consoleAction === 'disabled' || consoleAction === 'syncing' || consoleAction === 'launching') return
    if (consoleAction === 'download' || consoleAction === 'update') {
      try {
        await App.DownloadPack(id)
      } catch (e) {
        toast(t('error.withMessage', { message: errText(e) }), 'error')
      }
      return
    }
    await launchGame()
  }

  // Перемикач консолі: лог іншого акаунта для цієї самої збірки.
  async function switchConsoleAccount(accountID: string) {
    if (!ctx.instanceId) return
    accMenuOpen = false
    try {
      await App.SwitchConsoleAccount(accountID, ctx.instanceId)
      await reloadConsole(ctx.instanceId)
    } catch { }
  }

  let accMenuOpen = $state(false)

  onMount(async () => {
    try {
      let s: Awaited<ReturnType<typeof App.GetSettings>> | null
      if (standalone) {
        const r = await syncAppearance()
        if (disposed) { r.off(); return }
        unsubs.push(r.off)
        s = r.settings
      } else {
        s = await App.GetSettings()
      }
      if (disposed) return
      if (!s) throw new Error('no settings')
      settings = s
      setLanguage(s.language)
      registerBundledFonts()
      loadConsoleFonts(consoleFontValues(s), s.consoleFontPath).catch(() => {})
    } catch { }

    if (disposed) return
    await reloadConsole(packID || undefined)
    if (disposed) return
    loaded = true

    unsubs.push(
      on('game:exit', async (code: number) => {
        if (packID) return
        lastExitCode = code
        gameRunning = false
        let wasUserStop = false
        try { wasUserStop = await App.WasLastExitUserStop() } catch { }
        gameCrashed = code !== 0 && !wasUserStop
        launchProgress = null
        const s = settings
        if (gameCrashed && settings.consoleAI) {
          aiDismissed = false
          setTimeout(() => analyzeCrash(), 400)
        }
      }),
      on('build:exit', (e: { buildId: string; accountId: string; code: number; wasUserStop?: boolean }) => {
        if (!packID || e.buildId !== packID) return
        if (ctx.accountId && e.accountId && e.accountId !== ctx.accountId) return
        lastExitCode = e.code
        gameRunning = false
        gameCrashed = e.code !== 0 && !e.wasUserStop
        launchProgress = null
        if (gameCrashed && settings.consoleAI) {
          aiDismissed = false
          setTimeout(() => analyzeCrash(), 400)
        }
      }),
      on('game:started', (packIDArg: string) => {
        if (packID) return
        gameRunning = true
        gameCrashed = false
        launchProgress = null
        aiState = 'idle'
        aiDiag = null
        consoleTab = 'console'
        aiActionState = 'idle'
        aiActionResult = null
        if (packIDArg && packIDArg !== ctx.instanceId) {
          reloadConsole(packIDArg)
        }
      }),
      on('build:started', (e: { buildId: string; accountId: string; accountName: string }) => {
        if (!packID || e.buildId !== packID) return
        if (ctx.accountId && e.accountId && e.accountId !== ctx.accountId) return
        gameRunning = true
        gameCrashed = false
        launchProgress = null
        aiState = 'idle'
        aiDiag = null
        consoleTab = 'console'
        aiActionState = 'idle'
        aiActionResult = null
      }),
      on('launch:progress', (p: LaunchProgress) => {
        if (packID) {
          if (p.instanceId !== packID) return
          if (p.error || p.done) {
            launchProgress = null
            reloadConsole(packID)
          } else {
            launchProgress = p
          }
          return
        }
        if (p.instanceId && p.instanceId !== ctx.instanceId) {
          ctx = { ...ctx, instanceId: p.instanceId }
          reloadConsole(p.instanceId)
          return
        }
        if (!ctx.instanceId || p.instanceId !== ctx.instanceId) return
        if (p.error || p.done) {
          launchProgress = null
          reloadConsole(ctx.instanceId)
        } else {
          launchProgress = p
        }
      }),
      on('sync:progress', (p: SyncProgress) => {
        if (!ctx.instanceId || p.packId !== ctx.instanceId) return
        if (p.mode === 'running' || p.mode === 'paused') {
          const prog: BuildProgress = {
            percent: p.overallPercent,
            bytesDone: p.bytesDownloaded,
            bytesTotal: p.bytesTotal,
            filesDone: p.filesCompleted,
            filesTotal: p.filesTotal,
            currentFile: p.currentFile,
            speedBps: p.speedBps,
            mode: p.mode,
            stage: p.stage,
            noInternet: p.noInternet
          }
          const st = ctx.status === 'not-installed' ? 'downloading' : (ctx.status === 'updating' || ctx.status === 'downloading' ? ctx.status : 'updating')
          ctx = { ...ctx, status: st, progress: prog }
        } else if (p.mode === 'complete' || p.mode === 'cancelled' || p.mode === 'error') {
          reloadConsole(ctx.instanceId)
        }
      }),
      on('builds:changed', (changedID: string) => {
        if (changedID && changedID === ctx.instanceId) reloadConsole(ctx.instanceId)
      }),
      on('console:focus', (focusID: string) => {
        if (packID) {
          if (focusID === packID) reloadConsole(focusID)
        } else {
          reloadConsole(focusID || undefined)
        }
      }),
      on('console:ai', (e: ConsoleAIEvent) => {
        if (packID && e.buildId !== packID) return
        if (!packID && ctx.instanceId && e.buildId && e.buildId !== ctx.instanceId) return
        const d = e.diagnosis
        aiDiag = d
        aiState = diagState(d)
        aiDismissed = false
        aiCollapsed = false
        if (d.currentRamMb) ramValue = Math.max(1, Math.round(d.currentRamMb / 1024))
      }),
      on('console:cleared', (buildId: string) => {
        if (packID && buildId && buildId !== packID) return
        if (!packID && ctx.instanceId && buildId && buildId !== ctx.instanceId) return
        if (buildId === '' && (packID || ctx.instanceId)) return
        consoleRevision++
        aiDiag = null
        aiState = 'idle'
        consoleTab = 'console'
        aiActionState = 'idle'
        aiActionResult = null
        aiDismissed = false
        gameCrashed = false
        lastExitCode = 0
      })
    )

  })

  onDestroy(() => {
    disposed = true
    unsubs.forEach((u) => { try { u?.() } catch { } })
    unsubs = []
  })

  const errorCount = $derived(pageStats.errors)

  function setFilter(f: 'all' | 'info' | 'warn' | 'error') { filter = f }

  $effect(() => {
    if (!accMenuOpen) return
    const close = () => { accMenuOpen = false }
    document.addEventListener('click', close)
    return () => document.removeEventListener('click', close)
  })

  function clearSearch() { search = '' }




  function levelColor(lvl: string): string {
    if (lvl === 'error') return settings.consoleErrorColor || '#ff6b6b'
    if (lvl === 'warn') return settings.consoleWarnColor || '#ffd166'
    if (lvl === 'system') return 'var(--text-dim)'
    if (lvl === 'banner') return 'var(--orange, #ff9f43)'
    return settings.consoleInfoColor || '#8fd3ff'
  }

  // Людський текст з Error/string (для toast-повідомлень — не "[object Object]").
  function errText(e: unknown): string {
    if (e instanceof Error) return e.message
    return String(e)
  }

  // Дії з логом.
  async function logText(): Promise<string> {
    const snapshot = await App.GetConsoleSnapshot(packID || '')
    return snapshot.filter(l => (filter === 'all' || l.level === filter) && (!search || l.text.toLowerCase().includes(search.toLowerCase()))).map((l) => `[${l.time}] [${l.level.toUpperCase()}] ${l.text}`).join('\n')
  }

  let copiedTick = $state(0)
  async function copyLog() {
    try {
      await App.CopyToClipboard(await logText())
      copiedTick = Date.now()
      toast(t('console.copied'), 'success', 1600)
    } catch (e) {
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    }
  }

  async function saveLog() {
    try {
      const path = await App.SaveConsoleLog(await logText())
      if (!path) return
      toast(
        t('console.savedTo', { path }),
        'success',
        5000,
        { label: t('console.openFolder'), onClick: () => App.RevealPath(path).catch(() => {}) },
      )
    } catch (e) {
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    }
  }

  let crashCopiedTick = $state(0)
  async function copyCrashLog() {
    if (!aiDiag?.rawLogText) return
    try {
      await App.CopyToClipboard(aiDiag.rawLogText)
      crashCopiedTick = Date.now()
      toast(t('console.copied'), 'success', 1600)
    } catch (e) {
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    }
  }

  async function saveCrashLog() {
    if (!aiDiag?.rawLogText) return
    try {
      const path = await App.SaveConsoleLog(aiDiag.rawLogText)
      if (!path) return
      toast(
        t('console.savedTo', { path }),
        'success',
        5000,
        { label: t('console.openFolder'), onClick: () => App.RevealPath(path).catch(() => {}) },
      )
    } catch (e) {
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    }
  }

  // Вивантаження на mclo.gs — З попередженням про приватні дані (завжди).
  async function shareLog() {
    const ok = await confirmDialog(
      t('console.shareWarningTitle'),
      t('console.shareWarningText', { service: 'mclo.gs' }),
      { confirmLabel: t('console.shareYes'), cancelLabel: t('cancel'), danger: true }
    )
    if (!ok) return
    try {
      toast(t('console.shareUploading'), 'info', 0)
      const url = await App.UploadConsoleLog(await logText())
      toast(t('console.shareDone'), 'success')
      App.OpenExternal(url)
    } catch (e) {
      toast(t('console.shareError', { message: errText(e) }), 'error')
    }
  }

  function clearLog() {
    aiDiag = null
    aiState = 'idle'
    consoleTab = 'console'
    App.ClearConsoleBuffer(packID || '').then(() => { consoleRevision++ })
  }

  // Запуск/зупинка.
  async function launchGame() {
    const id = ctx.instanceId
    if (!id) { toast(t('console.noInstance'), 'warn'); return }
    try {
      if (ctx.accountId) await App.SetLaunchClickAccount(id, ctx.accountId)
      await App.LaunchInstance(id)
      gameRunning = true
      gameCrashed = false
      aiState = 'idle'
      aiDiag = null
      aiActionState = 'idle'
      aiActionResult = null
    } catch (e) {
      toast(t('launchError', { message: errText(e) }), 'error')
    }
  }

  async function stopGame() {
    if (settings.confirmOnStop) {
      const ok = await confirmDialog(
        t('pack.stopConfirm'),
        tp('pack.stopConfirmHint'),
        { confirmLabel: t('pack.stop'), cancelLabel: t('cancel'), danger: true }
      )
      if (!ok) return
    }
    try {
      await App.StopGame()
      gameRunning = false
    } catch (e) { }
  }

  // AI-аналіз крашу.
  function diagState(d: AIDiagnosis): 'idle' | 'done' | 'basic' {
    if (d.aiResult) return 'done'
    return d.aiEnabled ? 'basic' : 'idle'
  }

  async function analyzeCrash() {
    const id = ctx.instanceId || ''
    if (!id) { toast(t('console.noInstance'), 'warn'); return }
    if (aiBusy) return
    aiBusy = true
    aiState = 'thinking'
    aiDiag = null
    aiActionState = 'idle'
    aiActionResult = null
    try {
      const diag = await App.AnalyzeCrash(id)
      aiDiag = diag
      aiState = diagState(diag)
      aiCollapsed = false
      if (diag.rawLogText) consoleTab = 'crashfile'
      if (diag.currentRamMb) ramValue = Math.max(1, Math.round(diag.currentRamMb / 1024))
    } catch (e) {
      aiState = 'basic'
      aiDiag = null
      toast(t('console.aiError', { message: errText(e) }), 'error')
    } finally {
      aiBusy = false
    }
  }

  // Застосування рекомендованої дії.
  async function applyAction() {
    const id = ctx.instanceId || ''
    const action = aiDiag?.aiResult?.recommendedAction
    if (!id || !action || aiBusy) return
    aiBusy = true
    aiActionState = 'working'
    aiActionResult = null
    try {
      let payload: AIRecommendedAction = action
      if (action.type === 'increase_ram') {
        payload = { ...action, suggestedRamMb: ramValue * 1024 }
      }
      const res = (await App.ApplyAIFix(id, payload)) ?? { success: false, message: '' }
      aiActionResult = res
      aiActionState = res.success ? 'done' : 'failed'
      if (res.success) {
        toast(res.message, 'success', 4000)
        if (action.type === 'increase_ram') {
          gameRunning = true
          gameCrashed = false
        }
      } else {
        toast(res.message, 'error', 5000)
      }
    } catch (e) {
      aiActionState = 'failed'
      toast(t('error.withMessage', { message: errText(e) }), 'error')
    } finally {
      aiBusy = false
    }
  }

  // «Скопіювати важливе» — копіює copyText від ШІ (машинного уривка більше немає).
  async function copyImportant() {
    const text = aiDiag?.aiResult?.copyText || ''
    if (!text) return
    try {
      await App.CopyToClipboard(text)
      copiedTick = Date.now()
      toast(t('console.copied'), 'success', 1600)
    } catch { }
  }

  // Закриття вікна консолі ховає лише це вікно (пакID жорстко прив'язаний до збірки): інші відкриті вікна консолей інших збірок не зачіпаються.
  function winClose() {
    if (standalone) App.HideConsoleWindowFor(packID || '')
  }
</script>

<div class="gc" class:standalone class:wrap={settings.consoleWrap}>

  {#if standalone}
    <Toasts />
    <ConfirmModal />
  {/if}

  <div class={standalone ? 'cw-head' : 'gc-head'} style="--pcol:{glColor}">
    {#if standalone}
      <span class="cw-ic" class:has-img={!!glIcon}>{#if glIcon}<img src={glIcon} alt="" />{:else}<i class="ti {glIconFallback}"></i>{/if}</span>
      <div class="cw-meta">
        <div class="cw-name"><span class="status-dot" class:stopped={!gameRunning} class:crashed={gameCrashed}></span><span>{ctx.name || t('console.noInstance')}</span></div>
        <div class="cw-sub">
          <span><i class="ti ti-terminal-2"></i> {t('console.tab.console')}</span>
          {#if ctx.mcVersion}<span><i class="ti ti-cube"></i> {ctx.mcVersion}{ctx.loader ? ' · ' + ctx.loader : ''}</span>{/if}
          {#if gameRunning}
            <span class="ok">{t('console.gameRunning')}</span>
          {:else if gameCrashed}
            <span class="err">{t('console.gameCrashed', { code: lastExitCode })}</span>
          {/if}
        </div>
      </div>
    {:else}
      <div class="gc-ico"><i class="ti ti-terminal-2"></i></div>
    {/if}

    {#if ctx.instanceId && ctx.accounts && ctx.accounts.length === 1}
      <div class="acc-wrap">
        <span class="acc-sel static">
          <img class="acc-head" src={headForAcc(ctx.accountId)} alt="" />
          <span class="acc-sel-name">{ctx.accountName || ctx.accountId}</span>
        </span>
      </div>
    {:else if ctx.instanceId && ctx.accounts && ctx.accounts.length > 1}
      <div class="acc-wrap">
        <span class="acc-sel" class:open={accMenuOpen} role="button" tabindex="0"
              onclick={(e: any) => { e.stopPropagation(); accMenuOpen = !accMenuOpen }}
              onkeydown={(e: any) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); accMenuOpen = !accMenuOpen } }}>
          <img class="acc-head" src={headForAcc(ctx.accountId)} alt="" />
          <span class="acc-sel-name">{ctx.accountName || ctx.accountId}</span>
          <i class="ti ti-chevron-down"></i>
        </span>
        {#if accMenuOpen}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="acc-menu" onclick={(e: any) => e.stopPropagation()}>
            {#each ctx.accounts as acc (acc.accountId)}
              <button class="acc-item" class:active={acc.accountId === ctx.accountId}
                      onclick={() => switchConsoleAccount(acc.accountId)}>
                <img class="acc-head" src={headForAcc(acc.accountId)} alt="" />
                <span class="acc-dot" class:run={acc.running}></span>
                <span class="acc-name">{acc.accountName || acc.accountId}</span>
                {#if acc.running}<i class="ti ti-player-play acc-play"></i>{/if}
                {#if acc.accountId === ctx.accountId}<i class="ti ti-check acc-check"></i>{/if}
              </button>
            {/each}
          </div>
        {/if}
      </div>
    {/if}

    {#if standalone}
      <WindowButtons onclose={winClose} />
    {:else}
      <button aria-label={t('console.openWindow')} class="gbtn" use:launcherTip={t('console.openWindow')} onclick={() => App.ToggleConsoleWindowFor(packID || '')}><i class="ti ti-arrows-maximize"></i></button>
    {/if}
  </div>

  {#if !gameRunning && standalone}
    <div class="gc-launch">
      <div class="gl-prog">
        {#if consoleAction === 'launching' && launchProgress}
          <div class="gl-sub">
            <i class="ti ti-loader spin"></i>
            {launchProgress.message || launchStageLabel(launchProgress.stage)}
            {#if launchProgress.percent != null && launchProgress.percent >= 0}
              <b class="gl-pct">{launchProgress.percent}%</b>
            {/if}
          </div>
          <div class="gl-track"><div class="gl-fill" style="width:{Math.max(0, launchProgress.percent ?? 0)}%"></div></div>
        {:else if consoleAction === 'syncing' && ctx.progress}
          <div class="gl-sub">
            <i class="ti ti-loader spin"></i>
            {ctx.progress.currentFile || downloadStageLabel(ctx.progress.stage)}
            <b class="gl-pct">{ctx.progress.percent}%</b>
          </div>
          <div class="gl-track"><div class="gl-fill" style="width:{Math.max(0, ctx.progress.percent)}%"></div></div>
          <div class="gl-sub dim">
            {t('download.files', { done: ctx.progress.filesDone, total: ctx.progress.filesTotal })}
            · {(ctx.progress.speedBps / 1024 / 1024).toFixed(1)} {t('download.speedUnit')}
            {#if ctx.progress.noInternet}<span class="gl-nonet"><i class="ti ti-wifi-off"></i> {t('pack.noInternet')}</span>{/if}
          </div>
        {:else}
          <div class="gl-sub">{statusLabel(ctx.status)}</div>
        {/if}
        {#if launchProgress?.warning}
          <div class="gl-warn"><i class="ti ti-wifi-off"></i> {launchProgress.warning}</div>
        {/if}
      </div>
      {#if consoleAction === 'syncing'}
        <div class="gl-act mono">{ctx.progress?.percent ?? 0}%</div>
        <button class="btn btn-ghost btn-sm" onclick={cancelSyncClick} disabled={cancellingInstall}>
          {#if cancellingInstall}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-player-stop"></i>{/if}
          {t('console.cancelDownload')}
        </button>
      {:else if consoleAction === 'launching'}
        <button class="btn btn-ghost btn-sm" onclick={cancelLaunchClick} disabled={cancellingInstall}>
          {#if cancellingInstall}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-player-stop"></i>{/if}
          {t('console.cancelInstall')}
        </button>
      {:else}
        <button class="btn {consoleAction === 'play' ? 'btn-primary' : 'btn-violet'}" onclick={primaryConsoleAction} disabled={consoleAction === 'disabled' || !ctx.instanceId}>
          {#if consoleAction === 'download'}
            <i class="ti ti-download"></i> {t('console.download')}
          {:else if consoleAction === 'update'}
            <i class="ti ti-refresh"></i> {t('console.update')}
          {:else}
            <i class="ti ti-player-play"></i> {t('console.launch')}
          {/if}
        </button>
      {/if}
    </div>
  {/if}

  {#if aiDiag?.rawLogText}
    <div class="gc-tabs">
      <button class="gc-tab" class:active={consoleTab === 'console'} onclick={() => consoleTab = 'console'}>
        <i class="ti ti-terminal-2"></i> {t('console.tab.console')}
      </button>
      <button class="gc-tab" class:active={consoleTab === 'crashfile'} onclick={() => consoleTab = 'crashfile'}>
        <i class="ti ti-file-alert"></i> {t('console.tab.crashFile')}
        {#if gameCrashed && aiState !== 'idle'}<span class="gc-tab-dot"></span>{/if}
      </button>
    </div>
  {/if}

  {#if consoleTab === 'console' || !aiDiag?.rawLogText}
  <div class="cw-tools">
    <div class="cw-seg" role="tablist">
      <button class="cw-chip" class:active={filter === 'all'} onclick={() => setFilter('all')}>{t('console.filter.all')}</button>
      <button class="cw-chip" class:active={filter === 'info'} onclick={() => setFilter('info')}>{t('console.filter.info')}</button>
      <button class="cw-chip warn" class:active={filter === 'warn'} onclick={() => setFilter('warn')}>{t('console.filter.warn')}</button>
      <button class="cw-chip err" class:active={filter === 'error'} onclick={() => setFilter('error')}>{t('console.filter.error')}</button>
    </div>

    <div class="cw-search">
      <i class="ti ti-search"></i>
      <input bind:value={search} placeholder={t('console.searchPlaceholder')} aria-label={t('console.searchPlaceholder')} />
      {#if search}<button type="button" onclick={clearSearch} aria-label={t('browser.clearSearch')}><i class="ti ti-x"></i></button>{/if}
    </div>

    <div class="cw-right tool-cluster">
      <button aria-label={t('console.copyLog')} use:launcherTip={t('console.copyLog')} onclick={copyLog}>
        {#if copiedTick > 0 && Date.now() - copiedTick < 1500}<i class="ti ti-check" style="color:var(--green)"></i>{:else}<i class="ti ti-copy"></i>{/if}
      </button>
      <button aria-label={t('console.saveLog')} use:launcherTip={t('console.saveLog')} onclick={saveLog}><i class="ti ti-download"></i></button>
      <button aria-label={t('console.shareLog')} use:launcherTip={t('console.shareLog')} onclick={shareLog}><i class="ti ti-cloud-upload"></i></button>
      <button aria-label={t('console.clear')} use:launcherTip={t('console.clear')} onclick={clearLog}><i class="ti ti-trash"></i></button>
    </div>
  </div>

  <PagedConsole load={loadPage} {filter} {search} wrap={!!settings.consoleWrap}
    fontSize={consoleFontSize} fontFamily={consoleFontStack}
    colorInfo={settings.consoleInfoColor} colorWarn={settings.consoleWarnColor} colorError={settings.consoleErrorColor}
    revision={consoleRevision} {lineFont} lineColor={levelColor} onStats={(p: ConsolePage) => { pageStats = { count: p.count, errors: p.errors } }} />
  {:else}
  <div class="cw-tools">
    <div class="gc-crashfile-hint">
      <i class="ti ti-info-circle"></i>
      {aiDiag?.crashReportFile ? t('console.crashFile.fromReport') : t('console.crashFile.fromLog')}
    </div>
    <div class="cw-right tool-cluster">
      <button aria-label={t('console.copyLog')} use:launcherTip={t('console.copyLog')} onclick={copyCrashLog}>
        {#if crashCopiedTick > 0 && Date.now() - crashCopiedTick < 1500}<i class="ti ti-check" style="color:var(--green)"></i>{:else}<i class="ti ti-copy"></i>{/if}
      </button>
      <button aria-label={t('console.saveLog')} use:launcherTip={t('console.saveLog')} onclick={saveCrashLog}><i class="ti ti-download"></i></button>
    </div>
  </div>
  <div class="gc-term gc-crashfile" style="font-size:{consoleFontSize}px;font-family:{consoleFontStack}">
    <pre class="gc-crashfile-pre">{aiDiag?.rawLogText ?? ''}</pre>
  </div>
  {/if}

  {#if !aiDismissed && (gameCrashed || aiState !== 'idle')}
    <CrashHelper phase={aiState} diag={aiDiag} busy={aiBusy} actionState={aiActionState} actionResult={aiActionResult}
      aiEnabled={settings.consoleAI} canAnalyze={!!ctx.instanceId} bind:collapsed={aiCollapsed} bind:ramGb={ramValue}
      onanalyze={analyzeCrash} onapply={applyAction} onrelaunch={launchGame} oncopy={copyImportant}
      ondismiss={() => { aiState = 'idle'; aiDismissed = true }} />
  {/if}

  <div class="gc-footer">
    <div class="gc-stats">
      <span><i class="ti ti-file-text"></i> {pageStats.count} {t('console.lines')}</span>
      <span><i class="ti ti-ruler-2"></i> {pageStats.count} / {Math.max(100, settings.consoleMaxLines || 10000)}</span>
      <span class={errorCount > 0 ? 'err' : ''}><i class="ti ti-alert-triangle"></i> {errorCount} {t('console.errors')}</span>
    </div>
    {#if gameRunning && standalone}
      <div class="gc-footer-actions">
        <button class="btn btn-danger btn-sm" onclick={stopGame}><i class="ti ti-player-stop"></i> {t('console.stop')}</button>
      </div>
    {/if}
  </div>
</div>

<style>
  .gc {
    display: flex; flex-direction: column;
    background: var(--bg-window);
    border: 1px solid var(--border);
    border-radius: var(--r-lg);
    overflow: hidden;
    height: 100%;
    flex: 1;
  }
  .gc.standalone { border: none; border-radius: 0; background: var(--bg-app); }

  .gc-head {
    display: flex; align-items: center; gap: 10px;
    padding: 9px 14px;
    border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg-window) 82%, transparent);
    backdrop-filter: blur(10px);
    flex-shrink: 0;
    position: relative; z-index: 10;
  }
  .gc-ico {
    width: 26px; height: 26px; border-radius: 7px;
    background: rgba(var(--orange-rgb), .13); color: var(--orange);
    display: flex; align-items: center; justify-content: center; font-size: 14px; flex-shrink: 0;
  }
  .gl-sub { font-size: var(--fs-min); color: var(--text-mute); margin-top: 1px; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .cw-sub .ok { color: var(--green); }
  .cw-sub .err { color: var(--red); }
  .acc-wrap { position: relative; flex-shrink: 0; }
  .acc-sel {
    display: inline-flex; align-items: center; gap: 6px; cursor: pointer;
    height: 30px; box-sizing: border-box;
    background: var(--bg-panel); border: 1px solid var(--border); border-radius: var(--r-sm);
    padding: 0 9px 0 4px; font-size: 12px; color: var(--text);
    transition: border-color .15s, background .15s;
    max-width: 200px; white-space: nowrap; flex-shrink: 0;
  }
  .acc-sel:focus { outline: none; }
  .acc-sel:focus-visible { outline: 2px solid var(--orange); outline-offset: 2px; }
  .acc-sel:not(.static):hover, .acc-sel.open { border-color: var(--border-hi); background: var(--bg-input); }
  .acc-sel.static { cursor: default; padding-right: 10px; }
  .acc-sel .acc-head {
    width: 20px; height: 20px; border-radius: 6px; object-fit: cover;
    background: var(--bg-input-hi); flex-shrink: 0;
  }
  .acc-sel .acc-sel-name { overflow: hidden; text-overflow: ellipsis; font-weight: 600; }
  .acc-sel > i:last-child { font-size: var(--fs-min); color: var(--text-dim); transition: transform .2s; }
  .acc-sel.open > i:last-child { transform: rotate(180deg); }
  .acc-menu {
    position: absolute; z-index: 20; top: calc(100% + 6px); right: 0; min-width: 210px;
    background: var(--bg-card); border: 1px solid var(--border-hi); border-radius: 12px;
    box-shadow: 0 12px 32px rgba(0,0,0,.4); padding: 4px; display: flex; flex-direction: column; gap: 1px;
    max-height: min(280px, calc(100vh - 120px)); overflow-y: auto;
    animation: acc-menu-in .16s cubic-bezier(.22,1.2,.36,1) both;
    transform-origin: top right;
  }
  @keyframes acc-menu-in {
    from { opacity: 0; transform: translateY(-6px) scale(.97); }
    to   { opacity: 1; transform: translateY(0) scale(1); }
  }
  .acc-item {
    display: flex; align-items: center; gap: 9px; width: 100%; text-align: left;
    background: transparent; border: none; border-radius: 8px; padding: 7px 9px; cursor: pointer;
    color: var(--text); font: 600 13px var(--font-ui);
    transition: background .15s; white-space: nowrap;
  }
  .acc-item:hover { background: var(--hover-strong); }
  .acc-check { color: var(--orange); font-size: 15px; }
  .acc-item .acc-head {
    width: 26px; height: 26px; border-radius: 8px; object-fit: cover;
    background: var(--bg-input-hi); flex-shrink: 0;
  }
  .acc-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--text-dim); flex-shrink: 0; }
  .acc-dot.run { background: var(--green); box-shadow: 0 0 6px rgba(16,185,129,.6); }
  .acc-name { flex: 1; overflow: hidden; text-overflow: ellipsis; }
  .acc-play { color: var(--green); font-size: 11px; }

  .status-dot {
    width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0;
    background: var(--green); box-shadow: 0 0 8px rgba(16,185,129,.6);
  }
  .status-dot.stopped { background: var(--text-mute); box-shadow: none; }
  .status-dot.crashed { background: var(--red); box-shadow: 0 0 8px rgba(239,68,68,.6); }

  .gbtn {
    margin-left: auto; width: 30px; height: 30px; border-radius: var(--r-sm);
    background: var(--bg-panel); border: 1px solid var(--border);
    color: var(--text-mute); display: flex; align-items: center; justify-content: center;
    font-size: 14px; cursor: pointer; transition: .15s;
  }
  .gbtn:hover { color: var(--text); border-color: var(--border-hi); background: var(--bg-input-hi); }
  .gbtn:active { transform: scale(.94); }

  .gc-launch {
    padding: 6px 12px; display: flex; align-items: center; gap: 12px;
    border-bottom: 1px solid var(--border); flex-shrink: 0;
    background: rgba(var(--orange-rgb), .05);
  }
  .gl-prog { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .gl-prog .gl-sub { font-size: var(--fs-min); color: var(--text-mute); display: flex; align-items: center; gap: 6px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .gl-sub .ti-loader { color: var(--orange); }
  .gl-sub.dim { font-size: var(--fs-min); font-family: var(--font-mono); }
  .gl-pct { color: var(--orange); font-family: var(--font-mono); font-size: 11px; }
  .gl-nonet { color: var(--red); display: inline-flex; align-items: center; gap: 4px; }
  .gl-warn {
    margin-top: 4px; font-size: var(--fs-min); line-height: 1.4; color: var(--orange);
    background: rgba(var(--orange-rgb), .08); border: 1px solid rgba(var(--orange-rgb), .25);
    border-radius: 6px; padding: 5px 8px; display: flex; align-items: flex-start; gap: 6px;
    max-width: 380px;
  }
  .gl-warn i { flex-shrink: 0; margin-top: 1px; }
  .gl-track {
    height: 4px; border-radius: 2px; margin-top: 2px;
    background: var(--bg-input-hi); overflow: hidden; max-width: 380px;
  }
  .gl-fill {
    height: 100%; border-radius: 2px;
    background: linear-gradient(90deg, var(--orange), var(--orange-2));
    transition: width .2s ease;
  }
  .gl-act {
    font-size: 13px; font-weight: 800; color: var(--orange);
    background: rgba(var(--orange-rgb), .12); border: 1px solid rgba(var(--orange-rgb), .3);
    padding: 2px 10px; border-radius: 18px; flex-shrink: 0;
  }

  .gc-tabs {
    display: flex; gap: 6px; padding: 8px 14px 0;
    border-bottom: 1px solid var(--border); flex-shrink: 0;
    background: color-mix(in srgb, var(--bg-window) 92%, transparent);
  }
  .gc-tab {
    display: flex; align-items: center; gap: 6px;
    padding: 7px 14px; border-radius: var(--r-sm) var(--r-sm) 0 0;
    font-size: 11px; font-weight: 600; color: var(--text-mute);
    background: transparent; border: 1px solid transparent; border-bottom: none;
    cursor: pointer; transition: .15s; position: relative;
  }
  .gc-tab:hover { color: var(--text); }
  .gc-tab.active {
    color: var(--text); background: var(--bg-panel);
    border-color: var(--border); border-bottom: 1px solid var(--bg-panel);
    margin-bottom: -1px;
  }
  .gc-tab-dot {
    width: 6px; height: 6px; border-radius: 50%; background: var(--red);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--red) 25%, transparent);
  }

  .gc-crashfile-hint {
    display: flex; align-items: center; gap: 7px;
    font-size: 11px; color: var(--text-mute);
  }
  .gc-crashfile-hint i { font-size: 13px; color: var(--orange); }

  .gc-crashfile { padding: 14px; }
  .gc-crashfile-pre {
    margin: 0; white-space: pre; color: var(--text-mute);
    line-height: 1.55; user-select: text;
  }

  .gc-term {
    flex: 1; min-height: 0; overflow-y: auto; overflow-x: auto;
    padding: 10px 14px;
    font-family: var(--font-mono); font-size: 12px;
    margin: 10px 12px 12px; border-radius: 14px;
    border: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg-app) 72%, var(--bg-panel));
    box-shadow: inset 0 1px 0 rgba(255,255,255,.035), 0 10px 30px rgba(0,0,0,.18);
    position: relative;
  }
  .gc-term::-webkit-scrollbar { width: 9px; }
  .gc-term::-webkit-scrollbar-track { background: transparent; }
  .gc-term::-webkit-scrollbar-thumb { background: var(--hover-strong); border-radius: 6px; }
  .gc-term::-webkit-scrollbar-thumb:hover { background: var(--border-hi); }

  .line {
    display: flex; gap: 10px; align-items: baseline;
    white-space: pre;
    line-height: var(--cons-line, 22px);
    height: var(--cons-line, 22px);
    user-select: text;
    -webkit-user-select: text;
    margin: 0 -8px; padding: 0 8px; border-radius: 6px;
    transition: background-color .12s ease;
  }
  .line:hover { background: color-mix(in srgb, var(--text) 5%, transparent); }
  
  
  .line.warn { background: color-mix(in srgb, #ffd166 6%, transparent); box-shadow: inset 2px 0 0 color-mix(in srgb, #ffd166 70%, transparent); }
  .line.error { background: color-mix(in srgb, #ff6b6b 9%, transparent); box-shadow: inset 2px 0 0 color-mix(in srgb, #ff6b6b 80%, transparent); }
  .line.warn:hover, .line.error:hover { filter: brightness(1.15); }
  
  .line.banner {
    font-size: calc(var(--cons-line, 22px) / 1.2);
    line-height: var(--cons-line, 22px);
    letter-spacing: 0; font-variant-ligatures: none; font-kerning: none;
    font-weight: 700; user-select: none; -webkit-user-select: none;
  }
  .line.banner:hover { background: none; }
  

  .gc.wrap .line {
    white-space: pre-wrap;
    word-break: break-word;
    height: auto;
    min-height: var(--cons-line, 22px);
    line-height: var(--cons-line, 22px);
    align-items: flex-start;
  }
  

  .line.culprit {
    background: rgba(239, 68, 68, .16);
    border-left: 2px solid var(--red);
    margin-left: -14px; padding-left: 12px; margin-right: -14px; padding-right: 14px;
    animation: culpritFlash 1.1s ease-in-out 3;
  }
  @keyframes culpritFlash {
    0%, 100% { background: rgba(239, 68, 68, .16); }
    50% { background: rgba(239, 68, 68, .36); }
  }

  .gc-empty { color: var(--text-dim); font-size: 12px; padding: 8px 2px; font-family: var(--font-mono); }

  .gc-footer {
    display: flex; align-items: center; justify-content: space-between; gap: 12px;
    padding: 9px 16px;
    border-top: 1px solid var(--border);
    font-size: 11px; color: var(--text-mute); flex-wrap: wrap;
    background: color-mix(in srgb, var(--bg-window) 92%, transparent);
    flex-shrink: 0;
  }
  .gc-stats { display: flex; gap: 16px; flex-wrap: wrap; }
  .gc-stats span { display: flex; align-items: center; gap: 5px; font-family: var(--font-mono); }
  .gc-stats span.err { color: var(--red); }
  .gc-stats i { font-size: 13px; }
  .gc-footer-actions { display: flex; gap: 8px; }
</style>
