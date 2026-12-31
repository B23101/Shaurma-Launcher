<script lang="ts">
  // «З'єднання»: пінг до сервера Шаурми, чи працює P2P, хто під'єднаний і чому не вийшло зайти.
  import { fly } from 'svelte/transition'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { tp } from '../settings/nav'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import Portal from '../ui/Portal.svelte'
  import '../settings/settings.css'
  import type { ConnectionState, JoinAttempt } from '../types'

  let { onenable = null }: { onenable?: (() => void) | null } = $props()

  const EVERY = 15_000
  const EVERY_OPEN = 3_000

  let data = $state.raw<ConnectionState | null>(null)
  let open = $state(false)
  let checking = $state(false)
  let shown = $state('') // розгорнута спроба входу
  let btn = $state<HTMLButtonElement | null>(null)
  let pop = $state<HTMLDivElement | null>(null)
  let pos = $state({ top: 0, right: 0 })

  let asking = false
  async function load() {
    if (asking) return
    asking = true
    try { data = await App.GetConnectionState(open) } catch { /* наступний вимір спробує знову */ } finally { asking = false }
  }
  $effect(() => {
    void load()
    const id = setInterval(() => { if (!document.hidden) void load() }, open ? EVERY_OPEN : EVERY)
    return () => clearInterval(id)
  })
  $effect(() => on('connection:changed', () => void load()))

  const server = $derived(data?.server)
  const p2p = $derived(data?.p2p)
  const link = $derived(server?.state ?? 'unknown')
  const TONE: Record<string, string> = { good: 'ok', fair: 'warn', poor: 'warn', down: 'bad', unknown: '' }
  // Чим більший пінг, тим менше дужок і тим вони червоніші; втрати пакетів забирають ще одну.
  const arcs = $derived.by(() => {
    if (!server || link === 'unknown') return 0
    const ms = server.pingMs, n = ms < 90 ? 4 : ms < 160 ? 3 : ms < 260 ? 2 : 1
    return Math.max(1, server.lossPct >= 10 ? n - 1 : n)
  })
  // Колір плавно йде від зеленого через жовтий до червоного кольорами теми.
  const tint = $derived.by(() => {
    if (link === 'down') return 'var(--red)'
    const bad = Math.max(0, Math.min(1, ((server?.pingMs ?? 0) + (server?.lossPct ?? 0) * 6 - 60) / 220))
    return bad < 0.5 ? `color-mix(in srgb, var(--yellow) ${Math.round(bad * 200)}%, var(--green))` : `color-mix(in srgb, var(--red) ${Math.round(bad * 200 - 100)}%, var(--yellow))`
  })

  // Не вийшло зайти через збій, а не тому, що хост не пускає чи не грає: така спроба блимає, доки її не переглянуть.
  const FAULT = ['lobbyUnreachable', 'gateDenied', 'networkDown', 'noSlot', 'hostNoResponse', 'ticketRejected', 'checkUnavailable', 'internal', 'portBusy', 'controlUnreachable']
  const SEEN = 'shaurma.conn.seen'
  let seen = $state(Number(localStorage.getItem(SEEN)) || Date.now())
  const fault = $derived(p2p?.joins.find((j) => j.state === 'failed' && FAULT.includes(j.reason ?? '') && j.at > seen) ?? null)
  let trouble = $state.raw<JoinAttempt | null>(null) // збій, який показано у відкритому вікні
  $effect(() => {
    if (!open) { trouble = null; return }
    if (!fault) return
    trouble = fault
    seen = fault.at
    localStorage.setItem(SEEN, String(seen))
  })
  const summary = $derived.by(() => {
    if (fault) return t('conn.fault') + ' ' + reasonText(fault.reason)
    const short = t('conn.p2p.short.' + (p2p?.state ?? ''))
    if (link === 'unknown') return t('conn.title')
    return link === 'down' ? t('conn.tipDown', { p2p: short }) : t('conn.tip', { ping: server?.pingMs ?? 0, p2p: short })
  })

  const top = $derived(Math.max(100, ...(server?.samples ?? [])))
  const bars = $derived((server?.samples ?? []).map((ms) => ({ lost: ms < 0, high: ms >= 150, h: ms < 0 ? 100 : Math.max(8, (ms / top) * 100) })))

  const OWN = ['portBusy', 'controlUnreachable', 'serverOff']
  const reasonText = (code?: string) => (!code ? '' : OWN.includes(code) ? t('conn.reason.' + code) : tp('p2p.rej.' + code))
  const P2P_ICON: Record<string, string> = { ok: 'ti-circle-check', idle: 'ti-plug-connected', off: 'ti-plug-off', broken: 'ti-alert-triangle', '': 'ti-loader-2 spin' }
  const P2P_TONE: Record<string, string> = { ok: 'ok', idle: '', off: '', broken: 'bad' }
  const p2pText = $derived.by(() => {
    switch (p2p?.state) {
      case 'ok': return t('conn.p2p.okSub', { ip: p2p.ip ?? '' })
      case 'idle': return t('conn.p2p.idleSub')
      case 'off': return t('conn.p2p.offSub')
      case 'broken': return reasonText(p2p.reason)
    }
    return ''
  })
  const helps = $derived(p2p?.state === 'broken' && ['controlUnreachable', 'networkDown', 'lobbyUnreachable'].includes(p2p.reason ?? '') || !!data?.firewallBlocked)
  const links = $derived((p2p?.hosts.length ?? 0) + (p2p?.rooms.length ?? 0))

  async function check() {
    if (checking) return
    checking = true
    try { data = await App.CheckConnection() } catch (e: any) { toast(String(e?.message ?? e), 'error') } finally { checking = false }
  }
  async function copy(id: string) {
    try { await navigator.clipboard.writeText(await App.GetP2PJoinReport(id)); toast(t('conn.copied'), 'success') } catch { toast(t('conn.copyFailed'), 'error') }
  }
  const help = () => { open = false; window.dispatchEvent(new CustomEvent('p2p-network-settings')) }

  const joinText = (j: JoinAttempt) => (j.state === 'failed' ? reasonText(j.reason) : j.local ? t('conn.join.local') : j.state === 'ok' ? t('conn.join.took', { s: (j.tookMs / 1000).toFixed(1) }) : '')
  const when = (at: number) => {
    const d = new Date(at)
    const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    return d.toDateString() === new Date().toDateString() ? time : d.toLocaleDateString([], { day: '2-digit', month: '2-digit' }) + ' ' + time
  }
  const metas = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join(' · ')

  function place() {
    if (!btn) return
    const r = btn.getBoundingClientRect()
    pos = { top: r.bottom + 8, right: Math.max(8, window.innerWidth - r.right) }
  }
  function toggle() { open = !open; if (open) place() }
  $effect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      const el = e.target as Node
      if (!pop?.contains(el) && !btn?.contains(el)) open = false
    }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') { open = false; btn?.focus() } }
    window.addEventListener('mousedown', onDown, true)
    window.addEventListener('keydown', onKey)
    window.addEventListener('resize', place)
    return () => {
      window.removeEventListener('mousedown', onDown, true)
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('resize', place)
    }
  })
