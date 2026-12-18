<script lang="ts">
  import { t } from '../../i18n.svelte'
  import { tip as launcherTip } from '../../friends/tooltip'
  import { on, App } from '../../wails'
  import { toast, confirmDialog } from '../../ui/toast.svelte'
  import FriendAvatar from '../../friends/FriendAvatar.svelte'
  import { loadRoster } from '../rosterStore'
  import type { RosterPlayer, ServerPlayerPlaytime } from '../../types'

  let { serverId = '' }: { serverId?: string } = $props()

  let players = $state<RosterPlayer[]>([])
  let running = $state(false)
  let filter = $state<'all' | 'online' | 'op' | 'banned'>('all')
  let search = $state('')
  let busy = $state('')
  let times = $state(new Map<string, ServerPlayerPlaytime>())
  let timesFor = ''

  async function refreshTimes(id: string) {
    try {
      const list = (await App.GetServerPlayerPlaytimes(id)) ?? []
      if (id === serverId) times = new Map(list.map((p) => [p.name.toLowerCase(), p]))
    } catch { }
  }

  function fmtTime(sec: number): string {
    const mins = Math.floor(sec / 60)
    if (mins < 1) return '<1 хв'
    if (mins < 60) return `${mins} хв`
    const h = Math.floor(mins / 60)
    if (h < 24) return `${h} год ${mins % 60} хв`
    return `${Math.floor(h / 24)} д ${h % 24} год`
  }

  async function refresh(force = false) {
    if (!serverId) return
    if (timesFor !== serverId) { timesFor = serverId; times = new Map() }
    void refreshTimes(serverId)
    const r = await loadRoster(serverId, force)
    players = r.players ?? []
    running = r.running
  }

  $effect(() => {
    const id = serverId
    if (!id) return
    void refresh(true)
    const offs = [
      on('server:player', (e: any) => { if (e?.serverId === id) void refresh(true) }),
      on('server:roster', (e: any) => { if (e?.serverId === id) setTimeout(() => void refresh(true), 900) }),
    ]
    const iv = setInterval(() => void refresh(true), 20000)
    return () => { offs.forEach((o) => o()); clearInterval(iv) }
  })

  const counts = $derived({
    all: players.length,
    online: players.filter((p) => p.online).length,
    op: players.filter((p) => p.op).length,
    banned: players.filter((p) => p.banned).length,
  })
  const shown = $derived(players.filter((p) =>
    (filter === 'all' || (filter === 'online' && p.online) || (filter === 'op' && p.op) || (filter === 'banned' && p.banned)) &&
    (!search || p.name.toLowerCase().includes(search.toLowerCase()))))

  async function act(p: RosterPlayer, action: string) {
    if (busy) return
    if (action === 'ban' || action === 'kick') {
      const ok = await confirmDialog(t(action === 'ban' ? 'roster.banTitle' : 'roster.kickTitle', { name: p.name }), '', {
        confirmLabel: t(action === 'ban' ? 'roster.ban' : 'roster.kick'), cancelLabel: t('cancel'), danger: true,
      })
      if (!ok) return
    }
    busy = p.name + action
    try {
      await App.ServerPlayerAction(serverId, action, p.name, '')
      toast(t('roster.done'), 'success')
      if (!running) await refresh(true)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      busy = ''
    }
  }
</script>

