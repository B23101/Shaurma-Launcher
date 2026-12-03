<script lang="ts">
  import { tip as launcherTip } from '../../friends/tooltip'
  import InstallSteps from './InstallSteps.svelte'
  import ServerErrorBox from './ServerErrorBox.svelte'
  import IdleCountdown from './IdleCountdown.svelte'

  import type { ServerView, ServerInstallProgress, ServerLiveStats } from '../../types'
  import { serverIcon, coreLabel, formatUptimeShort } from '../utils'
  import { t } from '../../i18n.svelte'
  import { tip } from '../../friends/tooltip'
  import ServerStatusBadge from './ServerStatusBadge.svelte'

  let {
    srv,
    stats = null,
    installProgress = null,
    onOpen = () => {},
    onStart = () => {},
    onStop = () => {},
    onOpenFolder = () => {},
    onOpenConsole = () => {},
    onContextMenu = (_e: MouseEvent) => {},
    remote = null,
  }: {
    srv: ServerView
    stats?: ServerLiveStats | null
    installProgress?: ServerInstallProgress | null
    onOpen?: () => void
    onStart?: () => void
    onStop?: () => void
    onOpenFolder?: () => void
    onOpenConsole?: () => void
    onContextMenu?: (e: MouseEvent) => void
    remote?: { nick: string; online: boolean; canStart: boolean; canStop: boolean; canConsole: boolean; busy: boolean } | null
  } = $props()

  const ic = $derived(serverIcon(srv))
  const pcol = $derived(ic.color || srv.color || 'var(--orange)')
  const running = $derived(srv.status === 'running')
  const installing = $derived(srv.status === 'installing')
  const transient = $derived(srv.status === 'starting' || srv.status === 'stopping')
  const failed = $derived(srv.status === 'crashed' || srv.status === 'error')
  // Значок етапу для кнопки під час встановлення/запуску.
  const stage = $derived(
    installing ? { icon: 'ti-download', cls: 'st-inst' }
      : srv.status === 'starting' ? { icon: 'ti-rocket', cls: 'st-start' }
      : srv.status === 'stopping' ? { icon: 'ti-player-stop', cls: 'st-stop' }
      : failed ? { icon: 'ti-alert-triangle', cls: 'st-fail' }
      : null,
  )
  const isVelocity = $derived(srv.core === 'velocity')

  const cpu = $derived(Math.min(100, Math.round(stats?.cpuPercent ?? 0)))
  const heap = $derived(stats?.heapSource === 'jvm')
  const ramUsed = $derived(heap ? (stats?.heapUsedMB ?? 0) : (stats?.ramMB ?? 0))
  const ramPct = $derived(heap && srv.ramMB > 0 ? Math.min(100, Math.round((ramUsed / srv.ramMB) * 100)) : 0)
  const players = $derived(stats?.playerCount ?? 0)
  const maxPlayers = $derived(stats?.maxPlayers || 20)
  const playersPct = $derived(Math.min(100, Math.round((players / Math.max(1, maxPlayers)) * 100)))
  const gb = (mb: number) => (mb / 1024).toFixed(mb >= 10240 ? 0 : 1)
  const ramText = $derived(`${gb(ramUsed)}/${gb(srv.ramMB)} GB`)

  const uptime = $derived(running ? formatUptimeShort(stats?.uptimeSec || srv.uptimeSec || 0) : '')
  const ramLabel = $derived(`${(srv.ramMB / 1024).toFixed(srv.ramMB % 1024 ? 1 : 0)} GB`)

  // Кнопки футера не повинні «відкривати» картку (клік піднімається до <article>).
  function act(e: Event, fn: () => void) { e.stopPropagation(); fn() }
</script>

