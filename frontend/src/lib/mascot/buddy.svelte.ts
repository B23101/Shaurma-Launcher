import { App, on } from '../wails'
import { getLanguage, t } from '../i18n.svelte'
import { windowActive } from '../ui/windowActive.svelte'
import type { SocialState } from '../types'
import { mascots } from './mascots.svelte'
import { bondBy, mood, muse, phrase, react, readMemory, suggest, type Button, type Deed, type Happening, type Memory, type Pack, type Scene, type Thought } from './mind'
import { answer } from './talk'
import { findInCatalog, installCard, openSection, openTab, sections, type Doer, type Outcome } from './errand'
import { watchPlayer } from './notice'
import { choose, winning, type Cells, type Mark } from './tictactoe'

/** Що лаунчер розповідає персонажеві й що дозволяє йому робити. */
export interface World {
  page: string
  pack: string
  packs: Pack[]
  playing: string[]
  launch(id: string): void
  openPack(id: string): void
  openPage(page: string): void
  /** Відкриває каталог, зокрема для вибраної збірки. */
  openCatalog(pack: string, type: string): void
}

/** Тіло, яким персонаж зараз користується: велике на сторінці збірок або зменшене на інших. */
export interface BuddyBody {
  act(motion: string, ms: number): void
  /** Кличе друга в гості; false — ніхто не прийшов. */
  invite(): Promise<boolean>
  /** Чіпляється за курсор; false — не дістав. */
  ride(): Promise<boolean>
  /** Визирає велетнем з-за краю вікна й тицяє в якусь кнопку. */
  loom(): Promise<boolean>
  /** Цупить збірки зі сторінки; false — красти нічого. */
  raid(): boolean
  /** Оновлює місце над головою, де висить хмаринка. */
  settle(): void
  /** Дає руки для справи на сторінці. shy — зупинитися, щойно гравець ворухне мишею. */
  work(job: (d: Doer) => Promise<void>, shy?: boolean): Promise<void>
}

export interface Line { id: number; mine: boolean; text: string; buttons: Button[] }

const KEY = 'shaurma.companion'
const LOG = 40

/** Партія в хрестики-нулики: you — позначка гравця, mine — його хід. */
export interface Game { cells: Cells; you: Mark; mine: boolean; line: number[] | null; over: '' | 'won' | 'lost' | 'draw'; say: string; won: number; lost: number }

export const buddy = $state<{ game: Game | null; errand: boolean; /** Їде на курсорі, цупить збірки або визирає велетнем. */ busy: boolean; line: Line | null; chat: boolean; log: Line[]; thinking: boolean; near: boolean; spot: { x: number; y: number } | null }>({
  game: null, errand: false, busy: false, line: null, chat: false, log: [], thinking: false, near: false, spot: null,
})

let memory: Memory | null = null
let world: (() => World) | null = null
let body: BuddyBody | null = null
let lastWord = 0, touched = Date.now(), spotted = 0, place = ''
let greeted = false
let nextId = 1
let hide: ReturnType<typeof setTimeout> | undefined
const since = new Map<string, number>() // коли запущено кожну збірку
let online: Map<string, string> | null = null // хто з друзів у мережі
let waiting: { what: Happening; at: number } | null = null // сталося, поки гравець не дивився на лаунчер

function mind(): Memory {
  if (!memory) {
    let raw: string | null = null
    try { raw = localStorage.getItem(KEY) } catch { /* сховище недоступне: пам'ять лише до закриття */ }
    memory = readMemory(raw, Date.now())
  }
  return memory
}
function keep() {
  try { localStorage.setItem(KEY, JSON.stringify(mind())) } catch { /* сховище недоступне */ }
}

const level = () => mascots.view?.settings.talk ?? 'normal'
export const idleSeconds = () => (Date.now() - touched) / 1000

function scene(): Scene {
  const w = world?.()
  return {
    page: w?.page ?? '', pack: w?.pack ?? '', packs: w?.packs ?? [], playing: w?.playing ?? [],
    onPage: spotted, idle: idleSeconds(), roam: !!mascots.view?.settings.roam,
    section: w?.pack ? openSection() : '', up: performance.now() / 60_000,
  }
}

function put(text: string, buttons: Button[], mine = false): Line {
  const line = { id: nextId++, mine, text, buttons }
  buddy.log = [...buddy.log, line].slice(-LOG)
  return line
}

