<script lang="ts">
  import { App } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { toast } from '../../ui/toast.svelte'
  import FriendAvatar from '../../friends/FriendAvatar.svelte'
  import SCard from '../../settings/SCard.svelte'
  import StSelect from '../../ui/StSelect.svelte'
  import type { NetworkStore } from './networkStore.svelte'
  import NetIcon from './NetIcon.svelte'

  let { net }: { net: NetworkStore } = $props()

  let text = $state('')
  let cmd = $state('')
  let busy = $state(false)

  const up = $derived(net.view?.proxyStatus === 'running')
  const targets = $derived(net.nodes.filter(n => !n.member || n.member.status === 'running'))
  const opts = (skip = '') => targets.filter(n => n.alias !== skip).map(n => ({ value: n.alias, label: n.name }))
  const groups = $derived.by(() => {
    const seen = new Set(net.members.flatMap(m => m.players))
    const list = net.members.filter(m => m.players.length > 0).map(m => ({ alias: m.alias, name: m.name, member: m as typeof m | undefined, players: m.players }))
    const other = (net.view?.players ?? []).filter(p => !seen.has(p))
    if (other.length > 0) list.push({ alias: '', name: t('proxy.playersOther'), member: undefined, players: other })
    return list
  })

  async function act(fn: () => Promise<unknown>, done?: (r: any) => string) {
    busy = true
    let ok = true
    try { const r = await fn(); if (done) toast(done(r), 'success') }
    catch (e: any) { ok = false; toast(String(e?.message ?? e), 'error') }
    busy = false
    return ok
  }
  const send = (player: string, alias: string) => act(() => App.NetworkSend(net.proxyId, player, alias))
  async function say(e: SubmitEvent) {
    e.preventDefault()
    if (await act(() => App.NetworkMessage(net.proxyId, text), n => t('proxy.sentTo', { n }))) text = ''
  }
  async function run(e: SubmitEvent) {
    e.preventDefault()
    if (await act(() => App.NetworkCommand(net.proxyId, cmd), n => t('proxy.sentTo', { n }))) cmd = ''
  }
</script>

<SCard icon="ti-speakerphone" title={t('proxy.everywhere')}>
  <form class="st-row" onsubmit={say}>
    <div class="st-row-text"><div class="st-row-name">{t('proxy.say')}</div></div>
    <div class="st-row-ctl np-ctl">
      <input class="st-input grow" bind:value={text} maxlength="256" placeholder={t('proxy.sayPh')} aria-label={t('proxy.say')} disabled={net.runningCount === 0} />
      <button class="btn btn-primary btn-sm" disabled={busy || !text.trim() || net.runningCount === 0}>{t('proxy.sayBtn')}</button>
    </div>
  </form>
  <form class="st-row" onsubmit={run}>
    <div class="st-row-text"><div class="st-row-name">{t('proxy.cmd')}</div></div>
    <div class="st-row-ctl np-ctl">
      <input class="st-input mono grow" bind:value={cmd} placeholder="whitelist add Steve" spellcheck="false" aria-label={t('proxy.cmd')} disabled={net.runningCount === 0} />
      <button class="btn btn-ghost btn-sm" disabled={busy || !cmd.trim() || net.runningCount === 0}>{t('proxy.cmdBtn')}</button>
    </div>
  </form>
  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name">{t('proxy.sendAll')}</div></div>
    <div class="st-row-ctl"><StSelect value="" options={opts()} placeholder={t('proxy.sendTo')} ariaLabel={t('proxy.sendAll')} disabled={busy || !up || groups.length === 0} onchange={(v) => send('all', v)} /></div>
  </div>
</SCard>

{#each groups as g (g.alias)}
  <section class="st-card">
    <header class="np-head">
      <NetIcon visual={net.visual(g.member)} size={28} />
      <h3>{g.name}</h3>
      <span class="st-tag">{g.players.length}</span>
    </header>
    <div class="st-card-body">
      {#each g.players as p (p)}
        <div class="np-player">
          <FriendAvatar nickname={p} status="online" size={30} ring="status" />
          <span class="np-nick">{p}</span>
          <StSelect value="" options={opts(g.alias)} placeholder={t('proxy.sendTo')} ariaLabel={t('proxy.sendPlayer', { name: p })} disabled={busy || !up || opts(g.alias).length === 0} minWidth="180px" onchange={(v) => send(p, v)} />
        </div>
      {/each}
    </div>
  </section>
{:else}
  <div class="st-card"><div class="st-empty"><i class="ti ti-users"></i><b>{up ? t('proxy.nobody') : t('proxy.proxyDown')}</b></div></div>
{/each}

<style>
  .np-ctl { width: 60%; }
  .np-head { display: flex; align-items: center; gap: 11px; padding: 12px 20px; }
  .np-head h3 { margin: 0; font-size: 14px; font-weight: 700; }
  .np-player { display: flex; align-items: center; gap: 12px; padding: 9px 20px; }
  .np-nick { flex: 1; min-width: 0; font-size: 13.5px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; }
  .st-card { margin: 0; }
  @media (max-width: 640px) { .np-ctl { width: 100%; } }
</style>