{#snippet metrics(ghost: boolean)}
  <div class="sc-metrics" class:ghost>
    <div class="sc-m" class:hot={!ghost && cpu > 85}>
      <div class="sc-m-h"><span><i class="ti ti-cpu"></i> CPU</span><b>{!ghost && stats ? cpu + '%' : '—'}</b></div>
      <div class="sc-bar">{#if !ghost}<div class="sc-fill" style="width:{cpu}%"></div>{/if}</div>
    </div>
    <div class="sc-m" class:hot={!ghost && heap && ramPct >= 95}>
      <div class="sc-m-h"><span><i class="ti ti-device-sd-card"></i> RAM</span><b>{!ghost && stats ? ramText : `—/${(srv.ramMB / 1024).toFixed(srv.ramMB % 1024 ? 1 : 0)} GB`}</b></div>
      <div class="sc-bar">{#if !ghost}{#if heap}<div class="sc-fill" style="width:{ramPct}%"></div>{:else}<div class="sc-fill indet"></div>{/if}{/if}</div>
    </div>
    <div class="sc-m">
      <div class="sc-m-h"><span><i class="ti ti-users"></i> {t('servers.metrics.players')}</span><b>{!ghost && stats ? `${players}/${maxPlayers}` : `—/${maxPlayers}`}</b></div>
      <div class="sc-bar">{#if !ghost}<div class="sc-fill ok" style="width:{playersPct}%"></div>{/if}</div>
    </div>
  </div>
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
<article
  class="sc rise-in"
  class:running
  class:installing
  class:failed
  class:glow-green={running}
  class:glow-orange={transient}
  class:glow-pcol={installing && installProgress?.stage === 'mods'}
  class:glow-red={failed || (installing && installProgress?.stage !== 'mods')}
  onclick={onOpen}
  oncontextmenu={onContextMenu}
  style="--pcol:{pcol}"
  role="button"
  tabindex="0"
  onkeydown={(e) => { if (e.key === 'Enter' && e.target === e.currentTarget) onOpen() }}
>
  <header class="sc-head">
    <div class="sc-ic" class:blink={installing}>
      {#if ic.src}
        <img src={ic.src} alt="" />
      {:else}
        <i class="ti {ic.ti || 'ti-server-2'}"></i>
      {/if}
      {#if running}<span class="sc-live"></span>{/if}
    </div>
    <div class="sc-id">
      <div class="sc-name" use:launcherTip={srv.name}>{srv.name}</div>
      <div class="sc-sub">{#if remote}{remote.nick}{#if coreLabel(srv)} · {coreLabel(srv)}{/if}{:else}{isVelocity ? t('servers.common.velocityProxy') : coreLabel(srv)}{srv.mcVersion && !isVelocity ? ' · ' + srv.mcVersion : ''}{/if}</div>
    </div>
    {#if remote && !remote.online}
      <span class="sc-offpill"><i class="ti ti-plug-off"></i> {t('servers.remote.offlinePill')}</span>
    {:else}
      <ServerStatusBadge status={srv.status} stage={installProgress?.stage} size="sm" />
    {/if}
  </header>

  <div class="sc-chips">
    {#if remote}
      <span class="sc-chip sc-chip-feat" use:tip={t('servers.remote.sharedTip', { nick: remote.nick })}><i class="ti ti-users"></i>{t('servers.remote.shared')}</span>
      {#if remote.canStart}<span class="sc-chip"><i class="ti ti-player-play"></i>{t('servers.remote.can.start')}</span>{/if}
      {#if remote.canStop}<span class="sc-chip"><i class="ti ti-player-stop"></i>{t('servers.remote.can.stop')}</span>{/if}
      {#if remote.canConsole}<span class="sc-chip"><i class="ti ti-terminal-2"></i>{t('servers.remote.can.console')}</span>{/if}
    {:else}
    {#if srv.port}<span class="sc-chip"><i class="ti ti-plug"></i>:{srv.port}</span>{/if}
    {#if srv.javaMajor}<span class="sc-chip"><i class="ti ti-coffee"></i>Java {srv.javaMajor}</span>{/if}
    <span class="sc-chip"><i class="ti ti-device-desktop"></i>{ramLabel}</span>
    {#if srv.hasMods}<span class="sc-chip sc-chip-feat"><i class="ti ti-puzzle"></i>{t('servers.tabs.mods')}</span>{/if}
    {#if srv.hasPlugins}<span class="sc-chip sc-chip-feat"><i class="ti ti-plug-connected"></i>{t('servers.tabs.plugins')}</span>{/if}
    {/if}
  </div>

  <div class="sc-body">
    {#if remote && !remote.online}
      <div class="sc-idle"><i class="ti ti-plug-off"></i> {t('servers.remote.offline')}</div>
    {:else if remote && running}
      <div class="sc-idle"><i class="ti ti-server-bolt"></i> {t('servers.remote.running')}</div>
    {:else if installing}
      <InstallSteps progress={installProgress} core={srv.core} />
    {:else if running}
      {@render metrics(false)}
      {#if uptime}<div class="sc-uptime"><i class="ti ti-clock"></i> {t('servers.card.uptime', { time: uptime })}</div>{/if}
      {#if srv.id !== 'preview' && !remote}<IdleCountdown serverId={srv.id} compact />{/if}
    {:else if failed}
      <ServerErrorBox text={srv.lastError || t(srv.status === 'crashed' ? 'servers.status.crashed' : 'servers.status.error')} maxLines={3} />
    {:else if transient}
      <div class="sc-bar"><div class="sc-fill indet shimmer orange"></div></div>
      {@render metrics(true)}
    {:else if !remote}
      <!-- Зупинений: та сама сітка метрик, приглушена — картки однакові за структурою й висотою. -->
      {@render metrics(true)}
    {/if}
  </div>

  <footer class="sc-foot">
    {#if remote}
      {#if remote.online && running && remote.canStop}
        <button class="sc-btn sc-stop" disabled={remote.busy} onclick={(e) => act(e, onStop)}><i class="ti ti-player-stop"></i> {t('servers.card.stop')}</button>
      {:else if remote.online && transient}
        <button class="sc-btn" disabled><i class="ti ti-loader-2 spin"></i> {t('servers.actions.working')}</button>
      {:else if remote.online && !running && remote.canStart}
        <button class="sc-btn sc-play" disabled={remote.busy} onclick={(e) => act(e, onStart)}><i class="ti ti-player-play"></i> {t('servers.card.start')}</button>
      {/if}
      <span class="sc-spacer"></span>
      {#if remote.online && remote.canConsole}
        <button class="sc-ico" onclick={(e) => act(e, onOpenConsole)} use:tip={t('servers.card.console')} aria-label={t('servers.card.console')}><i class="ti ti-terminal-2"></i></button>
      {/if}
    {:else}
    {#if running}
      <button class="sc-btn sc-stop" onclick={(e) => act(e, onStop)}><i class="ti ti-player-stop"></i> {t('servers.card.stop')}</button>
    {:else if transient || installing}
      <!-- Як кнопка збірки під час завантаження/запуску: етап, відсоток і заливка прогресом. -->
      <button class="sc-btn sc-busy" class:inst={installing} disabled
              style="--p:{installing && installProgress && installProgress.percent >= 0 ? installProgress.percent : 0}%">
        <i class="ti {stage?.icon ?? 'ti-loader-2'}" class:fly={srv.status === 'starting'} class:spin={!stage}></i>
        {#if installing}{installProgress && installProgress.percent >= 0 ? `${Math.round(installProgress.percent)}%` : t('servers.status.installing')}
        {:else}{t(srv.status === 'starting' ? 'servers.status.starting' : 'servers.status.stopping')}{/if}
      </button>
    {:else}
      <button class="sc-btn sc-play" onclick={(e) => act(e, onStart)}><i class="ti ti-player-play"></i> {t('servers.card.start')}</button>
    {/if}
    <span class="sc-spacer"></span>
    <button class="sc-ico" onclick={(e) => act(e, onOpenConsole)} use:tip={t('servers.card.console')} aria-label={t('servers.card.console')}><i class="ti ti-terminal-2"></i></button>
    <button class="sc-ico" onclick={(e) => act(e, onOpenFolder)} use:tip={t('servers.card.folder')} aria-label={t('servers.card.folder')}><i class="ti ti-folder-open"></i></button>
    <button class="sc-ico" onclick={(e) => act(e, () => onContextMenu(e as MouseEvent))} use:tip={t('servers.card.more')} aria-label={t('servers.card.more')}><i class="ti ti-dots"></i></button>
    {/if}
  </footer>
</article>

<style>
  .sc {
    position: relative; display: flex; flex-direction: column; gap: 11px; min-width: 0;
    padding: 14px 14px 12px; border-radius: var(--r-lg); cursor: pointer; overflow: hidden; isolation: isolate;
    background:
      radial-gradient(120% 90% at 0% 0%, color-mix(in srgb, var(--pcol) 11%, transparent), transparent 60%),
      var(--bg-card);
    border: 1px solid var(--border);
    transition: border-color .2s, transform .2s cubic-bezier(.34, 1.56, .64, 1), box-shadow .25s;
  }
  .sc:hover { transform: translateY(-2px); border-color: color-mix(in srgb, var(--pcol) 45%, var(--border)); box-shadow: 0 14px 30px -18px color-mix(in srgb, var(--pcol) 55%, #000); }
  .sc:focus-visible { outline: 2px solid var(--pcol); outline-offset: 2px; }
  .sc.running { border-color: color-mix(in srgb, #22c55e 38%, var(--border)); }
  .sc.installing { border-color: color-mix(in srgb, var(--orange) 38%, var(--border)); }
  .sc.failed { border-color: color-mix(in srgb, #ef4444 45%, var(--border)); }

  .sc-head { display: flex; align-items: center; gap: 11px; min-width: 0; }
  .sc-ic {
    position: relative; width: 44px; height: 44px; flex-shrink: 0; border-radius: 13px; display: grid; place-items: center;
    font-size: 21px; color: var(--pcol);
    background: color-mix(in srgb, var(--pcol) 14%, var(--bg-input));
    border: 1px solid color-mix(in srgb, var(--pcol) 35%, var(--border));
  }
  .sc-ic img { width: 100%; height: 100%; object-fit: contain; border-radius: 12px; padding: 3px; box-sizing: border-box; }
  .sc-live { position: absolute; right: -3px; bottom: -3px; width: 12px; height: 12px; border-radius: 50%; background: #22c55e; border: 2.5px solid var(--bg-card); box-shadow: 0 0 8px rgba(34, 197, 94, .7); }
  .sc-id { flex: 1; min-width: 0; }
  .sc-name { font: 750 14.5px/1.2 var(--font-ui); color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sc-sub { margin-top: 3px; font: 500 11px/1.2 var(--font-mono); color: var(--text-mute); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

  .sc-chips { display: flex; flex-wrap: wrap; gap: 5px; }
  .sc-chip {
    display: inline-flex; align-items: center; gap: 4px; padding: 4px 8px; border-radius: 7px;
    font: 600 var(--fs-min)/1 var(--font-mono); color: var(--text-mute); background: var(--hover); border: 1px solid var(--border);
  }
  .sc-chip i { font-size: 11px; color: var(--text-dim); }
  .sc-chip-feat { font-family: var(--font-ui); color: var(--pcol); background: color-mix(in srgb, var(--pcol) 10%, transparent); border-color: color-mix(in srgb, var(--pcol) 30%, transparent); }
  .sc-chip-feat i { color: var(--pcol); }

  .sc-body { flex: 1; min-height: 66px; display: flex; flex-direction: column; justify-content: center; gap: 8px; }
  .sc-metrics { display: flex; flex-direction: column; gap: 7px; }
  .sc-m-h { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 4px; }
  .sc-m-h span { display: inline-flex; align-items: center; gap: 5px; font: 700 var(--fs-min)/1 var(--font-ui); letter-spacing: .5px; text-transform: uppercase; color: var(--text-dim); }
  .sc-m-h span i { font-size: 12px; color: var(--pcol); }
  .sc-m-h b { font: 700 var(--fs-min)/1 var(--font-mono); color: var(--text); }
  .sc-bar { height: 5px; border-radius: 3px; background: color-mix(in srgb, var(--text) 10%, transparent); overflow: hidden; }
  .sc-fill { height: 100%; border-radius: 3px; background: linear-gradient(90deg, var(--pcol), color-mix(in srgb, var(--pcol) 60%, #fff)); transition: width .45s cubic-bezier(.22, 1, .36, 1); }
  .sc-fill.ok { background: linear-gradient(90deg, #22c55e, #86efac); }
  .sc-fill.indet { width: 40%; animation: sc-slide 1.6s ease-in-out infinite; }
  .sc-m.hot .sc-fill { background: linear-gradient(90deg, #ef4444, #ff7a45); }
  .sc-m.hot .sc-m-h b { color: #ff7a7a; }
  @keyframes sc-slide { 0% { transform: translateX(-110%); } 100% { transform: translateX(360%); } }
  .sc-uptime { display: flex; align-items: center; gap: 5px; font: 600 var(--fs-min)/1 var(--font-ui); color: var(--text-mute); }
  .sc-uptime i { font-size: 12px; color: var(--green); }

  .sc-idle { display: flex; align-items: center; gap: 9px; font: 500 12px/1.4 var(--font-ui); color: var(--text-dim); }
  .sc-idle i { font-size: 18px; }

  .sc-foot { display: flex; align-items: center; gap: 6px; padding-top: 10px; border-top: 1px solid var(--border); }
  .sc-spacer { flex: 1; }
  .sc-btn {
    height: 32px; padding: 0 14px; border-radius: 9px; cursor: pointer; border: 1px solid transparent;
    display: inline-flex; align-items: center; gap: 6px; font: 700 12px/1 var(--font-ui);
    color: var(--text); background: var(--hover); transition: background .15s, transform .15s, box-shadow .2s;
  }
  .sc-btn i { font-size: 15px; }
  .sc-btn:not(:disabled):hover { transform: translateY(-1px); }
  .sc-btn:not(:disabled):active { transform: scale(.96); }
  .sc-btn:disabled { opacity: .7; cursor: default; }
  .sc-play { background: #22c55e; color: #06230f; box-shadow: 0 8px 18px -8px rgba(34, 197, 94, .7); }
  .sc-play:hover { background: #2ee56c; }
  .sc-stop { background: #eab308; color: #241a02; box-shadow: 0 8px 18px -8px rgba(234, 179, 8, .6); }
  .sc-stop:hover { background: #facc15; }
  .sc-ico {
    width: 32px; height: 32px; border-radius: 9px; cursor: pointer; display: grid; place-items: center;
    border: 1px solid transparent; background: transparent; color: var(--text-mute); font-size: 16px;
    transition: background .14s, color .14s, border-color .14s;
  }
  .sc-ico:hover { background: var(--hover); color: var(--text); border-color: var(--border); }

  /* Світіння іконки за станом — як у плитки збірки (keyframes sb-glow — глобальні). */
  .sc.glow-green .sc-ic  { --glow-c: rgba(16, 185, 129, .8); animation: sb-glow 2.2s ease-in-out infinite; }
  .sc.glow-orange .sc-ic { --glow-c: rgba(var(--orange-rgb), .85); animation: sb-glow 1.6s ease-in-out infinite; }
  .sc.glow-pcol .sc-ic   { --glow-c: color-mix(in srgb, var(--pcol) 80%, transparent); animation: sb-glow 1.8s ease-in-out infinite; }
  .sc.glow-red .sc-ic    { --glow-c: rgba(239, 68, 68, .8); animation: sb-glow 1.3s ease-in-out infinite; }
  .sc-ic.blink img, .sc-ic.blink > i { animation: sc-blink 1s ease-in-out infinite; }
  @keyframes sc-blink { 50% { opacity: .45; } }
  .sc-fill.shimmer { position: relative; overflow: hidden; }
  .sc-fill.orange { background: linear-gradient(90deg, var(--orange), color-mix(in srgb, var(--orange) 60%, #fff)); }
  .sc-fill.shimmer::after { content: ''; position: absolute; inset: 0; background: linear-gradient(90deg, transparent, rgba(255,255,255,.25), transparent);
    transform: translateX(-100%); animation: prog-shimmer 1.6s ease-in-out infinite; }
  .sc-busy { position: relative; overflow: hidden; color: var(--text); background: color-mix(in srgb, var(--orange) 16%, var(--bg-input)); opacity: 1 !important; }
  /* Кнопка-смуга: уся кнопка видима (фон + рамка), прогрес заливає її зсередини — без «хвоста»-риски праворуч. */
  .sc-busy.inst { min-width: 112px; justify-content: center; background: var(--hover); border-color: var(--border); isolation: isolate; }
  .sc-busy.inst::before { content: ''; position: absolute; inset: 0; width: var(--p); z-index: -1;
    background: color-mix(in srgb, var(--pcol) 55%, transparent); transition: width .45s cubic-bezier(.22, 1, .36, 1); }
  .sc-busy i { color: var(--orange); }
  /* Ракета під час запуску «злітає», а не крутиться. */
  .sc-busy i.fly { display: inline-block; animation: sc-fly 1.1s ease-in-out infinite; }
  @keyframes sc-fly { 0%, 100% { transform: translate(0, 0); } 50% { transform: translate(1.5px, -2.5px); } }
  .sc-busy.inst i { color: #fff; }
  @media (prefers-reduced-motion: reduce) { .sc .sc-ic, .sc-ic.blink img, .sc-ic.blink > i, .sc-fill.shimmer::after, .sc-busy i.fly { animation: none !important; } .sc-fill.indet { animation: none !important; } .sc { transition: border-color .2s; } .sc:hover { transform: none; } }
  .sc-offpill {
    display: inline-flex; align-items: center; gap: 4px; padding: 2px 7px; border-radius: 999px;
    font: 700 var(--fs-min)/1 var(--font-ui); white-space: nowrap; color: var(--text-dim);
    border: 1px solid var(--border); background: rgba(0, 0, 0, .35);
  }
  .sc-metrics.ghost { opacity: .4; }
</style>