/** Вимовляє думку: хмаринкою над головою або рядком у відкритій розмові. */
function say(th: Thought, instead = '') {
  const text = instead || phrase(th.topic, t('mascot.say.' + th.topic, th.vars), mind())
  const buttons = th.buttons ?? []
  buddy.line = put(text, buttons)
  lastWord = Date.now()
  body?.settle()
  if (th.motion) body?.act(th.motion, 2600)
  linger()
  keep()
}

/** Хмаринка зникає сама; з кнопками чекає довше. */
export function linger() {
  clearTimeout(hide)
  const line = buddy.line
  if (line) hide = setTimeout(() => { if (buddy.line === line) buddy.line = null }, line.buttons.length ? 18_000 : 2800 + line.text.length * 65)
}
export const holdLine = () => clearTimeout(hide)
export const dropLine = () => { clearTimeout(hide); buddy.line = null }

export function feel(what: Happening) {
  if (!world) return
  if (what.kind === 'noticed' || what.kind === 'prank') {
    // На дрібниці озивається лише тоді, коли нічим не зайнятий: переказувати їх пізніше нема сенсу.
    if (what.kind === 'noticed' && (buddy.errand || buddy.game || buddy.chat || buddy.near || buddy.line || buddy.busy || !greeted || !windowActive.active)) return
    const th = react(what, scene(), mind(), level(), Date.now(), lastWord)
    if (th) say(th)
    return
  }
  // Посеред справи чи гри його не відволікають події; на удар він озивається завжди.
  if ((buddy.errand || buddy.game || buddy.busy) && what.kind !== 'hit' && what.kind !== 'caught' && what.kind !== 'thrown' && what.kind !== 'started') { waiting = { what, at: Date.now() }; return }
  // Поки вікно не активне, його все одно не чують: важливе він скаже, коли гравець повернеться.
  if (!windowActive.active && what.kind !== 'started') { waiting = { what, at: Date.now() }; return }
  const th = react(what, scene(), mind(), level(), Date.now())
  if (th) say(th)
  else keep()
}

const settings = (patch: { roam?: boolean; ai?: boolean }) => {
  const v = mascots.view
  if (v) App.SaveMascotSettings({ ...v.settings, ...patch }).catch(() => {})
}

/** Дістається кнопки в бічній панелі чи сітці, а тоді відкриває. Немає тіла чи самої кнопки — відкриває одразу. */
async function reachAnd(selector: string, open: () => void) {
  if (!body || buddy.errand) { open(); return }
  buddy.chat = false
  await body.work(async (d) => {
    await approach(d, selector)
    if (d.on()) open()
    await pause(700)
  })
}
async function approach(d: Doer, selector: string) {
  const el = visible(selector)
  if (!el) return
  el.scrollIntoView({ block: 'nearest' })
  await d.touch(el)
}
const visible = (selector: string) => [...document.querySelectorAll<HTMLElement>(selector)].find((e) => e.offsetWidth > 4 && getComputedStyle(e).visibility !== 'hidden')
const navButton = (page: string) => `.sidebar .nav-item[data-page="${CSS.escape(page)}"]`
const packButton = (id: string) => `:is(.sidebar .sb-pack, .tile-grid > .inst-tile)[data-pack-id="${CSS.escape(id)}"]`

const playButton = (id: string) => `${packButton(id)} :is(.sp-play, .it-play)`

/** Сам добирається до кнопки «Грати»: де її не видно, спершу заходить на сторінку збірок, а тоді в саму збірку. */
async function launchFor(pack: string) {
  if (!body || buddy.errand) { world?.().launch(pack); return }
  buddy.chat = false
  await body.work(async (d) => {
    const play = () => (world?.().pack === pack ? '.play-launch-btn:not(.launch-stop-btn)' : playButton(pack))
    if (!visible(play()) && world?.().page !== 'instances') {
      await approach(d, navButton('instances'))
      if (d.on()) { world?.().openPage('instances'); await pause(600) }
    }
    if (d.on() && !visible(play())) {
      await approach(d, packButton(pack))
      if (d.on()) { world?.().openPack(pack); await pause(800) }
    }
    if (d.on()) await approach(d, play())
    // Запустити просили прямо: навіть якщо його перебили дорогою, гра стартує.
    if (!world?.().playing.includes(pack)) world?.().launch(pack)
    await pause(700)
  })
}

