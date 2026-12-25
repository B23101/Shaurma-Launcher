<script lang="ts">
  import { slide } from 'svelte/transition'
  import { App } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { toast, confirmDialog } from '../../ui/toast.svelte'
  import { tip as launcherTip } from '../../friends/tooltip'
  import NumberInput from '../../ui/NumberInput.svelte'
  import UiModal from '../../ui/UiModal.svelte'
  import { coreName } from '../serverTargets'
  import type { NetworkMemberView } from '../../types'
  import type { NetworkStore } from './networkStore.svelte'
  import NetIcon from './NetIcon.svelte'

  let { net, onOpenServer = null }: { net: NetworkStore; onOpenServer?: ((id: string) => void) | null } = $props()

  let openId = $state('')
  let powerBusy = $state<Record<string, boolean>>({})
  let adding = $state(false)
  let extAlias = $state('')
  let extAddr = $state('')
  let cloneOf = $state<NetworkMemberView | null>(null)
  let cloneName = $state('')
  let cloning = $state(false)

  const external = $derived(net.view?.external ?? [])
  const entryNo = (alias: string) => (net.view?.try ?? []).indexOf(alias) + 1
  const hostsOf = (alias: string) => (net.view?.hosts ?? []).filter(h => h.servers[0] === alias).map(h => h.host)
  const isUp = (m: NetworkMemberView) => m.status === 'running'
  const isMid = (m: NetworkMemberView) => m.status === 'starting' || m.status === 'stopping' || m.status === 'installing'

  async function power(m: NetworkMemberView) {
    powerBusy[m.serverId] = true
    try { await (isUp(m) ? App.StopServer(m.serverId, true) : App.StartServer(m.serverId)) }
    catch (e: any) { toast(String(e?.message ?? e), 'error') }
    powerBusy[m.serverId] = false
    void net.load()
  }

  async function restart(m: NetworkMemberView) {
    net.restarting = m.serverId
    try { await App.NetworkRestart(net.proxyId, m.serverId); toast(t('proxy.restarted', { name: m.name }), 'success') }
    catch (e: any) { toast(String(e?.message ?? e), 'error') }
    net.restarting = ''
    void net.load()
  }

  async function remove(m: NetworkMemberView) {
    if (!(await confirmDialog(t('proxy.removeTitle', { name: m.name }), t('proxy.removeBody'), { confirmLabel: t('proxy.remove'), cancelLabel: t('proxy.reset') }))) return
    if (await net.patchMember(m.serverId, { inNetwork: false })) openId = ''
  }

  async function add(id: string) {
    adding = false
    if (await net.patchMember(id, { inNetwork: true, order: net.members.length + 1 })) openId = id
  }

  async function addExternal(e: SubmitEvent) {
    e.preventDefault()
    const list = [...external, { alias: extAlias.trim(), address: extAddr.trim(), inTry: false }]
    if (await net.save(() => App.NetworkSaveExternal(net.proxyId, $state.snapshot(list)))) { extAlias = extAddr = ''; adding = false }
  }
  function saveExternal(list: typeof external) {
    return net.save(() => App.NetworkSaveExternal(net.proxyId, $state.snapshot(list)))
  }

  function askClone(m: NetworkMemberView) { cloneOf = m; cloneName = `${m.name.replace(/[\s_-]+v?\d+\.\d+(\.\d+)?$/, '')} 2` }
  async function clone(e: SubmitEvent) {
    e.preventDefault()
    if (!cloneOf) return
    cloning = true
    const id = cloneOf.serverId
    const ok = await net.save(() => App.NetworkClone(net.proxyId, id, cloneName))
    cloning = false
    if (ok) { toast(t('proxy.cloned'), 'success'); cloneOf = null; void net.loadServers() }
  }

  function commit(e: Event, was: string, save: (v: string) => Promise<boolean>) {
    const el = e.currentTarget as HTMLInputElement
    const v = el.value.trim()
    if (v !== was) void save(v).then(ok => { if (!ok) el.value = was })
  }
</script>

