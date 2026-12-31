<script lang="ts">
  import GroupAvatar from '../groups/GroupAvatar.svelte'
  import { onMount, tick } from 'svelte'
  import { App, on } from '../wails'
  import { t, setLanguage } from '../i18n.svelte'
  import { syncAppearance } from '../ui/theme.svelte'
  import { packAsset } from '../packs/packAssets.svelte'
  import type { SocialNotifyPayload } from '../types'
  import notifySoundUrl from '../../assets/sounds/chat-notify.mp3'
  import appIcon from '../../assets/images/appicon.png'

  let ttl = 7000
  const TTL_MIN = 3000
  const TTL_MAX = 60000
  const MAX = 3
  const GONE = 260
  const POPUP_W = 360

  interface KindDef { color: string; icon: string; on: string }
  const KINDS: Record<string, KindDef> = {
    chat:           { color: '#38bdf8', icon: 'ti-message-circle', on: '#06222f' },
    group:          { color: '#818cf8', icon: 'ti-users-group',           on: '#ffffff' },
    info:           { color: '#fb923c', icon: 'ti-bell',           on: '#2a1200' },
    friend_request: { color: '#84cc16', icon: 'ti-user-plus',             on: '#1a2a00' },
    download_done:  { color: '#22c55e', icon: 'ti-circle-check-filled',   on: '#04230f' },
    install_failed: { color: '#ef4444', icon: 'ti-alert-octagon',  on: '#ffffff' },
    action_needed:  { color: '#f97316', icon: 'ti-hand-stop',             on: '#2a1000' },
    cape_granted:   { color: '#f59e0b', icon: 'ti-shirt',                 on: '#2a1a00' },
    share_build:    { color: '#a855f7', icon: 'ti-package',               on: '#ffffff' },
    share_server:   { color: '#3b82f6', icon: 'ti-server-2',              on: '#ffffff' },
    share_mod:      { color: '#ec4899', icon: 'ti-puzzle',         on: '#ffffff' },
    invite_temp:    { color: '#eab308', icon: 'ti-door-enter',            on: '#2a2000' },
    invite_perm:    { color: '#06b6d4', icon: 'ti-infinity',              on: '#032329' },
    server_started: { color: '#14b8a6', icon: 'ti-player-play-filled',    on: '#032420' },
    server_stopped: { color: '#94a3b8', icon: 'ti-player-stop',    on: '#101722' },
    profile_comment:  { color: '#f472b6', icon: 'ti-message-dots',  on: '#2a0a1c' },
    profile_reaction: { color: '#fb7185', icon: 'ti-heart',         on: '#2a0a10' },
  }
  const FRIEND_EVENTS = new Set(['chat', 'friend_request', 'share_build', 'share_server', 'share_mod', 'invite_temp', 'invite_perm', 'server_started', 'server_stopped', 'profile_comment', 'profile_reaction'])

  interface Card {
    key: string
    kind: string
    ev: string
    title: string
    body: string
    sub: string
    chips: string[]
    iconUrl: string
    packIcon: string
    iconName: string
    color: string
    packId: string
    ref: string
    groupIcon?: string
    groupColor?: string
    accountId: string
    ts: number
    leaving: boolean
    timer?: number
    left: number
    started: number
    total: number
    busy: string
    done: string
    doneOk: boolean
    err: string
    copied: boolean
    /** Повідомлення, на яке можна відповісти з картки; 0 — не можна. */
    messageId: number
    compose: '' | 'reply' | 'react'
    draft: string
    reaction: string
  }

  let cards = $state<Card[]>([])
  let stack: HTMLDivElement | undefined = $state()
  let hovering = $state(false)
  let lastW = -1
  let lastH = -1

  const HIDDEN = /[\u0000-\u001f\u007f-\u009f​-‏‪-‮⁦-⁩﻿]/g
  const clean = (s?: string) => (s ?? '').replace(HIDDEN, '').trim()

  const ttlOf = (p: SocialNotifyPayload) => {
    const ms = typeof p.durationMs === 'number' && isFinite(p.durationMs) && p.durationMs > 0 ? p.durationMs : ttl
    return Math.min(TTL_MAX, Math.max(TTL_MIN, ms))
  }

  const heads = $state<Record<string, string>>({})
  const headSeen = new Set<string>()
  function wantHead(name: string) {
    if (!name || headSeen.has(name)) return
    headSeen.add(name)
    App.GetAccountHead('', name, false)
      .then((h: string) => { if (typeof h === 'string' && h.startsWith('data:image/')) heads[name] = h })
      .catch(() => {})
  }

  type PackLite = { name: string; icon_url?: string; color?: string; icon?: string }
  let packsP: Promise<Record<string, PackLite>> | null = null
  function packsById() {
    packsP ??= App.GetPackIndex()
      .then((list) => Object.fromEntries((list ?? []).map((p: any) => [p.id, p])))
      .catch(() => ({}))
    return packsP
  }
  async function resolvePack(c: Card) {
    const p = (await packsById())[c.packId]
    if (!p) return
    if (p.icon_url) c.packIcon = p.icon_url
    if (p.icon && /^ti-[a-z0-9-]+$/.test(p.icon)) c.iconName = c.iconName || p.icon
    void sync()
  }

  // Мод: справжня назва й іконка (один запит, кеш на бекенді/в мережі).
  async function resolveMod(c: Card) {
    const [source, id] = c.ref.split(':')
    if (!source || !id) return
    try {
      const d: any = await App.GetBrowserProjectDetail(source, id)
      if (!d) return
      if (d.name) c.sub = clean(d.name).slice(0, 60)
      if (typeof d.iconUrl === 'string' && /^https:\/\//.test(d.iconUrl)) c.iconUrl = d.iconUrl
      const tags: string[] = [...(d.loaders ?? [])].slice(0, 2)
      if (tags.length) c.chips = tags
      void sync()
    } catch { }
  }

  let notifyAudio: HTMLAudioElement | null = null
  async function playSound() {
    try {
      const m = await App.GetChatMuteState()
      if (m?.sound) return
      notifyAudio ??= new Audio(notifySoundUrl)
      notifyAudio.volume = 0.7
      notifyAudio.currentTime = 0
      await notifyAudio.play()
    } catch { }
  }

  function evOf(p: SocialNotifyPayload): string {
    if (p.event && KINDS[p.event]) return p.event
    if (p.kind === 'invite') return 'friend_request'
    if (p.kind === 'group') return 'group'
    if (p.kind === 'info') return 'info'
    return 'chat'
  }
  const ACTIONABLE = new Set(['friend_request', 'share_build', 'share_server', 'share_mod', 'invite_temp', 'invite_perm', 'install_failed', 'action_needed', 'download_done', 'cape_granted'])

  function add(p: SocialNotifyPayload | null | undefined) {
    if (!p) return
    const title = clean(p.title)
    const body = clean(p.body)
    if (!title && !body && !p.event) return
    const key = p.id || `${p.kind}-${p.accountId}-${p.ts}`
    if (cards.some(c => c.key === key)) return
    void playSound()

    const ev = evOf(p)
    const base = ttlOf(p)
    const total = Math.min(TTL_MAX, Math.round(base * (ev === 'install_failed' || ev === 'action_needed' ? 2 : ACTIONABLE.has(ev) ? 1.6 : 1)))
    const color = typeof p.color === 'string' && /^#[0-9a-fA-F]{6}$/.test(p.color) ? p.color : (ev === 'group' && p.groupColor && /^#[0-9a-fA-F]{6}$/.test(p.groupColor) ? p.groupColor : '')
    const fresh: Card = {
      key, kind: p.kind || 'chat', ev, title, body,
      sub: clean(p.sub), chips: (p.chips ?? []).map(clean).filter(Boolean).slice(0, 4),
      iconUrl: typeof p.icon === 'string' && p.icon.startsWith('data:image/') ? p.icon : '',
      packIcon: '', iconName: p.iconName ?? '', color, packId: p.packId ?? '', ref: p.ref ?? '',
      groupIcon: p.groupIcon, groupColor: p.groupColor,
      accountId: p.accountId || '', ts: p.ts || Date.now(),
      leaving: false, left: total, started: 0, total,
      busy: '', done: '', doneOk: true, err: '', copied: false,
      messageId: Number(p.messageId) || 0, compose: '', draft: '', reaction: '',
    }
    cards = [...cards, fresh]
    const active = cards.filter(c => !c.leaving)
    // Картка, на якій пишуть відповідь, лишається.
    for (const c of active.slice(0, Math.max(0, active.length - MAX))) if (!writing(c)) dismiss(c.key)

    if (FRIEND_EVENTS.has(ev) && fresh.kind !== 'info') wantHead(title)
    const live = cards[cards.length - 1]
    if (live.packId) void resolvePack(live)
    if (ev === 'share_mod' && live.ref) void resolveMod(live)
    armAll()
    void sync()
  }

  // Поки гравець пише відповідь, картка не зникає.
  const writing = (c: Card) => c.compose === 'reply'
  function hold(c: Card) {
    if (!c.timer) return
    window.clearTimeout(c.timer)
    c.timer = undefined
    c.left = Math.max(900, c.left - (Date.now() - c.started))
  }

  function arm(c: Card) {
    if (c.timer || c.leaving || c.done || hovering || writing(c)) return
    c.started = Date.now()
    c.timer = window.setTimeout(() => dismiss(c.key), c.left)
  }
  function armAll() { for (const c of cards) arm(c) }
  function pauseAll() {
    hovering = true
    for (const c of cards) if (!c.done) hold(c)
  }
  function resumeAll() { hovering = false; armAll() }

  function dismiss(key: string) {
    const c = cards.find(x => x.key === key)
    if (!c || c.leaving) return
    if (c.timer) { window.clearTimeout(c.timer); c.timer = undefined }
    c.leaving = true
    window.setTimeout(() => {
      cards = cards.filter(x => x.key !== key)
      void sync()
    }, GONE)
  }

  async function sync() {
    await tick()
    const h = cards.length === 0 ? 0 : Math.ceil(stack?.getBoundingClientRect().height || 0)
    const w = POPUP_W
    if (w === lastW && h === lastH) return
    lastW = w
    lastH = h
    App.SetNotifyPopupSize(w, h).catch(() => {})
  }

  const EMOJI = ['❤️', '👍', '😂', '🔥', '😮', '😢', '👎', '🎉']
  const canAnswer = (c: Card) => c.messageId > 0 && !!c.accountId && !c.done

  function setCompose(c: Card, mode: Card['compose']) {
    c.compose = mode
    c.err = ''
    hold(c)
    // На вибір реакції є щонайменше 15 секунд, навіть якщо курсор відвели.
    if (mode === 'react') c.left = Math.max(c.left, 15000)
    if (mode === '') c.left = Math.max(c.left, 2500)
    if (mode === 'reply') App.FocusNotifyPopup().catch(() => {})
    arm(c)
    void sync()
  }

  // Поле відповіді бере фокус одразу, щойно вікно отримало клавіатуру.
  function takeFocus(node: HTMLInputElement) {
    node.focus()
    const again = () => node.focus()
    window.addEventListener('focus', again)
    const timer = window.setTimeout(again, 120)
    return { destroy() { window.removeEventListener('focus', again); window.clearTimeout(timer) } }
  }
  // Порожня відповідь, від якої відійшли, не тримає картку на екрані.
  function onWindowBlur() {
    for (const c of cards) if (writing(c) && !c.draft.trim() && !c.busy) setCompose(c, '')
  }

  async function answer(c: Card, id: string, send: () => Promise<unknown>, after: () => void) {
    if (c.busy) return
    c.busy = id
    c.err = ''
    try { await send(); after() }
    catch (e: any) { c.err = failText(e) }
    finally { c.busy = ''; void sync() }
  }
  // Чат відповідає одразу, а доставка йде у фоні: чекаємо на її підсумок.
  async function sendChat(peer: string, text: string, to: number) {
    const id = await App.SendChatMessageReply(peer, text, to)
    for (let i = 0; i < 40; i++) {
      const st = await App.GetChatSendState(id)
      if (st?.status === 'acked') return
      if (st?.status === 'failed') throw new Error('social:' + (st.code || 'unknown'))
      await new Promise((r) => setTimeout(r, 200))
    }
    throw new Error(t('social.notify.a.failed'))
  }
  function failText(e: any): string {
    const text = clean(typeof e === 'string' ? e : e?.message)
    const code = /social:(\w+)/.exec(text)?.[1]
    if (!code) return text || t('social.notify.a.failed')
    const known = t(`social.err.${code}`)
    return known === `social.err.${code}` ? t('social.notify.a.failed') : known
  }

  const reply = (c: Card) => {
    const text = c.draft.trim()
    if (!text) return
    void answer(c, 'reply', () => c.kind === 'group'
      ? App.GroupRequest('send', { groupId: c.accountId, body: text, replyToId: c.messageId, clientMessageId: crypto.randomUUID() })
      : sendChat(c.accountId, text, c.messageId), () => {
      if (c.kind !== 'group') App.MarkChatRead(c.accountId, c.messageId).catch(() => {})
      c.compose = ''
      finish(c, t('social.notify.a.sent'), true)
    })
  }
  const react = (c: Card, emoji: string) => {
    const next = c.reaction === emoji ? '' : emoji
    void answer(c, 'react', () => c.kind === 'group'
      ? App.GroupRequest('react', { groupId: c.accountId, messageId: c.messageId, emoji: next })
      : App.ReactChatMessage(c.accountId, c.messageId, next), () => {
      c.reaction = next
      setCompose(c, '')
    })
  }

  interface Act { id: string; label: string; icon: string; primary?: boolean; keep?: boolean; run: () => Promise<void> }

  function actionsOf(c: Card): Act[] {
    const nav = (action: string, ref = c.ref, acc = c.accountId) => async () => { await App.NotifyAction(action, ref, acc) }
    const copy = (text: string) => async () => {
      await App.CopyToClipboard(text)
      c.copied = true
      window.setTimeout(() => { c.copied = false }, 1600)
    }
    switch (c.ev) {
      case 'friend_request':
        return [
          { id: 'accept', label: t('social.notify.a.accept'), icon: 'ti-check', primary: true, run: async () => { await App.NotifyAction('accept-friend', c.ref, ''); finish(c, t('social.notify.a.accepted'), true) }, keep: true },
          { id: 'decline', label: t('social.notify.a.decline'), icon: 'ti-x', run: async () => { await App.NotifyAction('decline-friend', c.ref, ''); finish(c, t('social.notify.a.declined'), false) }, keep: true },
        ]
      case 'share_build':
      case 'share_server':
        return [{ id: 'dl', label: t('social.notify.a.download'), icon: 'ti-download', primary: true, run: nav('share-offer') }]
      case 'share_mod':
        return [{ id: 'view', label: t('social.notify.a.view'), icon: 'ti-eye', primary: true, run: nav('mod-view') }]
      case 'invite_temp':
      case 'invite_perm':
        return [
          { id: 'play', label: t('social.notify.a.launch'), icon: 'ti-player-play-filled', primary: true, run: nav('invite-play') },
          { id: 'copy', label: c.copied ? t('social.notify.a.copied') : t('social.notify.a.copy'), icon: c.copied ? 'ti-check' : 'ti-copy', keep: true, run: copy(c.ref) },
        ]
      case 'server_started':
        return c.ref ? [{ id: 'copy', label: c.copied ? t('social.notify.a.copied') : t('social.notify.a.copy'), icon: c.copied ? 'ti-check' : 'ti-copy', keep: true, run: copy(c.ref) }] : []
      case 'download_done':
        return c.packId ? [{ id: 'open', label: t('social.notify.a.open'), icon: 'ti-player-play-filled', primary: true, run: nav('open-pack', c.packId, '') }] : []
      case 'install_failed':
        return [
          ...(c.packId ? [{ id: 'open', label: t('social.notify.a.open'), icon: 'ti-external-link', primary: true, run: nav('open-pack', c.packId, '') } as Act] : []),
          { id: 'copy', label: c.copied ? t('social.notify.a.copied') : t('social.notify.a.copy'), icon: c.copied ? 'ti-check' : 'ti-copy', keep: true, run: copy(c.ref || c.body) },
        ]
      case 'cape_granted':
        return [{ id: 'look', label: t('social.notify.a.look'), icon: 'ti-eye', primary: true, run: nav('open-capes') }]
      case 'action_needed':
        return [{ id: 'fix', label: t('social.notify.a.fix'), icon: 'ti-hand-click', primary: true, run: nav('open-pack', c.packId, '') }]
    }
    return []
  }

  async function runAct(c: Card, a: Act) {
    if (c.busy) return
    c.busy = a.id
    c.err = ''
    try {
      await a.run()
      if (!a.keep) dismiss(c.key)
    } catch (e: any) {
      c.err = failText(e)
      void sync()
    } finally { c.busy = '' }
  }

  // Підсумок дії на самій картці, потім плавне зникнення.
  function finish(c: Card, text: string, ok: boolean) {
    c.done = text
    c.doneOk = ok
    if (c.timer) window.clearTimeout(c.timer)
    c.timer = window.setTimeout(() => dismiss(c.key), 1500)
    void sync()
  }

  function open(c: Card) {
    if (writing(c)) return
    switch (c.ev) {
      case 'info': dismiss(c.key); return
      case 'chat': case 'group':
        lastH = -1; App.OpenChatFromNotification(c.accountId).catch(() => {}); dismiss(c.key); return
      case 'friend_request':
        lastH = -1; App.OpenChatFromNotification('').catch(() => {}); dismiss(c.key); return
    }
    const first = actionsOf(c).find(a => a.primary)
    if (first) void runAct(c, first)
    else if (c.accountId) { App.NotifyAction('open-friends', '', c.accountId).catch(() => {}); dismiss(c.key) }
    else dismiss(c.key)
  }

  const kindLabel = (c: Card) => t(`social.notify.k.${c.ev}`)
  function lineOf(c: Card): string {
    switch (c.ev) {
      case 'friend_request': return c.body || t('social.notify.friendRequest')
      case 'share_build': case 'share_server': case 'share_mod':
      case 'invite_temp': case 'invite_perm': case 'server_started': case 'server_stopped':
        return c.ev === 'server_stopped' && c.body === 'crashed' ? t('social.notify.b.crashed') : t(`social.notify.b.${c.ev}`)
    }
    return c.body
  }
  // Додатковий рядок: для запрошень — адреса моноширинним, для передач — коментар друга (якщо є).
  const monoOf = (c: Card) => (c.ev === 'invite_temp' || c.ev === 'invite_perm') ? c.body : ''
  const quoteOf = (c: Card) => (c.ev === 'share_build' || c.ev === 'share_server' || c.ev === 'share_mod') ? c.body : ''

  const kd = (c: Card): KindDef => KINDS[c.ev] ?? KINDS.chat
  const colorOf = (c: Card) => c.color || kd(c).color
  // Мініатюра предмета: власна картинка → іконка збірки.
  const thumbOf = (c: Card) => c.iconUrl || packAsset(c.packIcon) || ''

  onMount(() => {
    let offAppearance: (() => void) | undefined
    syncAppearance().then(({ settings: s, off }) => {
      offAppearance = off
      if (s?.language) setLanguage(s.language)
      const sec = typeof s?.notifyDurationSec === 'number' && isFinite(s.notifyDurationSec)
        ? Math.round(s.notifyDurationSec) : 7
      ttl = Math.min(TTL_MAX, Math.max(TTL_MIN, sec * 1000))
    }).catch(() => {})
    const offs = [on('notify:push', (p: SocialNotifyPayload) => add(p))]
    App.TakeNotifyPopup()
      .then((list: SocialNotifyPayload[]) => { (list ?? []).forEach(add) })
      .catch(() => {})
    return () => { offs.forEach(off => off()); offAppearance?.() }
  })
</script>

<svelte:window onblur={onWindowBlur} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="np"
  class:hov={hovering}
  bind:this={stack}
  onpointerenter={pauseAll}
  onpointerleave={resumeAll}
>
  {#each cards as c (c.key)}
    {@const k = kd(c)}
    {@const thumb = thumbOf(c)}
    {@const face = !thumb && c.kind !== 'group' && FRIEND_EVENTS.has(c.ev) ? heads[c.title] : ''}
    {@const acts = c.done ? [] : actionsOf(c)}
    {@const mono = monoOf(c)}
    {@const quote = quoteOf(c)}
    <div
      class="np-card"
      class:leaving={c.leaving}
      class:held={writing(c)}
      style="--c:{colorOf(c)}; --on:{k.on}; --ttl:{c.total}ms"
      role="button"
      tabindex="0"
      aria-label={kindLabel(c)}
      onclick={() => open(c)}
      onkeydown={(e) => { if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); open(c) } }}
    >
      <span class="np-face">
        {#if c.kind === 'group'}
          <GroupAvatar title={c.title} icon={c.groupIcon} color={c.groupColor} size={40} />
        {:else if thumb}
          <img src={thumb} alt="" loading="lazy" />
        {:else if face}
          <img class="px" src={face} alt="" />
        {:else if c.ev === 'info'}
          <img class="app" src={appIcon} alt="" />
        {:else if c.ev === 'chat' || c.ev === 'friend_request'}
          <b>{c.title.charAt(0).toUpperCase()}</b>
        {:else}
          <i class="ti {c.iconName || k.icon}"></i>
        {/if}
      </span>

      <div class="np-main">
        <div class="np-head">
          <span class="np-name">{c.title}</span>
          <span class="np-kind"><i class="ti {k.icon}"></i>{kindLabel(c)}</span>
          <button class="np-x" aria-label={t('social.notify.dismiss')} onclick={(e) => { e.stopPropagation(); dismiss(c.key) }}><i class="ti ti-x"></i></button>
        </div>

        {#if c.done}
          <div class="np-done" class:bad={!c.doneOk}><i class="ti {c.doneOk ? 'ti-circle-check-filled' : 'ti-circle-x'}"></i> {c.done}</div>
        {:else}
          {#if lineOf(c)}<div class="np-line">{lineOf(c)}</div>{/if}
          {#if c.sub}<div class="np-sub">{c.sub}</div>{/if}
          {#if quote}<div class="np-line">{quote}</div>{/if}
          {#if mono}<div class="np-mono">{mono}</div>{/if}
          {#if c.chips.length}<div class="np-chips">{#each c.chips as ch}<span>{ch}</span>{/each}</div>{/if}

          {#if c.compose === 'reply'}
            <form class="np-reply" onsubmit={(e) => { e.preventDefault(); reply(c) }}>
              <input use:takeFocus bind:value={c.draft} maxlength="2000" autocomplete="off" disabled={c.busy === 'reply'}
                     placeholder={t('social.notify.a.replyTo')} aria-label={t('social.notify.a.replyTo')}
                     onkeydown={(e) => { e.stopPropagation(); if (e.key === 'Escape') setCompose(c, '') }} />
              <button type="submit" class="np-send" disabled={!c.draft.trim() || !!c.busy} aria-label={t('social.notify.a.send')}>
                <i class="ti {c.busy === 'reply' ? 'ti-loader-2 np-spin' : 'ti-send-2'}"></i>
              </button>
            </form>
          {:else if c.compose === 'react'}
            <div class="np-emoji">
              {#each EMOJI as e}
                <button class:on={c.reaction === e} disabled={!!c.busy} aria-label={e} onclick={(ev) => { ev.stopPropagation(); react(c, e) }}>{e}</button>
              {/each}
            </div>
          {:else if acts.length || canAnswer(c)}
            <div class="np-acts">
              {#each acts as a (a.id)}
                <button class="np-btn" class:pri={a.primary} disabled={!!c.busy} onclick={(e) => { e.stopPropagation(); void runAct(c, a) }}>
                  <i class="ti {c.busy === a.id ? 'ti-loader-2 np-spin' : a.icon}"></i>{a.label}
                </button>
              {/each}
              {#if canAnswer(c)}
                <button class="np-btn" disabled={!!c.busy} onclick={(e) => { e.stopPropagation(); setCompose(c, 'reply') }}>
                  <i class="ti ti-arrow-back-up"></i>{t('social.notify.a.reply')}
                </button>
                <button class="np-btn icon" class:reacted={!!c.reaction} disabled={!!c.busy} aria-label={t('social.notify.a.react')}
                        onclick={(e) => { e.stopPropagation(); setCompose(c, 'react') }}>
                  {#if c.reaction}{c.reaction}{:else}<i class="ti ti-mood-plus"></i>{/if}
                </button>
              {/if}
            </div>
          {/if}
          {#if c.err}<div class="np-err">{c.err}</div>{/if}
        {/if}
      </div>
      {#if !c.done && !writing(c)}<span class="np-bar"></span>{/if}
    </div>
  {/each}
</div>

<style>
  :global(html), :global(body) { background: transparent !important; margin: 0; }
  :global(#app) { background: transparent !important; height: auto !important; display: block !important; }

  .np { box-sizing: border-box; width: 360px; display: flex; flex-direction: column; gap: 8px; padding: 10px 12px 12px; background: transparent; overflow: hidden; }

  .np-card {
    position: relative; display: grid; grid-template-columns: 40px minmax(0, 1fr); gap: 12px;
    padding: 12px; border-radius: 14px; overflow: hidden; cursor: pointer; contain: layout paint;
    background: var(--bg-card); border: 1px solid var(--border-hi);
    box-shadow: 0 6px 12px rgba(0, 0, 0, .3);
    animation: np-in .26s cubic-bezier(.2, .8, .3, 1) both;
    transition: opacity .2s ease, transform .2s ease, border-color .15s;
  }
  .np-card:hover, .np-card.held { border-color: color-mix(in srgb, var(--c) 55%, var(--border-hi)); }
  .np-card.held { cursor: default; }
  .np-card.leaving { opacity: 0; transform: translateX(24px); pointer-events: none; }
  .np-card:focus-visible { outline: 2px solid var(--c); outline-offset: -2px; }
  @keyframes np-in { from { opacity: 0; transform: translateX(24px); } }

  .np-face { width: 40px; height: 40px; display: grid; place-items: center; overflow: hidden; border-radius: 11px; font-size: 20px; color: var(--c); background: color-mix(in srgb, var(--c) 16%, var(--bg-input)); }
  .np-face img { width: 100%; height: 100%; object-fit: cover; }
  .np-face .px { image-rendering: pixelated; }
  .np-face .app { width: 28px; height: 28px; object-fit: contain; }
  .np-face b { font: 800 17px/1 var(--font-ui); }

  .np-main { min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  .np-head { display: flex; align-items: center; gap: 8px; min-width: 0; height: 20px; }
  .np-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 700 13.5px/20px var(--font-ui); color: var(--text); }
  .np-kind { flex: 1 0 auto; max-width: 60%; display: inline-flex; align-items: center; gap: 4px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 600 11px/20px var(--font-ui); color: var(--c); }
  .np-kind i { font-size: 13px; }
  .np-x { flex: none; width: 22px; height: 22px; margin: -1px -3px 0 auto; display: grid; place-items: center; border: 0; border-radius: 7px; background: none; color: var(--text-dim); font-size: 14px; cursor: pointer; }
  .np-x:hover { background: var(--hover-strong); color: var(--text); }

  .np-line { display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; font: 500 12.5px/1.4 var(--font-ui); color: var(--text-mute); }
  .np-sub { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 600 12.5px/1.4 var(--font-ui); color: var(--text); }
  .np-mono { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 500 11.5px/1.4 var(--font-mono); color: var(--text-mute); }
  .np-chips { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 2px; }
  .np-chips span { padding: 0 7px; border-radius: 6px; font: 600 11px/18px var(--font-ui); color: var(--text-mute); background: var(--hover-strong); }
  .np-err { margin-top: 4px; font: 600 11.5px/1.35 var(--font-ui); color: var(--red); }
  .np-done { display: flex; align-items: center; gap: 6px; font: 600 12.5px/20px var(--font-ui); color: var(--green); }
  .np-done.bad { color: var(--text-mute); }
  .np-done i { font-size: 16px; }

  .np-acts, .np-reply, .np-emoji { display: flex; gap: 6px; margin-top: 7px; }
  .np-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; min-width: 0; height: 30px; padding: 0 12px; border: 1px solid var(--border-hi); border-radius: 9px; background: var(--bg-input); color: var(--text); font: 600 12px/1 var(--font-ui); white-space: nowrap; cursor: pointer; }
  .np-btn i { font-size: 15px; }
  .np-btn:hover:not(:disabled) { border-color: var(--c); }
  .np-btn:disabled { opacity: .6; cursor: default; }
  .np-btn.pri { background: var(--c); border-color: var(--c); color: var(--on); }
  .np-btn.icon { width: 34px; padding: 0; font-size: 15px; }
  .np-btn.reacted { border-color: var(--c); background: color-mix(in srgb, var(--c) 18%, transparent); }
  .np-reply input { flex: 1; min-width: 0; height: 32px; box-sizing: border-box; padding: 0 11px; border: 1px solid var(--border-hi); border-radius: 9px; background: var(--bg-input); color: var(--text); font: 500 12.5px/1 var(--font-ui); outline: none; }
  .np-reply input:focus { border-color: var(--c); }
  .np-send { flex: none; width: 34px; height: 32px; display: grid; place-items: center; border: 0; border-radius: 9px; background: var(--c); color: var(--on); font-size: 16px; cursor: pointer; }
  .np-send:disabled { opacity: .45; cursor: default; }
  .np-emoji { gap: 2px; justify-content: space-between; }
  .np-emoji button { width: 32px; height: 32px; display: grid; place-items: center; padding: 0; border: 0; border-radius: 9px; background: none; font-size: 18px; line-height: 1; cursor: pointer; }
  .np-emoji button:hover:not(:disabled), .np-emoji .on { background: var(--hover-strong); }
  .np-emoji button:disabled { opacity: .5; }
  .np-btn:focus-visible, .np-x:focus-visible, .np-send:focus-visible, .np-emoji button:focus-visible { outline: 2px solid var(--c); outline-offset: 1px; }
  .np-spin { animation: np-spin .8s linear infinite; }
  @keyframes np-spin { to { transform: rotate(360deg) } }

  .np-bar { position: absolute; left: 0; right: 0; bottom: 0; height: 2px; background: var(--c); opacity: .6; transform-origin: left center; animation: np-bar var(--ttl) linear forwards; }
  .np.hov .np-bar { animation-play-state: paused; }
  @keyframes np-bar { from { transform: scaleX(1) } to { transform: scaleX(0) } }

  @media (prefers-reduced-motion: reduce) { .np-card, .np-bar { animation: none !important; } }
</style>