/** walk — персонаж сам добирається до потрібної кнопки, а не відкриває одразу. */
async function perform(d: Deed, walk = false) {
  const m = mind(), w = world?.()
  switch (d.kind) {
    case 'launch': if (walk) void launchFor(d.pack); else w?.launch(d.pack); break
    case 'open': if (walk) void reachAnd(packButton(d.pack), () => w?.openPack(d.pack)); else w?.openPack(d.pack); break
    case 'page': if (walk) void reachAnd(navButton(d.page), () => w?.openPage(d.page)); else w?.openPage(d.page); break
    case 'motion': body?.act(d.motion, 6000); break
    case 'quiet': m.quietUntil = Date.now() + 3_600_000; break
    case 'play': startGame(); break
    case 'ride': case 'giant': case 'steal': {
      buddy.chat = buddy.near = false
      if (walk) await pause(900) // спершу договорити
      const ok = d.kind === 'ride' ? await body?.ride() : d.kind === 'giant' ? await body?.loom() : body?.raid()
      if (!ok) say({ topic: 'cant.' + d.kind, motion: 'shrug' })
      break
    }
    case 'section': void showSections(d.pack, d.section); break
    case 'find': void findFor(d.name, d.type, d.pack, d.install); break
    case 'friend': if (!(await body?.invite())) say({ topic: 'noCome', motion: 'think', buttons: [{ label: 'play', deed: { kind: 'play' } }, { label: 'later', deed: { kind: 'ok' } }] }); break
  }
  keep()
}

// ── Справи на сторінці ──

const pause = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))
const report = (o: Outcome, topics: Partial<Record<Outcome, string>>, vars?: Thought['vars']) => {
  const topic = topics[o]
  if (topic) say({ topic, vars, motion: o === 'done' ? 'cheer' : 'think' })
}

async function showSections(pack: string, section: string) {
  const w = world?.()
  if (!w || !body) return
  buddy.chat = false
  await body.work(async (d) => {
    if (w.pack !== pack) {
      await approach(d, packButton(pack))
      if (!d.on()) return
      w.openPack(pack)
      await pause(500)
    }
    if (section) { report(await openTab(d, section), { missing: 'noSection' }); return }
    // Екскурсія: кілька розділів поспіль, про кожен слово.
    for (let i = 0; i < 40 && d.on() && !sections().length; i++) await pause(100)
    for (const s of ['content', 'worlds', 'gallery', 'servers', 'perf'].filter((x) => sections().includes(x)).slice(0, 4)) {
      if ((await openTab(d, s)) !== 'done') return
      say({ topic: 'in.' + s })
      await pause(3200)
      if (!d.on()) return
    }
    say({ topic: 'tourEnd', motion: 'cheer' })
  })
}

async function findFor(name: string, type: Extract<Deed, { kind: 'find' }>['type'], pack: string, install = false) {
  if (!body) return
  buddy.chat = false
  await body.work(async (d) => {
    if (world?.().page !== 'browser') await approach(d, navButton('browser'))
    if (!d.on()) return
    world?.().openCatalog(pack, type)
    await pause(500)
    if (!install) { report(await findInCatalog(d, name, type), { done: 'found', missing: 'notFound', similar: 'foundSimilar' }, { name }); return }
    const target = scene().packs.find((p) => p.id === pack)?.name ?? ''
    report(await findInCatalog(d, name, type, installCard(!!pack, type)),
      { done: pack ? 'installing' : 'installingPack', already: 'alreadyThere', choose: 'chooseTarget', blocked: 'cantInstall', missing: 'notFound', similar: 'foundSimilar' }, { name, pack: target })
  })
}

/** Поки гравець відійшов, зазирає в сусідній розділ збірки й повертає той, що був відкритий. */
export async function peek() {
  const from = openSection()
  const list = ['content', 'worlds', 'gallery', 'files', 'servers'].filter((s) => s !== from && sections().includes(s))
  if (!body || !from || !list.length) return
  const to = list[Math.floor(Math.random() * list.length)]
  let looked = false
  await body.work(async (d) => {
    looked = (await openTab(d, to)) === 'done'
    if (!looked) return
    if (level() !== 'off' && Date.now() >= mind().quietUntil) say({ topic: 'in.' + to })
    for (let i = 0; i < 50 && d.on(); i++) await pause(100)
    if (d.on() && (await openTab(d, from)) === 'done') looked = false
  }, true)
  // Гравець повернувся раніше: його розділ відкривається одразу, без пробіжки.
  if (looked && openSection() === to) document.querySelector<HTMLElement>(`.tabbar .tab-btn[data-section="${from}"]`)?.click()
}

