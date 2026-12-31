<script lang="ts">
  import '../launch/consoleWindow.css'
  import WindowButtons from '../ui/WindowButtons.svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { syncAppearance } from '../ui/theme.svelte'
  import { setLanguage } from '../i18n.svelte'
  import type { ServerView } from '../types'
  import { serverVisual } from './serverTargets'
  import ServerConsoleTab from './tabs/ServerConsoleTab.svelte'
  import ServerStatusBadge from './components/ServerStatusBadge.svelte'
  import Toasts from '../ui/Toasts.svelte'
  import ConfirmModal from '../ui/ConfirmModal.svelte'
  import { toast } from '../ui/toast.svelte'

  let { serverID = '' }: { serverID?: string } = $props()

  let srv = $state<ServerView | null>(null)
  let status = $state('stopped')

  const vis = $derived(serverVisual({
    core: srv?.core || '',
    color: srv?.color,
    launcherIconData: srv?.launcherIconData,
    icon: srv?.icon,
    iconData: srv?.iconData,
  }))
  const pcol = $derived(vis.color)

  $effect(() => {
    if (!serverID) return
    App.GetServer(serverID).then((s: any) => { srv = s }).catch(() => {})
    App.GetServerStatus(serverID).then((s: any) => { status = s?.status || 'stopped' }).catch(() => {})
    const off = on('server:status', (data: any) => {
      if (data?.serverId !== serverID) return
      status = data.status || 'stopped'
      if (data.lastError) toast(data.lastError, 'error')
    })
    return () => { off?.() }
  })

  $effect(() => {
    let off: (() => void) | undefined
    let dead = false
    syncAppearance().then(({ settings, off: o }) => {
      if (dead) { o(); return }
      off = o
      if (settings?.language) setLanguage(settings.language)
    })
    return () => { dead = true; off?.() }
  })

  function hideWindow() {
    App.HideServerConsoleWindowFor(serverID).catch(() => {})
  }
</script>

<div class="scw" style="--pcol:{pcol}">
  <div class="cw-head">
    <span class="cw-ic" class:has-img={!!vis.src}>{#if vis.src}<img src={vis.src} alt="" />{:else}<i class="ti {vis.ti || 'ti-server-2'}"></i>{/if}</span>
    <div class="cw-meta">
      <div class="cw-name"><span>{srv?.name ?? t('scw.title')}</span></div>
      <div class="cw-sub">
        <span><i class="ti ti-terminal-2"></i> {t('console.tab.console')}</span>
        {#if srv?.mcVersion}<span><i class="ti ti-cube"></i> {srv.mcVersion}</span>{/if}
        {#if srv?.port}<span><i class="ti ti-world"></i> :{srv.port}</span>{/if}
      </div>
    </div>
    <ServerStatusBadge {status} size="sm" />
    <WindowButtons onclose={hideWindow} closeTip={t('scw.close')} />
  </div>

  <div class="scw-body">
    {#if serverID}
      <ServerConsoleTab serverId={serverID} serverColor={pcol} standalone />
    {:else}
      <div class="scw-empty"><i class="ti ti-alert-triangle"></i> {t('scw.noServer')}</div>
    {/if}
  </div>
  <Toasts />
  <ConfirmModal />
</div>

<style>
  .scw { display: flex; flex-direction: column; flex: 1; width: 100%; height: 100vh; overflow: hidden; background: var(--bg-app); }
  .scw-body { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .scw-empty { display: flex; align-items: center; justify-content: center; gap: 8px; height: 100%; color: var(--text-mute); font-size: 13px; }
</style>
