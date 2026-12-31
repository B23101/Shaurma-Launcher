<script lang="ts">
  import { onMount } from 'svelte'
  import SCard from '../../settings/SCard.svelte'
  import '../../settings/settings.css'
  import { App, on } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { toast } from '../../ui/toast.svelte'
  import { tip as launcherTip } from '../../friends/tooltip'
  import { serverVisual } from '../serverTargets'
  import type { ServerView, RemoteServer } from '../../types'
  import { remote, remoteKey, remoteAct } from '../remoteServers.svelte'
  import { NetworkStore, netUi, type NetSection } from '../network/networkStore.svelte'
  import NetIcon from '../network/NetIcon.svelte'
  import NetServers from '../network/NetServers.svelte'
  import NetRouting from '../network/NetRouting.svelte'
  import NetPlayers from '../network/NetPlayers.svelte'
  import NetSettings from '../network/NetSettings.svelte'

  let {
    srv,
    onOpenServer = null,
    remoteServer = null,
  }: {
    srv: ServerView
    onOpenServer?: ((id: string) => void) | null
    remoteServer?: RemoteServer | null
  } = $props()

  const remoteMembers = $derived(remoteServer
    ? remote.servers.filter(r => r.ownerId === remoteServer.ownerId && r.network === remoteServer.id)
    : [])

  const proxyId = $derived(srv.id)
  const net = $derived(new NetworkStore(proxyId))

  $effect(() => {
    if (remoteServer) return
    const n = net
    void n.load().then(() => n.diagnose())
    void n.loadServers()
  })

  // Статуси й гравці приходять пачками — перечитуємо раз на пачку.
  let timer: ReturnType<typeof setTimeout> | undefined
  function refresh(diagnose: boolean) {
    clearTimeout(timer)
    timer = setTimeout(() => { void net.load(); if (diagnose) void net.diagnose() }, 300)
  }
  onMount(() => {
    if (remoteServer) return
    const offs = [
      on('server:status', (d: any) => {
        const v = net.view
        if (!v) return
        if (d?.serverId === v.proxyServerId) v.proxyStatus = d.status
        const m = v.members.find(x => x.serverId === d?.serverId)
        if (m) m.status = d.status
        if (m || d?.serverId === v.proxyServerId) refresh(d.status === 'running' || d.status === 'stopped' || d.status === 'crashed')
      }),
      on('server:player', () => refresh(false)),
    ]
    return () => { clearTimeout(timer); offs.forEach(off => off()) }
  })

  const proxyStatus = $derived(net.view?.proxyStatus || 'stopped')
  const anyUp = $derived(proxyStatus !== 'stopped' && proxyStatus !== 'crashed' && proxyStatus !== 'error' || net.runningCount > 0)
  const allUp = $derived(proxyStatus === 'running' && net.members.every(m => m.status === 'running' || !m.autoStart))
  const address = $derived(`127.0.0.1:${net.view?.proxyPort ?? srv.port}`)

  const sections = $derived<{ id: NetSection; icon: string; label: string; count?: number }[]>([
    { id: 'servers', icon: 'ti-server-2', label: t('proxy.sec.servers'), count: net.nodes.length },
    { id: 'routing', icon: 'ti-door-enter', label: t('proxy.sec.routing') },
    { id: 'players', icon: 'ti-users', label: t('proxy.sec.players'), count: net.view?.players.length },
    { id: 'settings', icon: 'ti-adjustments-horizontal', label: t('proxy.sec.settings') },
  ])

  async function power(fn: () => Promise<void>, done: string) {
    net.power = true
    try { await fn(); toast(done, 'success') } catch (e: any) { toast(String(e?.message ?? e), 'error') }
    net.power = false
    void net.load()
  }
  async function restartAll() {
    net.restarting = '*'
    try { await App.NetworkRestart(proxyId, ''); toast(t('proxy.restartedAll'), 'success') }
    catch (e: any) { toast(String(e?.message ?? e), 'error') }
    net.restarting = ''
    void net.load()
  }
  async function repair() {
    net.repairing = true
    try { await App.NetworkRepair(proxyId); toast(t('proxy.repaired'), 'success') } catch (e: any) { toast(String(e?.message ?? e), 'error') }
    net.repairing = false
    await net.load()
    void net.diagnose()
  }
  async function copyAddress() {
    try { await App.CopyToClipboard(address); toast(t('proxy.addressCopied'), 'success') } catch { }
  }

  let showIssues = $state(false)
  const errors = $derived(net.issues.filter(i => i.level === 'error').length)
  const fixable = $derived(net.issues.some(i => i.fixable))