// ── Хрестики-нулики ──

const word = (topic: string) => phrase(topic, t('mascot.say.' + topic), mind())
let round = 0

export function startGame() {
  const last = buddy.game, m = mind()
  round++
  dropLine()
  buddy.chat = false
  // Хрестики ходять першими; у новій партії ролі міняються.
  const you: Mark = last?.you === 'x' ? 'o' : 'x'
  buddy.game = { cells: Array(9).fill(''), you, mine: you === 'x', line: null, over: '', say: word(you === 'x' ? 'g.youFirst' : 'g.meFirst'), won: m.won, lost: m.lost }
  body?.settle()
  if (you === 'o') void reply()
}
export function closeGame() { round++; buddy.game = null; buddy.near = false }

export function move(i: number) {
  const g = buddy.game
  if (!g || !g.mine || g.over || g.cells[i]) return
  g.cells[i] = g.you
  g.mine = false
  if (!finish()) void reply()
}

async function reply() {
  const my = round, me: Mark = buddy.game?.you === 'x' ? 'o' : 'x'
  body?.act('think', 5000)
  await pause(700 + Math.random() * 700)
  if (my !== round || !buddy.game) return
  body?.act('draw', 700)
  await pause(350)
  const g = buddy.game
  if (my !== round || !g) return
  g.cells[choose(g.cells, me)] = me
  if (finish()) return
  g.mine = true
  g.say = word('g.yourTurn')
}

/** Підбиває підсумок, якщо партію закінчено. */
function finish(): boolean {
  const g = buddy.game
  if (!g) return true
  g.line = winning(g.cells)
  if (!g.line && g.cells.includes('')) return false
  const m = mind()
  g.over = !g.line ? 'draw' : g.cells[g.line[0]] === g.you ? 'won' : 'lost'
  if (g.over === 'won') g.lost = ++m.lost
  if (g.over === 'lost') g.won = ++m.won
  bondBy(m, 1)
  g.say = word('g.' + g.over)
  body?.act(g.over === 'won' ? 'sorry' : g.over === 'lost' ? 'cheer' : 'think', 2600)
  keep()
  return true
}

/** Натиснуто кнопку під реплікою. */
export function press(line: Line, d: Deed) {
  const m = mind(), now = Date.now()
  buddy.log = buddy.log.map((l) => (l.id === line.id ? { ...l, buttons: [] } : l))
  dropLine()
  switch (d.kind) {
    case 'launch': bondBy(m, 2); say({ topic: 'accepted', motion: 'cheer' }); break
    case 'no': m.refused[d.pack] = now; say({ topic: 'declined' }); break
    case 'other': {
      const next = suggest(scene(), m, now, Math.random, d.pack)
      say(next ?? { topic: 'r.noPack', motion: 'think' })
      break
    }
    case 'roam': m.roamAsked = true; if (d.on) settings({ roam: true }); say({ topic: d.on ? 'roamYes' : 'roamNo', motion: d.on ? 'cheer' : undefined }); break
    case 'ai': settings({ ai: true }); say({ topic: 'aiYes', motion: 'cheer' }); break
  }
  void perform(d, true)
}