</script>

<button bind:this={btn} class="cn-btn" class:open class:fault={!!fault} style="--c:{tint}" onclick={toggle} use:launcherTip={open ? '' : summary} aria-label={summary} aria-expanded={open}>
  <!-- Ті самі лінії, що й у значків ti-wifi та ti-wifi-off, але кожна дужка окремо. -->
  <svg class="cn-wifi" class:idle={link === 'unknown'} viewBox="0 0 24 24" aria-hidden="true">
    {#if link === 'down'}
      <path class="on" d="M12 18l.01 0M9.172 15.172a4 4 0 0 1 5.656 0M6.343 12.343a7.963 7.963 0 0 1 3.864 -2.14m4.163 .155a7.965 7.965 0 0 1 3.287 2M3.515 9.515a12 12 0 0 1 3.544 -2.455m3.101 -.92a12 12 0 0 1 10.325 3.374M3 3l18 18" />
    {:else}
      {#each ['M12 18l.01 0', 'M9.172 15.172a4 4 0 0 1 5.656 0', 'M6.343 12.343a8 8 0 0 1 11.314 0', 'M3.515 9.515c4.686 -4.687 12.284 -4.687 17 0'] as d, i (d)}<path {d} class:on={arcs > i} />{/each}
    {/if}
  </svg>
  {#if p2p?.state === 'broken'}<span class="cn-dot"></span>{/if}
</button>

<Portal>
  {#if open}
    <div bind:this={pop} class="cn-pop" role="region" aria-label={t('conn.title')} style="top:{pos.top}px;right:{pos.right}px" in:fly={{ y: -6, duration: 160 }}>
      {#if trouble}
        <section class="cn-card cn-fault" role="alert">
          <div class="cn-p2p bad">
            <span class="cn-ic"><i class="ti ti-alert-triangle"></i></span>
            <div class="cn-body"><b>{t('conn.fault')}</b><span>{trouble.address} · {when(trouble.at)}</span></div>
          </div>
          <p class="cn-why">{reasonText(trouble.reason)}</p>
          {#if trouble.details?.length}<pre class="cn-code">{trouble.details.join('\n')}</pre>{/if}
          <div class="cn-acts"><button class="btn btn-primary" onclick={() => copy(trouble!.id)}><i class="ti ti-copy"></i> {t('conn.copy')}</button></div>
        </section>
      {/if}
      <section class="cn-card">
        <div class="cn-head"><b>{t('conn.server')}</b><span class="st-tag {TONE[link]}">{t('conn.state.' + link)}</span></div>
        {#if link === 'down'}
          <p class="cn-sub">{t('social.err.' + (data?.serverIssue || 'server_unreachable'))}</p>
        {:else if server}
          <div class="cn-nums">
            <span class="cn-big">{t('conn.ms', { n: server.pingMs })}</span>
            <span>{t('conn.jitter')} <b>{t('conn.ms', { n: server.jitterMs })}</b></span>
            <span>{t('conn.loss')} <b>{server.lossPct}%</b></span>
          </div>
        {/if}
        <div class="cn-bars" role="img" aria-label={t('conn.history')}>
          {#each bars as b, i (i)}<i class:lost={b.lost} class:high={b.high} style="height:{b.h}%"></i>{/each}
        </div>
      </section>

      <section class="cn-card">
        <div class="cn-p2p {P2P_TONE[p2p?.state ?? ''] ?? ''}">
          <span class="cn-ic"><i class="ti {P2P_ICON[p2p?.state ?? '']}"></i></span>
          <div class="cn-body"><b>{p2p?.state ? t('conn.p2p.' + p2p.state) : t('conn.checking')}</b><p class="cn-sub">{p2pText}</p></div>
        </div>
        {#if p2p?.state === 'broken' && p2p.detail}<p class="cn-code">{p2p.detail}</p>{/if}
        {#if data?.firewallBlocked && p2p?.state !== 'off'}<p class="cn-note"><i class="ti ti-shield-x"></i>{t('conn.firewall')}</p>{/if}
        {#if data && !data.account && p2p?.state !== 'off'}<p class="cn-note"><i class="ti ti-user"></i>{t('conn.noAccount')}</p>{/if}
        <div class="cn-acts">
          {#if p2p?.state === 'off'}
            <button class="btn btn-primary" onclick={() => { onenable?.(); setTimeout(load, 700) }}>{t('conn.enable')}</button>
          {:else}
            <button class="btn btn-ghost" disabled={checking} onclick={check}><i class="ti {checking ? 'ti-loader-2 spin' : 'ti-refresh'}"></i> {t(checking ? 'conn.checking' : 'conn.check')}</button>
            {#if helps}<button class="btn btn-ghost" onclick={help}><i class="ti ti-tool"></i> {t('conn.help')}</button>{/if}
          {/if}
        </div>
      </section>

      {#if p2p && p2p.state !== 'off'}
        <section class="cn-card">
          <div class="cn-head"><b>{t('conn.active')}</b>{#if links}<span class="st-tag">{links}</span>{/if}</div>
          {#each p2p.hosts as h (h.subdomain)}
            <div class="cn-row" class:bad={!!h.problem || h.disabled}>
              <i class="ti ti-server-2"></i>
              <div class="cn-body"><b>{h.subdomain}</b><span>{h.problem ? t('conn.host.' + h.problem) : h.disabled ? t('conn.host.disabled')
                : metas(t('conn.host'), t('conn.host.guests', { n: h.guests }), h.relayed > 0 && t('conn.host.relayed', { n: h.relayed }))}</span></div>
              {#if h.pingMs}<span class="cn-ping">{t('conn.ms', { n: h.pingMs })}</span>{/if}
            </div>
          {/each}
          {#each p2p.rooms as r (r.address)}
            <div class="cn-row">
              <i class="ti ti-device-gamepad-2"></i>
              <div class="cn-body"><b>{r.address}</b><span>{metas(t('conn.room'), r.route && t('conn.route.' + r.route))}</span></div>
              {#if r.pingMs}<span class="cn-ping">{t('conn.ms', { n: r.pingMs })}</span>{/if}
            </div>
          {/each}
          {#if !links}<p class="cn-sub">{t('conn.activeNone')}</p>{/if}
        </section>
      {/if}

      {#if p2p}
        <section class="cn-card">
          <div class="cn-head"><b>{t('conn.joins')}</b>
            {#if p2p.joins.length}<button class="cn-link" onclick={() => App.ClearP2PJoins().then(load)}>{t('conn.clear')}</button>{/if}</div>
          <div class="cn-joins">
            {#each p2p.joins as j (j.id)}
              <div class="cn-join {j.state}">
                <button class="cn-row" aria-expanded={shown === j.id} disabled={j.state !== 'failed'} onclick={() => (shown = shown === j.id ? '' : j.id)}>
                  <i class="ti {j.state === 'ok' ? 'ti-circle-check' : j.state === 'failed' ? 'ti-circle-x' : 'ti-loader-2 spin'}"></i>
                  <div class="cn-body"><b>{j.address}</b><span>{metas(t('conn.join.' + j.state), joinText(j))}</span></div>
                  <time>{when(j.at)}</time>
                </button>
                {#if shown === j.id && j.state === 'failed'}
                  <div class="cn-more">
                    {#each j.details ?? [] as d (d)}<p class="cn-code">{d}</p>{/each}
                    <button class="btn btn-primary" onclick={() => copy(j.id)}><i class="ti ti-copy"></i> {t('conn.copy')}</button>
                  </div>
                {/if}
              </div>
            {:else}<p class="cn-sub">{t('conn.joinsNone')}</p>{/each}
          </div>
          <div class="cn-acts"><button class="btn btn-ghost" onclick={() => copy('')}><i class="ti ti-copy"></i> {t('conn.copyAll')}</button></div>
        </section>
      {/if}
    </div>
  {/if}
</Portal>

<style>
  .cn-btn { --c: var(--text-mute); position: relative; display: flex; align-items: center; gap: 6px; height: 40px; min-width: 40px; padding: 0 10px; justify-content: center; border-radius: 12px;
    background: var(--hover); border: 1px solid var(--border); color: var(--text); cursor: pointer; font: 600 12px var(--font-ui);
    transition: border-color .15s, background .15s; flex: none; --wails-draggable: no-drag; }
  .cn-btn:hover, .cn-btn.open { border-color: rgba(var(--orange-rgb), .6); background: var(--hover-strong); }
  .cn-p2p.ok { --c: var(--green); } .cn-p2p.bad { --c: var(--red); }
  .cn-wifi { width: 19px; height: 19px; color: var(--c); transition: color .4s; }
  .cn-wifi path { fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; opacity: .22; transition: opacity .3s; }
  .cn-wifi .on { opacity: 1; }
  .cn-wifi.idle { color: var(--text-mute); }
  .cn-btn.fault { border-color: var(--red); animation: fault 1s ease-in-out infinite alternate; }
  .cn-btn.fault .cn-wifi { color: var(--red); }
  @keyframes fault { from { box-shadow: 0 0 0 0 color-mix(in srgb, var(--red) 0%, transparent); } to { background: color-mix(in srgb, var(--red) 24%, transparent); box-shadow: 0 0 0 4px color-mix(in srgb, var(--red) 22%, transparent); } }
  @media (prefers-reduced-motion: reduce) { .cn-btn.fault { animation: none; background: color-mix(in srgb, var(--red) 24%, transparent); } }
  .cn-fault { border-color: color-mix(in srgb, var(--red) 55%, transparent); background: color-mix(in srgb, var(--red) 8%, var(--bg-panel)); }
  .cn-why { margin: 0; font-size: 12.5px; line-height: 1.45; color: var(--text); }
  .cn-dot { position: absolute; top: -3px; right: -3px; width: 10px; height: 10px; border-radius: 50%; background: var(--red); border: 2px solid var(--bg-card); }

  .cn-pop { position: fixed; z-index: 2147483000; display: flex; flex-direction: column; background: var(--bg-panel); border: 1px solid var(--border-hi); border-radius: 14px; box-shadow: 0 18px 44px rgba(0, 0, 0, .5); width: min(400px, calc(100vw - 32px)); max-height: min(680px, calc(100vh - 100px)); padding: 10px; gap: 8px; overflow: hidden auto; overscroll-behavior: contain; }
  .cn-card { flex: none; display: flex; flex-direction: column; gap: 9px; padding: 13px; border-radius: 16px; background: var(--hover); border: 1px solid var(--border); }
  .cn-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 22px; font: 700 13px var(--font-ui); color: var(--text); }
  .cn-sub { margin: 0; font-size: 12px; line-height: 1.45; color: var(--text-mute); }
  .cn-nums { display: flex; align-items: baseline; gap: 16px; font-size: 12px; color: var(--text-mute); font-variant-numeric: tabular-nums; }
  .cn-nums b { color: var(--text); font-weight: 600; }
  .cn-big { flex: 1; font: 700 22px/1.1 var(--font-ui); color: var(--text); }
  .cn-bars { display: flex; align-items: flex-end; gap: 3px; height: 32px; }
  .cn-bars i { flex: 1; max-width: 9px; border-radius: 2px; background: var(--green); opacity: .85; }
  .cn-bars i.high { background: var(--yellow); } .cn-bars i.lost { background: var(--red); opacity: .55; }

  .cn-p2p { --c: var(--text-mute); display: flex; gap: 11px; }
  .cn-ic { width: 36px; height: 36px; border-radius: 10px; display: grid; place-items: center; flex: none; font-size: 19px; color: var(--c); background: color-mix(in srgb, var(--c) 15%, transparent); }
  .cn-body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; text-align: left; }
  .cn-body b { font: 700 13px/1.3 var(--font-ui); color: var(--text); overflow-wrap: anywhere; }
  .cn-body span { font-size: 12px; line-height: 1.4; color: var(--text-mute); }
  pre.cn-code { max-height: 150px; overflow: auto; white-space: pre-wrap; }
  .cn-code { margin: 0; padding: 8px 10px; border-radius: 9px; background: var(--bg-input); font: 11px/1.45 var(--font-mono); color: var(--text-mute); overflow-wrap: anywhere; user-select: text; }
  .cn-note { margin: 0; display: flex; gap: 8px; font-size: 12px; line-height: 1.45; color: var(--text-mute); } .cn-note i { flex: none; font-size: 15px; }
  .cn-acts { display: flex; flex-wrap: wrap; gap: 8px; }

  .cn-row { display: flex; align-items: flex-start; gap: 10px; }
  .cn-row > i { flex: none; margin-top: 1px; font-size: 17px; color: var(--text-mute); } .cn-row.bad > i { color: var(--red); }
  .cn-ping, .cn-row time { flex: none; font-size: 11.5px; color: var(--text-mute); font-variant-numeric: tabular-nums; }
  .cn-joins { display: flex; flex-direction: column; gap: 2px; }
  .cn-join > .cn-row { width: 100%; justify-content: flex-start; padding: 7px 8px; margin: 0; border: 0; border-radius: 10px; background: none; color: inherit; font: inherit; cursor: pointer; }
  .cn-join > .cn-row:hover:enabled { background: var(--hover-strong); } .cn-join > .cn-row:disabled { cursor: default; opacity: 1; }
  .cn-join.ok .cn-row > i { color: var(--green); } .cn-join.failed .cn-row > i { color: var(--red); }
  .cn-more { display: flex; flex-direction: column; align-items: flex-start; gap: 7px; padding: 4px 8px 10px 35px; } .cn-more .cn-code { align-self: stretch; }
  .cn-link { padding: 2px 6px; border: 0; background: none; color: var(--text-mute); font: 600 11.5px var(--font-ui); cursor: pointer; } .cn-link:hover { color: var(--text); }
</style>