<div class="st-card">
  <div class="st-card-body ns-list">
    {#each net.members as m, i (m.serverId)}
      {@const open = openId === m.serverId}
      {@const no = entryNo(m.alias)}
      <div class="ns" class:open>
        <div class="ns-row">
          <button type="button" class="ns-main" aria-expanded={open} onclick={() => (openId = open ? '' : m.serverId)}>
            <NetIcon visual={net.visual(m)} status={m.status || 'stopped'} />
            <span class="ns-text">
              <span class="ns-name">{m.name}</span>
              <span class="ns-sub">
                <span class="ns-alias">{m.alias}</span>
                <span>{coreName({ core: m.core })} {m.mcVersion}</span>
                {#if isUp(m)}<span>{t('proxy.playersN', { n: m.players.length })}</span>{/if}
              </span>
            </span>
            <span class="ns-tags">
              {#if !m.forwarding}<span class="st-tag bad">{t('proxy.fwdNone')}</span>{/if}
              {#each hostsOf(m.alias) as h (h)}<span class="st-tag ns-host"><i class="ti ti-world"></i> {h}</span>{/each}
              {#if no}<span class="st-tag on">{t('proxy.entryN', { n: no })}</span>{/if}
            </span>
            <i class="ti ti-chevron-down ns-chev"></i>
          </button>
          <button type="button" class="st-iconbtn" onclick={() => power(m)} disabled={powerBusy[m.serverId] || isMid(m) || !!net.restarting}
                  aria-label={isUp(m) ? t('servers.actions.stop') : t('servers.actions.start')} use:launcherTip={isUp(m) ? t('servers.actions.stop') : t('servers.actions.start')}>
            <i class="ti {isMid(m) || powerBusy[m.serverId] ? 'ti-loader spin' : isUp(m) ? 'ti-player-stop' : 'ti-player-play'}"></i>
          </button>
        </div>

        {#if open}
          <div class="ns-body" transition:slide={{ duration: 160 }}>
            <div class="st-row">
              <div class="st-row-text"><div class="st-row-name">{t('proxy.alias')}</div><div class="st-row-hint">{t('proxy.aliasCmd', { name: m.alias })}</div></div>
              <div class="st-row-ctl"><input class="st-input mono" style="width:200px" value={m.alias} maxlength="32" spellcheck="false" disabled={net.busy}
                onchange={(e) => commit(e, m.alias, v => net.patchMember(m.serverId, { alias: v }))} aria-label={t('proxy.alias')} /></div>
            </div>
            <div class="st-row">
              <div class="st-row-text"><div class="st-row-name">{t('proxy.autoStart')}</div></div>
              <div class="st-row-ctl">
                {#if m.autoStart}
                  <span class="st-unit">{t('proxy.delay')}</span>
                  <NumberInput style="width:84px" class="st-input num mono" min="0" max="600" value={m.delaySec} disabled={net.busy}
                    onchange={(e) => commit(e, String(m.delaySec), v => net.patchMember(m.serverId, { delaySec: Math.max(0, Math.min(600, Math.round(Number(v) || 0))) }))} aria-label={t('proxy.delay')} />
                  <span class="st-unit">{t('proxy.sec')}</span>
                {/if}
                <button type="button" class="st-switch" class:on={m.autoStart} role="switch" aria-checked={m.autoStart} aria-label={t('proxy.autoStart')} disabled={net.busy}
                  onclick={() => net.patchMember(m.serverId, { autoStart: !m.autoStart })}></button>
              </div>
            </div>
            <div class="st-row">
              <div class="st-row-text"><div class="st-row-name">{t('proxy.startsNetwork')}</div></div>
              <div class="st-row-ctl"><button type="button" class="st-switch" class:on={m.startsNetwork} role="switch" aria-checked={m.startsNetwork} aria-label={t('proxy.startsNetwork')} disabled={net.busy}
                onclick={() => net.patchMember(m.serverId, { startsNetwork: !m.startsNetwork })}></button></div>
            </div>
            {#if net.members.length > 1}
              <div class="st-row">
                <div class="st-row-text"><div class="st-row-name">{t('proxy.startOrder')}</div></div>
                <div class="st-row-ctl">
                  <span class="st-unit">{t('proxy.orderOf', { n: i + 1, total: net.members.length })}</span>
                  <button type="button" class="st-iconbtn" onclick={() => net.moveMember(m.serverId, -1)} disabled={net.busy || i === 0} aria-label={t('proxy.earlier')} use:launcherTip={t('proxy.earlier')}><i class="ti ti-arrow-up"></i></button>
                  <button type="button" class="st-iconbtn" onclick={() => net.moveMember(m.serverId, 1)} disabled={net.busy || i === net.members.length - 1} aria-label={t('proxy.later')} use:launcherTip={t('proxy.later')}><i class="ti ti-arrow-down"></i></button>
                </div>
              </div>
            {/if}
            <div class="ns-acts">
              {#if onOpenServer}<button type="button" class="btn btn-ghost btn-sm" onclick={() => onOpenServer?.(m.serverId)}><i class="ti ti-external-link"></i> {t('proxy.open')}</button>{/if}
              {#if isUp(m)}
                <button type="button" class="btn btn-ghost btn-sm" onclick={() => restart(m)} disabled={!!net.restarting} use:launcherTip={t('proxy.restartHint')}>
                  <i class="ti {net.restarting === m.serverId ? 'ti-loader spin' : 'ti-refresh'}"></i> {t('proxy.restart')}
                </button>
              {:else}
                <button type="button" class="btn btn-ghost btn-sm" onclick={() => askClone(m)} disabled={net.busy || isMid(m)}><i class="ti ti-copy"></i> {t('proxy.clone')}</button>
              {/if}
              <button type="button" class="btn btn-ghost btn-sm ns-del" onclick={() => remove(m)} disabled={net.busy}><i class="ti ti-unlink"></i> {t('proxy.remove')}</button>
            </div>
          </div>
        {/if}
      </div>
    {/each}

    {#each external as ex, i (ex.alias)}
      {@const no = entryNo(ex.alias)}
      <div class="ns-row ns-ext">
        <NetIcon visual={net.visual()} />
        <span class="ns-text">
          <span class="ns-name">{ex.alias}</span>
          <span class="ns-sub">{t('proxy.external')}</span>
        </span>
        {#if no}<span class="st-tag on">{t('proxy.entryN', { n: no })}</span>{/if}
        <input class="st-input mono ns-addr" value={ex.address} spellcheck="false" disabled={net.busy} aria-label={t('proxy.externalAddr')}
          onchange={(e) => commit(e, ex.address, v => saveExternal(external.map((x, j) => (j === i ? { ...x, address: v } : x))))} />
        <button type="button" class="st-iconbtn danger" onclick={() => saveExternal(external.filter((_, j) => j !== i))} disabled={net.busy}
                aria-label={t('proxy.remove')} use:launcherTip={t('proxy.remove')}><i class="ti ti-unlink"></i></button>
      </div>
    {/each}

    {#if net.view && net.nodes.length === 0}
      <div class="st-empty"><i class="ti ti-topology-star-3"></i><b>{t('proxy.emptyTitle')}</b><span>{t('proxy.empty')}</span></div>
    {/if}
    <button type="button" class="ns-add" onclick={() => (adding = true)} disabled={net.busy}><i class="ti ti-plus"></i> {t('proxy.add')}</button>
  </div>
</div>

{#if adding}
  <UiModal open title={t('proxy.add')} icon="ti-server-2" size="md" onclose={() => (adding = false)}>
    <div class="ns-pick">
      {#each net.candidates as c (c.serverId)}
        <button type="button" class="ns-pickrow" disabled={net.busy} onclick={() => add(c.serverId)}>
          <NetIcon visual={net.visual(c)} size={34} />
          <span class="ns-text"><span class="ns-name">{c.name}</span><span class="ns-sub">{coreName({ core: c.core })} {c.mcVersion}{c.forwarding ? '' : ' · ' + t('proxy.fwdNone')}</span></span>
          <i class="ti ti-plus"></i>
        </button>
      {:else}
        <div class="st-note"><i class="ti ti-info-circle"></i><span>{t('proxy.noCandidates')}</span></div>
      {/each}
      <form class="ns-extform" onsubmit={addExternal}>
        <div class="st-row-name">{t('proxy.addExternal')}</div>
        <div class="ns-extrow">
          <input class="st-input mono" placeholder={t('proxy.alias')} bind:value={extAlias} maxlength="32" spellcheck="false" aria-label={t('proxy.alias')} />
          <input class="st-input mono" placeholder="192.168.1.10:25565" bind:value={extAddr} spellcheck="false" aria-label={t('proxy.externalAddr')} />
          <button class="btn btn-primary btn-sm" disabled={net.busy || !extAlias.trim() || !extAddr.trim()}>{t('proxy.addShort')}</button>
        </div>
        <div class="st-row-hint">{t('proxy.addExternalHint')}</div>
      </form>
    </div>
  </UiModal>
{/if}

{#if cloneOf}
  <UiModal open title={t('proxy.cloneTitle', { name: cloneOf.name })} icon="ti-copy" size="sm" locked={cloning} onclose={() => (cloneOf = null)}>
    <form class="ns-pick" onsubmit={clone}>
      <input class="st-input grow" bind:value={cloneName} maxlength="64" disabled={cloning} aria-label={t('servers.settings.name')} />
      <div class="st-row-hint">{t('proxy.cloneHint')}</div>
      <button class="btn btn-primary" disabled={cloning || !cloneName.trim()}><i class="ti {cloning ? 'ti-loader spin' : 'ti-copy'}"></i> {t('proxy.clone')}</button>
    </form>
  </UiModal>
{/if}

<style>
  .st-card { margin: 0; overflow: hidden; }
  .ns-list { border-top: 0; }
  .ns-row { display: flex; align-items: center; gap: 12px; padding: 0 16px 0 0; transition: background .15s; }
  .ns-row:hover, .ns.open > .ns-row { background: rgba(127, 127, 127, .045); }
  .ns-main {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 14px; padding: 13px 0 13px 18px;
    border: 0; background: transparent; color: inherit; font: inherit; text-align: left; cursor: pointer;
  }
  .ns-main:focus-visible, .ns-add:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; border-radius: 10px; }
  .ns-text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  .ns-name { font-size: 14px; font-weight: 650; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ns-sub { display: flex; gap: 10px; font-size: 12px; color: var(--text-mute); white-space: nowrap; overflow: hidden; }
  .ns-alias { font-family: var(--font-mono); color: var(--text); opacity: .8; }
  .ns-tags { display: flex; gap: 6px; flex-wrap: wrap; justify-content: flex-end; min-width: 0; }
  .ns-host { max-width: 210px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ns-chev { color: var(--text-dim); font-size: 16px; transition: transform .16s; flex: none; }
  .ns.open .ns-chev { transform: rotate(180deg); }
  .ns-body { background: rgba(127, 127, 127, .03); border-top: 1px solid var(--border); }
  .ns-body .st-row { padding: 8px 18px 8px 70px; min-height: 50px; }
  .ns-acts { display: flex; flex-wrap: wrap; gap: 8px; padding: 10px 18px 16px 70px; }
  .ns-del { margin-left: auto; }
  .ns-del:hover:not(:disabled) { color: var(--red); }
  .ns-ext { padding: 12px 16px 12px 18px; gap: 14px; }
  .ns-addr { width: 200px; }
  .ns-add {
    display: flex; align-items: center; justify-content: center; gap: 8px; width: 100%; padding: 14px;
    border: 0; background: transparent; color: var(--orange); font: 600 13px var(--font-ui); cursor: pointer; transition: background .15s;
  }
  .ns-add:hover:not(:disabled) { background: rgba(var(--orange-rgb), .07); }
  .ns-pick { display: flex; flex-direction: column; gap: 8px; }
  .ns-pickrow {
    display: flex; align-items: center; gap: 12px; padding: 10px 14px; text-align: left; cursor: pointer; font: inherit; color: inherit;
    border-radius: 12px; border: 1px solid var(--border); background: var(--bg-input); transition: border-color .15s;
  }
  .ns-pickrow:hover:not(:disabled) { border-color: rgba(var(--orange-rgb), .55); }
  .ns-extform { display: flex; flex-direction: column; gap: 8px; padding-top: 14px; margin-top: 6px; border-top: 1px solid var(--border); }
  .ns-extrow { display: flex; gap: 8px; flex-wrap: wrap; }
  .ns-extrow input { flex: 1; min-width: 130px; }
  @media (max-width: 760px) {
    .ns-body .st-row, .ns-acts { padding-left: 18px; }
    .ns-tags .ns-host { display: none; }
    .ns-ext { flex-wrap: wrap; }
  }
</style>