<div class="srp">
  <div class="srp-tools">
    <div class="gc-seg" role="tablist">
      {#each ['all', 'online', 'op', 'banned'] as f (f)}
        <button class="fchip" class:active={filter === f} onclick={() => (filter = f as any)}>
          {t('roster.f.' + f)} <span class="fchip-n">{counts[f as keyof typeof counts]}</span>
        </button>
      {/each}
    </div>
    <div class="gc-search">
      <i class="ti ti-search"></i>
      <input aria-label={t('roster.search')} placeholder={t('roster.search')} bind:value={search} />
    </div>
  </div>
  {#if shown.length === 0}
    <p class="srp-empty">{t('roster.empty')}</p>
  {:else}
    <div class="srp-list">
      {#each shown as p (p.name)}
        {@const secs = times.get(p.name.toLowerCase())?.seconds ?? 0}
        <div class="srp-row">
          <FriendAvatar nickname={p.name} status={p.online ? 'online' : 'offline'} size={30} ring="status" />
          <span class="srp-name">{p.name}</span>
          {#if p.op}<span class="srp-badge op" use:launcherTip={t('roster.opHint', { level: p.opLevel ?? 4 })}><i class="ti ti-crown"></i> OP</span>{/if}
          {#if p.banned}<span class="srp-badge ban" use:launcherTip={p.reason || ''}><i class="ti ti-ban"></i> {t('roster.banned')}</span>{/if}
          <span class="srp-time" use:launcherTip={t('sps.playTime')}><i class="ti ti-clock-hour-4"></i> {secs > 0 ? fmtTime(secs) : '—'}</span>
          <span class="srp-acts">
            {#if p.op}
              <button class="btn btn-ghost btn-sm" disabled={!!busy} onclick={() => act(p, 'deop')}><i class="ti ti-crown-off"></i> {t('roster.deop')}</button>
            {:else if !p.banned}
              <button class="btn btn-ghost btn-sm" disabled={!!busy} onclick={() => act(p, 'op')}><i class="ti ti-crown"></i> {t('roster.op')}</button>
            {/if}
            {#if p.online && running}
              <button class="btn btn-ghost btn-sm" disabled={!!busy} onclick={() => act(p, 'kick')}><i class="ti ti-door-exit"></i> {t('roster.kick')}</button>
            {/if}
            {#if p.banned}
              <button class="btn btn-ghost btn-sm" disabled={!!busy} onclick={() => act(p, 'pardon')}><i class="ti ti-lock-open"></i> {t('roster.pardon')}</button>
            {:else}
              <button class="btn btn-ghost btn-sm danger" disabled={!!busy} onclick={() => act(p, 'ban')}><i class="ti ti-ban"></i> {t('roster.ban')}</button>
            {/if}
          </span>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .srp { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; padding: 12px 14px; }
  .gc-seg { display: inline-flex; gap: 2px; padding: 3px; border-radius: 10px; background: var(--bg-input); border: 1px solid var(--border); }
  .fchip { display: inline-flex; align-items: center; gap: 6px; padding: 6px 12px; border: 0; border-radius: 7px; background: transparent; color: var(--text-mute); font: 600 12px var(--font-ui); cursor: pointer; }
  .fchip:hover { color: var(--text); background: color-mix(in srgb, var(--text) 6%, transparent); }
  .fchip.active { background: var(--hover-strong); color: var(--text); box-shadow: inset 0 0 0 1px var(--border-hi); }
  .fchip-n { font: 400 var(--fs-min) var(--font-mono); opacity: .8; }
  .gc-search { flex: 1; min-width: 180px; max-width: 320px; display: flex; align-items: center; gap: 8px; padding: 8px 12px; border-radius: 10px; background: var(--bg-input); border: 1px solid var(--border); }
  .gc-search:focus-within { border-color: rgba(var(--orange-rgb), .55); box-shadow: 0 0 0 3px rgba(var(--orange-rgb), .12); }
  .gc-search i { font-size: 13px; color: var(--text-mute); }
  .gc-search input { width: 100%; background: none; border: 0; outline: 0; padding: 0; color: var(--text); font: 400 12px var(--font-ui); }
  .gc-search input::placeholder { color: var(--text-dim); }
  .srp-tools { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  .srp-empty { color: var(--text-dim); font-size: 12.5px; margin: 6px 2px; }
  .srp-list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 4px; padding-bottom: 8px; }
  .srp-row { display: flex; align-items: center; gap: 10px; padding: 6px 8px; border-radius: 10px; flex-shrink: 0; }
  .srp-row:hover { background: var(--hover); }
  .srp-name { font: 600 13px var(--font-ui); color: var(--text); }
  .srp-badge { display: inline-flex; align-items: center; gap: 3px; font: 700 10.5px var(--font-ui); padding: 2px 7px; border-radius: 999px; }
  .srp-badge.op { background: color-mix(in srgb, #f5b301 18%, transparent); color: #f5b301; }
  .srp-badge.ban { background: color-mix(in srgb, #ef4444 18%, transparent); color: #ef4444; }
  .srp-time { margin-left: auto; min-width: 96px; font: 500 11.5px var(--font-mono); color: var(--text-mute); white-space: nowrap; }
  .srp-acts { display: flex; gap: 4px; opacity: .85; }
  .srp-row:hover .srp-acts { opacity: 1; }
  .srp-acts .danger { color: var(--red, #ef4444); }
</style>