</script>

{#if remoteServer}
<div class="px">
  <SCard icon="ti-server-2" title={t('proxy.members')} desc={t('proxy.remoteDesc')}>
    {#each remoteMembers as m (m.id)}
      {@const v = serverVisual({ core: (m.core ?? '').toLowerCase(), color: m.color, icon: m.icon, launcherIconData: m.img })}
      {@const ms = m.ownerOnline ? m.state || 'stopped' : 'stopped'}
      {@const mbusy = !!remote.pending[remoteKey(m)]}
      <div class="st-row">
        <NetIcon visual={v} status={ms} size={34} />
        <div class="st-row-text">
          <div class="st-row-name">{m.name}</div>
          <div class="st-row-hint">{m.core}{#if m.p2p && m.p2pAddr} · {m.p2pAddr}{/if}</div>
        </div>
        <div class="st-row-ctl">
          <span class="st-tag" class:ok={ms === 'running'}>{t('servers.status.' + ms)}</span>
          {#if ms === 'running' && m.canStop}
            <button class="btn btn-ghost btn-sm" disabled={mbusy || !m.ownerOnline} onclick={() => remoteAct(m, 'stop')}><i class="ti ti-player-stop"></i> {t('servers.actions.stop')}</button>
          {:else if (ms === 'stopped' || ms === 'crashed' || ms === 'error') && m.canStart}
            <button class="btn btn-primary btn-sm" disabled={mbusy || !m.ownerOnline} onclick={() => remoteAct(m, 'start')}><i class="ti ti-player-play"></i> {t('servers.actions.start')}</button>
          {/if}
        </div>
      </div>
    {:else}
      <div class="st-pad"><div class="st-note"><i class="ti ti-info-circle"></i><span>{t('proxy.remoteEmpty')}</span></div></div>
    {/each}
  </SCard>
</div>
{:else}
<div class="px">
  <section class="st-card px-top">
    <div class="px-state">
      <span class="px-ic" class:on={proxyStatus === 'running'}><i class="ti ti-topology-star-3"></i></span>
      <div class="px-info">
        <button type="button" class="px-addr" onclick={copyAddress} use:launcherTip={t('proxy.addressCopy')}>{address} <i class="ti ti-copy"></i></button>
        <div class="px-sub">
          <span class="px-status" class:on={proxyStatus === 'running'}>{t('servers.status.' + proxyStatus)}</span>
          <span>{t('proxy.membersRunning', { n: net.runningCount, total: net.members.length })}</span>
        </div>
      </div>
      <div class="px-acts">
        {#if net.runningCount > 0}
          <button class="btn btn-ghost btn-sm" onclick={restartAll} disabled={net.power || !!net.restarting} use:launcherTip={t('proxy.restartAllHint')}>
            <i class="ti {net.restarting === '*' ? 'ti-loader spin' : 'ti-refresh'}"></i> {t('proxy.restartAll')}
          </button>
        {/if}
        {#if anyUp}
          <button class="btn btn-ghost btn-sm" onclick={() => power(() => App.NetworkStop(proxyId), t('proxy.stopped'))} disabled={net.power || !!net.restarting}>
            <i class="ti {net.power ? 'ti-loader spin' : 'ti-player-stop'}"></i> {t('proxy.stop')}
          </button>
        {/if}
        {#if !allUp}
          <button class="btn btn-primary btn-sm" onclick={() => power(() => App.NetworkStart(proxyId), t('proxy.started'))} disabled={net.power || !!net.restarting || net.nodes.length === 0}>
            <i class="ti {net.power ? 'ti-loader spin' : 'ti-player-play'}"></i> {anyUp ? t('proxy.startRest') : t('proxy.start')}
          </button>
        {/if}
      </div>
    </div>
    {#if net.issues.length > 0 || net.hidden.length > 0}
      <div class="px-warn" class:bad={errors > 0}>
        <button type="button" class="px-warn-head" aria-expanded={showIssues} onclick={() => (showIssues = !showIssues)}>
          <i class="ti {net.issues.length ? 'ti-alert-triangle' : 'ti-eye-off'}"></i> <span>{net.issues.length ? t('proxy.issues', { n: net.issues.length }) : t('proxy.hidden', { n: net.hidden.length })}</span> <i class="ti ti-chevron-down px-chev" class:open={showIssues}></i>
        </button>
        {#if fixable}
          <button class="btn btn-ghost btn-sm" onclick={repair} disabled={net.repairing}><i class="ti {net.repairing ? 'ti-loader spin' : 'ti-tool'}"></i> {t('proxy.repair')}</button>
        {/if}
      </div>
      {#if showIssues}
        <ul class="px-issues">
          {#each [...net.issues, ...net.hidden] as it, i (i)}
            <li class={it.level} class:off={it.ignored}>
              <div><b>{it.title}</b>{#if it.detail}<span>{it.detail}</span>{/if}</div>
              {#if it.level === 'warn'}
                <button type="button" class="btn btn-ghost btn-sm" onclick={() => net.ignore(it.key, !it.ignored)}>
                  <i class="ti {it.ignored ? 'ti-eye' : 'ti-eye-off'}"></i> {t(it.ignored ? 'proxy.unignore' : 'servers.preflight.ignore')}
                </button>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  </section>

  <div class="st-seg labeled px-tabs" role="tablist" aria-label={t('proxy.tab')}>
    {#each sections as s (s.id)}
      <button type="button" role="tab" class:on={netUi.section === s.id} aria-selected={netUi.section === s.id} onclick={() => (netUi.section = s.id)}>
        <i class="ti {s.icon}"></i> {s.label}{#if s.count}<span class="px-n">{s.count}</span>{/if}
        {#if s.id === 'settings' && net.dirty}<span class="px-dirty" aria-label={t('proxy.unsaved')}></span>{/if}
      </button>
    {/each}
  </div>

  {#key netUi.section}
    <div class="px-panel st-panel" role="tabpanel">
      {#if netUi.section === 'servers'}<NetServers {net} {onOpenServer} />
      {:else if netUi.section === 'routing'}<NetRouting {net} />
      {:else if netUi.section === 'players'}<NetPlayers {net} />
      {:else}<NetSettings {net} iconData={srv.iconData} />{/if}
    </div>
  {/key}
</div>
{/if}

<style>
  .px, .px-panel { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
  .px { padding: 2px 2px 24px; }
  .px :global(.st-card) { margin: 0; }
  .px-state { display: flex; align-items: center; gap: 16px; padding: 18px 20px; flex-wrap: wrap; }
  .px-ic {
    width: 48px; height: 48px; flex: none; border-radius: 14px; display: flex; align-items: center; justify-content: center;
    font-size: 24px; background: var(--hover-strong); color: var(--text-mute); transition: background .2s, color .2s;
  }
  .px-ic.on { background: rgba(16, 185, 129, .14); color: var(--green); }
  .px-info { flex: 1; min-width: 200px; }
  .px-addr { border: 0; padding: 0; background: none; color: var(--text); font: 700 17px var(--font-mono); cursor: pointer; }
  .px-addr i { font-size: 14px; color: var(--text-dim); }
  .px-addr:hover i { color: var(--orange); }
  .px-sub { display: flex; gap: 14px; margin-top: 4px; font-size: 12.5px; color: var(--text-mute); }
  .px-status.on { color: var(--green); font-weight: 600; }
  .px-acts { display: flex; gap: 8px; flex-wrap: wrap; }
  .px-warn { display: flex; align-items: center; gap: 10px; padding: 6px 20px; min-height: 46px; box-sizing: border-box; border-top: 1px solid var(--border); --w: var(--yellow); }
  .px-warn.bad { --w: var(--red); }
  .px-warn-head { flex: 1; display: flex; align-items: center; gap: 8px; border: 0; padding: 6px 0; background: none; color: var(--text); font: 600 13px var(--font-ui); cursor: pointer; }
  .px-warn-head > i:first-child { color: var(--w); font-size: 16px; }
  .px-chev { color: var(--text-dim); transition: transform .16s; }
  .px-chev.open { transform: rotate(180deg); }
  .px-issues { list-style: none; margin: 0; padding: 0 20px 14px 44px; display: flex; flex-direction: column; gap: 10px; }
  .px-issues li { display: flex; align-items: center; justify-content: space-between; gap: 12px; font-size: 12.5px; }
  .px-issues li > div { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .px-issues li > .btn { flex: none; }
  .px-issues li.off > div { opacity: .55; }
  .px-issues li::before { content: ''; position: absolute; width: 7px; height: 7px; margin: 0 0 0 -18px; border-radius: 50%; background: var(--yellow); }
  .px-issues li.error::before { background: var(--red); }
  .px-issues span { color: var(--text-mute); }
  .px-tabs { align-self: flex-start; max-width: 100%; overflow-x: auto; box-sizing: border-box; }
  .px-n { font: 700 11px var(--font-mono); opacity: .7; }
  .px-dirty { width: 7px; height: 7px; border-radius: 50%; background: var(--orange); }
</style>
