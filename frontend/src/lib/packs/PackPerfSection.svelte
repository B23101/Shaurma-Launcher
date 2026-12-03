<script lang="ts">
  import { t } from '../i18n.svelte'
  import { App } from '../wails'
  import JvmArgsEditor from './JvmArgsEditor.svelte'
  import GlobalOverride from './GlobalOverride.svelte'
  import JavaPicker from './JavaPicker.svelte'
  import WindowSizePicker from './WindowSizePicker.svelte'
  import PackResourceMetrics from './PackResourceMetrics.svelte'
  import AutoRepairDialog from '../launch/AutoRepairDialog.svelte'
  import type { InstanceConfig, Settings } from '../types'

  let {
    cfg,
    settings,
    onUpdate,
    packId = '',
    packName = '',
    mcVersion = '',
    repairing = false,
    reinstalling = false,
    onRepair = () => {},
    onReinstall = () => {}
  } = $props<{
    cfg: InstanceConfig
    settings: Settings
    onUpdate: (key: keyof InstanceConfig, value: InstanceConfig[keyof InstanceConfig]) => void
    packId?: string
    packName?: string
    mcVersion?: string
    repairing?: boolean
    reinstalling?: boolean
    onRepair?: () => void
    onReinstall?: () => void
  }>()

  const ramMin = 1024
  const ramMax = 16384
  const ramStep = 512
  let diagOpen = $state(false)
  const effectiveRAM = $derived(cfg.maxRamOverride > 0 ? cfg.maxRamOverride : settings.maxRAM)
  const ramPct = $derived(((effectiveRAM - ramMin) / (ramMax - ramMin)) * 100)
  const effectiveMinRAM = $derived(cfg.minRamOverride > 0 ? cfg.minRamOverride : Math.round(effectiveRAM / 2 / ramStep) * ramStep)
  const minRamPct = $derived(((effectiveMinRAM - ramMin) / (ramMax - ramMin)) * 100)

  function setRamFromClick(e: MouseEvent) {
    onUpdate('maxRamOverride', ramFromPoint(e, e.currentTarget as HTMLElement, ramMin, ramMax))
  }
  function setMinRamFromClick(e: MouseEvent) {
    onUpdate('minRamOverride', ramFromPoint(e, e.currentTarget as HTMLElement, ramMin, effectiveRAM))
  }

  // Повзунки тягнуться за мишею, а не лише по кліку.
  function ramFromPoint(e: PointerEvent | MouseEvent, el: HTMLElement, clampMin: number, clampMax: number): number {
    const r = el.getBoundingClientRect()
    let pct = (e.clientX - r.left) / r.width
    pct = Math.max(0, Math.min(1, pct))
    return Math.max(clampMin, Math.min(clampMax, Math.round((ramMin + pct * (ramMax - ramMin)) / ramStep) * ramStep))
  }
  let ramDragMax = $state(false)
  let ramDragMin = $state(false)
  function startRamDragMax(e: PointerEvent) {
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    ramDragMax = true
    onUpdate('maxRamOverride', ramFromPoint(e, e.currentTarget as HTMLElement, ramMin, ramMax))
  }
  function ramDragMaxMove(e: PointerEvent) {
    if (!ramDragMax) return
    onUpdate('maxRamOverride', ramFromPoint(e, e.currentTarget as HTMLElement, ramMin, ramMax))
  }
  function stopRamDragMax() { ramDragMax = false }
  function startRamDragMin(e: PointerEvent) {
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    ramDragMin = true
    onUpdate('minRamOverride', ramFromPoint(e, e.currentTarget as HTMLElement, ramMin, effectiveRAM))
  }
  function ramDragMinMove(e: PointerEvent) {
    if (!ramDragMin) return
    onUpdate('minRamOverride', ramFromPoint(e, e.currentTarget as HTMLElement, ramMin, effectiveRAM))
  }
  function stopRamDragMin() { ramDragMin = false }

  const ramGlobal = $derived(cfg.maxRamOverride === 0 && cfg.minRamOverride === 0)
  function toggleRamGlobal() {
    if (ramGlobal) {
      onUpdate('maxRamOverride', Math.max(ramMin, Math.min(ramMax, settings.maxRAM || 4096)))
      onUpdate('minRamOverride', 0)
    } else {
      onUpdate('maxRamOverride', 0)
      onUpdate('minRamOverride', 0)
    }
  }

  const effectiveFullscreen = $derived(cfg.fullscreenOverride ?? settings.fullscreen)
  const windowGlobal = $derived(
    cfg.windowWidthOverride === 0 && cfg.windowHeightOverride === 0 && cfg.fullscreenOverride == null
  )
  function toggleWindowGlobal() {
    if (windowGlobal) {
      onUpdate('windowWidthOverride', settings.windowWidth || 854)
      onUpdate('windowHeightOverride', settings.windowHeight || 480)
    } else {
      onUpdate('windowWidthOverride', 0)
      onUpdate('windowHeightOverride', 0)
      onUpdate('fullscreenOverride', null)
    }
  }

  const commandsGlobal = $derived(!cfg.useCustomCommands)
  const globalCommandsSummary = $derived.by(() => {
    const n = [settings.preLaunchCommand, settings.wrapperCommand, settings.postExitCommand, settings.envVars].filter((v) => !!v).length
    return n ? t('pack.perf.cmdCount', { n }) : t('pack.perf.cmdNone')
  })
  function toggleCommandsGlobal() {
    if (commandsGlobal) {
      onUpdate('useCustomCommands', true)
      onUpdate('preLaunchCommandOverride', settings.preLaunchCommand || '')
      onUpdate('wrapperCommandOverride', settings.wrapperCommand || '')
      onUpdate('postExitCommandOverride', settings.postExitCommand || '')
      onUpdate('envVarsOverride', settings.envVars || '')
    } else {
      onUpdate('useCustomCommands', false)
      onUpdate('preLaunchCommandOverride', '')
      onUpdate('wrapperCommandOverride', '')
      onUpdate('postExitCommandOverride', '')
      onUpdate('envVarsOverride', '')
    }
  }