/** Гравець щось написав персонажеві. */
export async function tell(text: string, name: string) {
  text = text.trim().slice(0, 500)
  if (!text || buddy.thinking) return
  const now = Date.now()
  put(text, [], true)
  const s = scene()
  const a = answer(text, s, mind(), [...(online?.values() ?? [])], now)
  if (!a.unknown) {
    say(a.thought)
    if (a.deed) void perform(a.deed, true)
    return
  }
  if (!mascots.view?.settings.ai) {
    // Дозвіл на ШІ просить раз на добу, далі зізнається, що не зрозумів.
    if (now - (mind().said.aiAsk ?? 0) < 86_400_000) { say(a.thought); return }
    mind().said.aiAsk = now
    say({ topic: 'aiAsk', motion: 'think', buttons: [{ label: 'ai', deed: { kind: 'ai' } }, { label: 'later', deed: { kind: 'ok' } }] })
    return
  }
  buddy.thinking = true
  body?.act('think', 20_000)
  try {
    const r = await App.AskMascot({
      name, lang: getLanguage(), mood: mood(mind(), now), packs: s.packs.filter((p) => p.ready).map((p) => p.name),
      talk: buddy.log.slice(-10).map((l) => ({ mine: l.mine, text: l.text })),
    })
    const p = r.pack ? s.packs.find((x) => x.name === r.pack) : undefined
    say({ topic: 'ai', motion: 'wave', buttons: p ? [{ label: 'go', deed: { kind: 'launch', pack: p.id } }, { label: 'later', deed: { kind: 'ok' } }] : [] }, r.say)
  } catch (e) {
    console.warn('[companion]', e)
    say({ topic: 'aiFail', motion: 'sorry' })
  } finally { buddy.thinking = false }
}

/** Персонаж приходить до тями: дивиться, слухає події й час від часу щось каже. Повертає зупинку. */
export function wakeBuddy(w: () => World, b: BuddyBody): () => void {
  world = w; body = b
  const touch = () => { touched = Date.now() }
  for (const e of ['pointermove', 'pointerdown', 'keydown', 'wheel'] as const) window.addEventListener(e, touch, { passive: true, capture: true })

  const track = (friends: SocialState['friends']) => {
    const now = new Map(friends.filter((f) => f.presence?.status && f.presence.status !== 'offline').map((f) => [f.accountId, f.nickname]))
    const came = online ? [...now].find(([id]) => !online!.has(id)) : undefined
    online = now
    if (came) feel({ kind: 'friendOn', name: came[1] })
  }
  App.GetFriendsState().then((s) => { if (s?.loggedIn && !online) track(s.friends ?? []) }).catch(() => {})

  const off = [
    on('build:started', (e: { buildId: string; startedAt?: number }) => { since.set(e.buildId, e.startedAt || Date.now()); feel({ kind: 'started', pack: e.buildId }) }),
    on('build:exit', (e: { buildId: string; code: number; wasUserStop?: boolean }) => {
      const from = since.get(e.buildId)
      since.delete(e.buildId)
      if (e.code !== 0 && !e.wasUserStop) feel({ kind: 'crashed', pack: e.buildId })
      else if (from) feel({ kind: 'ended', pack: e.buildId, minutes: Math.round((Date.now() - from) / 60_000) })
    }),
    on('download:complete', (id?: string) => { if (typeof id === 'string' && id) feel({ kind: 'installed', pack: id }) }),
    on('friends:update', (s: Partial<SocialState>) => { if (Array.isArray(s?.friends)) track(s.friends) }),
  ]

  const watch = watchPlayer(feel, (id) => scene().packs.find((p) => p.id === id)?.name ?? '')

  let hello = greeted ? 0 : 4
  const timer = setInterval(() => {
    if (!windowActive.active) return
    const s = scene(), here = s.page + '/' + s.pack + '/' + s.section
    watch.tick(s.page)
    if (here !== place) { place = here; spotted = 0 } else spotted++
    // Поверх сторінки відкрито діалог: персонажа за ним не видно.
    if (buddy.chat || buddy.near || buddy.game || buddy.errand || buddy.busy || buddy.line || buddy.thinking || document.querySelector('.ui-overlay')) return
    if (hello && --hello === 0) { greeted = true; feel({ kind: 'hello' }); return }
    if (waiting) {
      const { what, at } = waiting
      waiting = null
      if (Date.now() - at < 30 * 60_000) { feel(what); return }
    }
    if (hello) return
    const th = muse(scene(), mind(), level(), lastWord, Date.now())
    if (th) say(th)
  }, 1000)

  return () => {
    clearInterval(timer)
    watch.stop()
    for (const f of off) f()
    for (const e of ['pointermove', 'pointerdown', 'keydown', 'wheel'] as const) window.removeEventListener(e, touch, { capture: true })
    dropLine()
    closeGame()
    buddy.chat = buddy.near = false
    buddy.spot = null
    if (world === w) { world = null; body = null }
    keep()
  }
}