</script>

<div class="card">
  <div class="card-head">
    <div class="ci green"><i class="ti ti-cpu"></i></div>
    <div class="ctw"><div class="ct">{t('pack.perf.ram')}</div><div class="cd">{t('pack.perf.globalHint')}</div></div>
  </div>
  <GlobalOverride global={ramGlobal} onToggle={toggleRamGlobal} ref="card:java/memory" current={`${settings.maxRAM} ${t('units.mb')}`}>
    <div class="row col">
      <div class="rl-name flex" style="justify-content:space-between">
        <span>{t('pack.perf.ram')}</span><span class="mono text-orange">{effectiveRAM} МБ</span>
      </div>
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="ram-track" data-value={`${effectiveRAM} MB`} onclick={setRamFromClick} onpointerdown={startRamDragMax} onpointermove={ramDragMaxMove}
           onpointerup={stopRamDragMax} onpointercancel={stopRamDragMax}>
        <div class="ram-fill" style="width:{ramPct}%"></div>
        <div class="ram-knob" style="left:{ramPct}%"></div>
      </div>
    </div>
    <div class="row col">
      <div class="rl-name flex" style="justify-content:space-between">
        <span>{t('pack.game.ramMin')}</span><span class="mono text-orange">{effectiveMinRAM} МБ</span>
      </div>
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="ram-track" data-value={`${effectiveMinRAM} MB`} onclick={setMinRamFromClick} onpointerdown={startRamDragMin} onpointermove={ramDragMinMove}
           onpointerup={stopRamDragMin} onpointercancel={stopRamDragMin}>
        <div class="ram-fill" style="width:{minRamPct}%"></div>
        <div class="ram-knob" style="left:{minRamPct}%"></div>
      </div>
      <div class="rl-sub">{t('pack.game.ramMinHint')}</div>
    </div>
  </GlobalOverride>
</div>

{#if packId}
  <PackResourceMetrics {packId} />
{/if}

<div class="card">
  <div class="card-head">
    <div class="ci"><i class="ti ti-code"></i></div>
    <div class="ctw"><div class="ct">{t('pack.perf.jvm')}</div></div>
  </div>
  <div class="row col">
    <div class="rl-name">{t('pack.perf.jvmArgs')}</div>
    <div class="rl-sub">{t('pack.perf.jvmArgsHint')}</div>
    <JvmArgsEditor
      value={cfg.javaArgsOverride ?? ''}
      onchange={(v: string) => onUpdate('javaArgsOverride', v)}
    />
  </div>
  <div class="row col">
    <div class="rl-name">{t('java.provider')}</div>
    <JavaPicker
      provider={cfg.useSeparateJava ? 'custom' : (cfg.javaProviderOverride ?? '')}
      path={cfg.javaPathOverride ?? ''}
      {mcVersion}
      onchange={(p, path) => {
        if (p === 'custom') {
          onUpdate('useSeparateJava', true)
          onUpdate('javaPathOverride', path)
        } else {
          onUpdate('useSeparateJava', false)
          onUpdate('javaProviderOverride', p)
        }
      }} />
  </div>
</div>

<div class="card">
  <div class="card-head">
    <div class="ci violet"><i class="ti ti-window-maximize"></i></div>
    <div class="ctw"><div class="ct">{t('pack.perf.window')}</div><div class="cd">{t('pack.perf.globalHint')}</div></div>
  </div>
  <GlobalOverride global={windowGlobal} onToggle={toggleWindowGlobal} ref="card:game/window"
                  current={settings.fullscreen ? t('pack.perf.fullscreen') : `${settings.windowWidth}×${settings.windowHeight}`}>
    <div class="row">
      <div class="row-label"><div class="rl-name">{t('pack.perf.fullscreen')}</div></div>
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="toggle" class:on={effectiveFullscreen} onclick={() => onUpdate('fullscreenOverride', !effectiveFullscreen)}></div>
    </div>
    {#if !effectiveFullscreen}
      <div class="row">
        <div class="row-label"><div class="rl-name">{t('window.size')}</div></div>
        <WindowSizePicker
          width={cfg.windowWidthOverride || settings.windowWidth || 854}
          height={cfg.windowHeightOverride || settings.windowHeight || 480}
          onchange={(w, h) => { onUpdate('windowWidthOverride', w); onUpdate('windowHeightOverride', h) }} />
      </div>
    {/if}
  </GlobalOverride>
</div>

<div class="card">
  <div class="card-head">
    <div class="ci"><i class="ti ti-terminal"></i></div>
    <div class="ctw"><div class="ct">{t('pack.perf.commands')}</div><div class="cd">{t('pack.perf.globalHint')}</div></div>
  </div>
  <GlobalOverride global={commandsGlobal} onToggle={toggleCommandsGlobal} ref="card:java/commands"
                  current={globalCommandsSummary}>
    <div class="row col">
      <div class="rl-name">{t('pack.perf.preLaunch')}</div>
      <input class="input mono" value={cfg.preLaunchCommandOverride} placeholder={t('pack.perf.jvmArgsPlaceholder')}
             onchange={(e: any) => onUpdate('preLaunchCommandOverride', e.target.value)} />
    </div>
    <div class="row col">
      <div class="rl-name">{t('pack.perf.wrapper')}</div>
      <input class="input mono" value={cfg.wrapperCommandOverride} placeholder={t('pack.perf.jvmArgsPlaceholder')}
             onchange={(e: any) => onUpdate('wrapperCommandOverride', e.target.value)} />
    </div>
    <div class="row col">
      <div class="rl-name">{t('pack.perf.postExit')}</div>
      <input class="input mono" value={cfg.postExitCommandOverride} placeholder={t('pack.perf.jvmArgsPlaceholder')}
             onchange={(e: any) => onUpdate('postExitCommandOverride', e.target.value)} />
    </div>
    <div class="row col">
      <div class="rl-name">{t('pack.perf.envVars')}</div>
      <textarea class="input mono" rows="3" style="resize:vertical;font-size:11px" value={cfg.envVarsOverride}
                placeholder={t('pack.perf.jvmArgsPlaceholder')}
                onchange={(e: any) => onUpdate('envVarsOverride', e.target.value)}></textarea>
    </div>
  </GlobalOverride>
</div>

<div class="card">
  <div class="card-head">
    <div class="ci" style="background:rgba(239,68,68,.13);color:var(--red)"><i class="ti ti-tool"></i></div>
    <div class="ctw"><div class="ct">{t('pack.perf.maintenance')}</div><div class="cd">{t('pack.perf.maintenanceDesc')}</div></div>
  </div>
  {#if packId}
    <div class="row col">
      <div class="rl-name">{t('repair.perfName')}</div>
      <div class="rl-sub">{t('repair.perfDesc')}</div>
      <button class="btn btn-ghost btn-sm" onclick={() => diagOpen = true} style="align-self:flex-start">
        <i class="ti ti-first-aid-kit"></i> {t('repair.perfBtn')}
      </button>
    </div>
  {/if}
  <div class="row col">
    <div class="rl-name">{t('pack.perf.repairName')}</div>
    <div class="rl-sub">{t('pack.perf.repairDesc')}</div>
    <button class="btn btn-ghost btn-sm" onclick={onRepair} disabled={repairing} style="align-self:flex-start">
      <i class="ti {repairing ? 'ti-loader spin' : 'ti-tools'}"></i>
      {repairing ? t('pack.repairing') : t('pack.repair')}
    </button>
  </div>
  <div class="row col">
    <div class="rl-name">{t('pack.perf.reinstallName')}</div>
    <div class="rl-sub">{t('pack.perf.reinstallDesc', { name: packName })}</div>
    <button class="btn btn-danger btn-sm" onclick={onReinstall} disabled={reinstalling} style="align-self:flex-start">
      <i class="ti {reinstalling ? 'ti-loader spin' : 'ti-recycle'}"></i>
      {reinstalling ? t('pack.reinstalling') : t('pack.reinstall')}
    </button>
  </div>
</div>

{#if diagOpen}
  <AutoRepairDialog {packId} {packName} onclose={() => diagOpen = false} onlogin={() => window.dispatchEvent(new CustomEvent('open-login-modal'))} />
{/if}
