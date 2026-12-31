/**
 * Характер персонажа: що він помічає, що про це думає і що пам'ятає. Тут лише правила, без сторінки й таймерів:
 * подія чи спостереження на вході, думка (тема репліки, рух, кнопки) на виході. Самі слова — у перекладах, mascot.say.*.
 */

import type { Find } from './errand'

export interface Pack { id: string; name: string; ready: boolean; seconds: number }

/** Що персонаж бачить цієї миті. Час у секундах. */
export interface Scene {
  page: string
  /** Відкрита сторінка збірки; порожньо — жодна. */
  pack: string
  onPage: number
  /** Скільки гравець нічого не чіпав. */
  idle: number
  packs: Pack[]
  /** Запущені збірки. */
  playing: string[]
  roam: boolean
  /** Відкритий розділ на сторінці збірки. */
  section: string
  /** Скільки хвилин відкрито лаунчер. */
  up: number
}

export type Deed =
  | { kind: 'launch' | 'open'; pack: string }
  | { kind: 'other' | 'no'; pack: string }
  | { kind: 'page'; page: string }
  /** Самому добігти й відкрити розділ збірки; порожній — показати кілька розділів. */
  | { kind: 'section'; pack: string; section: string }
  /** install — не лише знайти, а й поставити у збірку pack. */
  | { kind: 'find'; name: string; type: Find; pack: string; install?: boolean }
  | { kind: 'motion'; motion: string }
  | { kind: 'roam'; on: boolean }
  | { kind: 'friend' | 'quiet' | 'ai' | 'ok' | 'play' }
  /** Причепитися до курсора, визирнути велетнем, поцупити збірки. */
  | { kind: 'ride' | 'giant' | 'steal' }

export interface Button { label: string; deed: Deed }
export interface Thought {
  topic: string
  vars?: Record<string, string | number>
  motion?: string
  buttons?: Button[]
}

export interface Memory {
  /** Коли познайомились і коли бачились востаннє. */
  met: number
  seen: number
  /** Дружба, 0–100: росте від розмов і спільної гри, падає від ударів. */
  bond: number
  nick: string
  /** Коли востаннє говорив на тему і яку саме фразу сказав. */
  said: Record<string, number>
  phrase: Record<string, number>
  /** Нещодавно сказані фрази кожної теми: спершу звучать решта. */
  heard: Record<string, number[]>
  /** Коли запускали збірку й коли від неї відмовились. */
  started: Record<string, number>
  refused: Record<string, number>
  sulkUntil: number
  quietUntil: number
  roamAsked: boolean
  /** Рахунок у хрестики-нулики: скільки разів виграв персонаж і скільки гравець. */
  won: number
  lost: number
}

export type TalkLevel = 'off' | 'rare' | 'normal' | 'often'
export type Happening =
  | { kind: 'hello' | 'back' | 'hit' | 'thrown' }
  | { kind: 'started' | 'installed' | 'crashed'; pack: string }
  | { kind: 'ended'; pack: string; minutes: number }
  | { kind: 'friendOn' | 'guest'; name: string }
  /** Його вдарили з повними кишенями; left — скільки збірок ще лишилося. */
  | { kind: 'caught'; left: number }
  /** Його власна витівка: про неї він каже одразу. */
  | { kind: 'prank'; topic: string; motion?: string; vars?: Thought['vars'] }
  /** Гравець щось зробив у лаунчері. every — пауза теми, хвилин. */
  | { kind: 'noticed'; topic: string; every: number; motion?: string; vars?: Thought['vars'] }

// Скільки секунд помовчати після попередніх слів, перш ніж озватися на дію гравця.
const GAP: Record<TalkLevel, number> = { off: Infinity, rare: 180, normal: 25, often: 8 }
const MIN = 60_000, HOUR = 60 * MIN, DAY = 24 * HOUR
const PACE: Record<TalkLevel, number> = { off: Infinity, rare: 10 * MIN, normal: 3 * MIN, often: MIN }

export const newMemory = (now: number): Memory => ({
  met: now, seen: 0, bond: 10, nick: '', said: {}, phrase: {}, heard: {}, started: {}, refused: {}, sulkUntil: 0, quietUntil: 0, roamAsked: false, won: 0, lost: 0,
})

/** Збережена пам'ять могла бути неповною чи зіпсованою: бракує поля — береться типове. */
export function readMemory(raw: string | null, now: number): Memory {
  const m = newMemory(now)
  try {
    const old = JSON.parse(raw ?? '')
    for (const k of Object.keys(m) as (keyof Memory)[]) {
      if (old && old[k] !== null && typeof old[k] === typeof m[k]) (m as unknown as Record<string, unknown>)[k] = old[k]
    }
  } catch { /* перша зустріч */ }
  return m
}

export const bondBy = (m: Memory, d: number) => { m.bond = Math.max(0, Math.min(100, m.bond + d)) }
export const sulking = (m: Memory, now: number) => m.sulkUntil > now
export function mood(m: Memory, now: number): string {
  const h = new Date(now).getHours()
  return sulking(m, now) ? 'offended' : h < 6 ? 'sleepy' : m.bond >= 40 ? 'happy' : 'calm'
}

const pick = <T>(list: T[], rnd: () => number): T => list[Math.min(list.length - 1, Math.floor(rnd() * list.length))]
const nameOf = (s: Scene, id: string) => s.packs.find((p) => p.id === id)?.name ?? ''

/** Яку збірку порадити: улюблену, забуту або ще не випробувану. Від чого відмовились, про те добу мовчить. */
export function suggest(s: Scene, m: Memory, now: number, rnd: () => number, except = ''): Thought | null {
  const pool = s.packs.filter((p) => p.ready && p.id !== except && !s.playing.includes(p.id) && now - (m.refused[p.id] ?? 0) > DAY)
  if (!pool.length) return null
  const last = (p: Pack) => m.started[p.id] ?? 0
  const loved = pool.filter((p) => p.seconds >= 3 * 3600).sort((a, b) => b.seconds - a.seconds).slice(0, 3)
  const forgotten = pool.filter((p) => p.seconds > 600 && last(p) > 0 && now - last(p) > 7 * DAY)
  const fresh = pool.filter((p) => p.seconds < 60 && !last(p))
  const [topic, list] = pick(([['suggestLoved', loved], ['suggestForgotten', forgotten], ['suggestNew', fresh]] as [string, Pack[]][]).filter(([, l]) => l.length), rnd) ?? ['suggest', pool]
  const p = pick(list, rnd)
  const buttons: Button[] = [{ label: 'go', deed: { kind: 'launch', pack: p.id } }]
  if (pool.length > 1) buttons.push({ label: 'other', deed: { kind: 'other', pack: p.id } })
  buttons.push({ label: 'later', deed: { kind: 'no', pack: p.id } })
  return { topic, vars: { pack: p.name, hours: Math.round(p.seconds / 3600) }, motion: 'think', buttons }
}

// Спостереження за важливістю: перше, що підходить і про що давно не говорили. every — пауза теми, хвилин.
interface Rule { topic: string; every: number; when: (s: Scene, m: Memory, now: number) => boolean; think: (s: Scene, m: Memory, now: number, rnd: () => number) => Thought | null; soon?: boolean }
const plain = (topic: string, motion?: string, buttons?: Button[]) => (): Thought => ({ topic, motion, buttons })
const visits = (page: string, every = 120): Rule => ({ topic: 'at.' + page, every, when: (s) => s.page === page && !s.pack && s.onPage >= 6 && s.onPage < 60, think: plain('at.' + page, 'look') })
const home = (s: Scene) => s.page === 'instances' && !s.pack

const rules: Rule[] = [
  { topic: 'noPacks', every: 60, when: (s) => home(s) && !s.packs.length && s.onPage > 15, think: plain('noPacks', 'think', [{ label: 'catalog', deed: { kind: 'page', page: 'browser' } }]) },
  { topic: 'askRoam', every: 0, when: (s, m) => home(s) && !s.roam && !m.roamAsked && s.onPage > 25, think: plain('askRoam', 'wave', [{ label: 'yes', deed: { kind: 'roam', on: true } }, { label: 'no', deed: { kind: 'roam', on: false } }]) },
  // Довго переглядає збірки й нічого не запускає.
  { topic: 'suggest', every: 12, soon: true, when: (s) => home(s) && s.onPage > 45 && s.idle < 30 && !s.playing.length, think: (s, m, now, rnd) => suggest(s, m, now, rnd) },
  { topic: 'packLong', every: 20, soon: true, when: (s) => !!s.pack && s.onPage > 90 && s.idle < 60 && !s.playing.length && !!s.packs.find((p) => p.id === s.pack)?.ready, think: (s) => ({ topic: 'packLong', vars: { pack: nameOf(s, s.pack) }, motion: 'wave', buttons: [{ label: 'go', deed: { kind: 'launch', pack: s.pack } }, { label: 'later', deed: { kind: 'ok' } }] }) },
  { topic: 'browserLong', every: 25, soon: true, when: (s) => s.page === 'browser' && s.onPage > 150 && s.idle < 60, think: plain('browserLong', 'think') },
  visits('browser'), visits('wardrobe'), visits('servers'), visits('friends'), visits('settings'), visits('analytics'),
  ...['content', 'worlds', 'gallery', 'servers', 'files', 'perf'].map((x): Rule => ({ topic: 'in.' + x, every: 60, soon: true, when: (s) => !!s.pack && s.section === x && s.onPage >= 5, think: plain('in.' + x, 'spy') })),
  { topic: 'newYear', every: 300, soon: true, when: (_s, _m, now) => { const d = new Date(now); return (d.getMonth() === 11 && d.getDate() === 31) || (d.getMonth() === 0 && d.getDate() < 3) }, think: plain('newYear', 'cheer') },
  { topic: 'halloween', every: 300, soon: true, when: (_s, _m, now) => { const d = new Date(now); return d.getMonth() === 9 && d.getDate() === 31 }, think: plain('halloween', 'spy') },
  { topic: 'longSit', every: 120, when: (s) => s.up > 120 && s.idle < 60 && !s.playing.length, think: plain('longSit', 'stretch') },
  { topic: 'manyPacks', every: 720, when: (s) => home(s) && s.packs.length >= 15 && s.onPage > 15, think: (s) => ({ topic: 'manyPacks', vars: { count: s.packs.length }, motion: 'spy' }) },
  { topic: 'gaming', every: 45, when: (s) => s.playing.length > 0 && s.onPage > 10, think: (s) => ({ topic: 'gaming', vars: { pack: nameOf(s, s.playing[0]) }, motion: 'spy' }) },
  { topic: 'bored', every: 20, when: (s) => s.idle > 90 && s.idle < 240, think: plain('bored', 'yawn') },
  { topic: 'morning', every: 720, when: (_s, _m, now) => { const h = new Date(now).getHours(); return h >= 6 && h < 10 }, think: plain('morning', 'stretch') },
  { topic: 'friday', every: 720, when: (_s, _m, now) => { const d = new Date(now); return d.getDay() === 5 && d.getHours() >= 15 }, think: plain('friday', 'dance') },
  { topic: 'weekend', every: 720, when: (_s, _m, now) => [0, 6].includes(new Date(now).getDay()), think: plain('weekend', 'cheer') },
  { topic: 'evening', every: 720, when: (_s, _m, now) => { const h = new Date(now).getHours(); return h >= 19 && h < 23 }, think: plain('evening', 'sit') },
  { topic: 'night', every: 180, when: (_s, _m, now) => new Date(now).getHours() < 5, think: plain('night', 'sit') },
  { topic: 'thought', every: 4, when: (s) => s.onPage > 20 && s.idle < 300, think: (_s, _m, _now, rnd) => ({ topic: 'thought', motion: pick(['look', 'think', 'shrug', 'spy', 'crossed'], rnd) }) },
]

/** Думка вголос; null — зараз краще помовчати. lastWord — коли персонаж говорив востаннє. */
export function muse(s: Scene, m: Memory, level: TalkLevel, lastWord: number, now: number, rnd: () => number = Math.random): Thought | null {
  if (level === 'off' || now < m.quietUntil || sulking(m, now) || s.idle > 300) return null
  for (const r of rules) {
    if (now - lastWord < PACE[level] / (r.soon ? 3 : 1)) continue
    if (now - (m.said[r.topic] ?? 0) < r.every * MIN || !r.when(s, m, now)) continue
    const thought = r.think(s, m, now, rnd)
    if (!thought) continue
    m.said[r.topic] = now
    return thought
  }
  return null
}

/** Відгук на подію; null — нічого казати. Пам'ять оновлюється, навіть коли він мовчить. */
export function react(h: Happening, s: Scene, m: Memory, level: TalkLevel, now: number, lastWord = 0): Thought | null {
  const hush = level === 'off' || now < m.quietUntil
  const once = (topic: string, minutes: number) => {
    if (now - (m.said[topic] ?? 0) < minutes * MIN) return false
    m.said[topic] = now
    return true
  }
  switch (h.kind) {
    case 'hello': {
      const away = m.seen ? now - m.seen : 0, first = !m.seen
      if (first || away > 12 * HOUR) bondBy(m, 1)
      m.seen = now
      if (hush) return null
      if (first) return { topic: 'helloFirst', motion: 'wave' }
      if (away > 3 * DAY) return { topic: 'helloAway', vars: { days: Math.floor(away / DAY) }, motion: 'cheer' }
      if (away < 30 * MIN) return null
      if (m.nick && m.bond >= 20) return { topic: 'helloNick', vars: { nick: m.nick }, motion: 'wave' }
      const hour = new Date(now).getHours()
      return { topic: hour < 5 ? 'helloNight' : hour < 11 ? 'helloMorning' : 'hello', motion: 'wave' }
    }
    case 'back': return hush || !once('back', 30) ? null : { topic: 'back', motion: 'wave' }
    case 'started': {
      const again = now - (m.started[h.pack] ?? 0) < 30 * MIN
      m.started[h.pack] = now
      bondBy(m, 1)
      const pack = nameOf(s, h.pack)
      return hush || !pack ? null : { topic: again ? 'startedAgain' : 'started', vars: { pack }, motion: 'cheer' }
    }
    case 'ended': {
      const pack = nameOf(s, h.pack)
      if (hush || !pack) return null
      if (h.minutes < 3) return { topic: 'endedQuick', vars: { pack }, motion: 'shrug' }
      return { topic: h.minutes >= 120 ? 'endedLong' : 'ended', vars: { pack, hours: Math.round(h.minutes / 60), minutes: h.minutes }, motion: 'wave' }
    }
    case 'crashed': {
      const pack = nameOf(s, h.pack)
      const again = !once('crashed:' + h.pack, 30)
      return hush || !pack ? null : { topic: again ? 'crashedAgain' : 'crashed', vars: { pack }, motion: again ? 'facepalm' : 'sorry', buttons: [{ label: 'openPack', deed: { kind: 'open', pack: h.pack } }] }
    }
    case 'installed': {
      const pack = nameOf(s, h.pack)
      return hush || !pack || !once('installed', 2) ? null : { topic: 'installed', vars: { pack }, motion: 'cheer', buttons: [{ label: 'go', deed: { kind: 'launch', pack: h.pack } }, { label: 'later', deed: { kind: 'ok' } }] }
    }
    case 'friendOn': return hush || !once('friendOn:' + h.name, 60) || !once('friendOn', 5) ? null : { topic: 'friendOn', vars: { name: h.name }, motion: 'wave', buttons: [{ label: 'write', deed: { kind: 'page', page: 'friends' } }] }
    case 'guest': return hush ? null : { topic: 'guest', vars: { name: h.name } }
    // На удар і кидок озивається завжди: гравець сам його зачепив.
    case 'hit': {
      bondBy(m, -1)
      const row = now - (m.said.hit ?? 0) < 20_000 ? (m.phrase['hit.row'] ?? 0) + 1 : 1
      m.phrase['hit.row'] = row
      m.said.hit = now
      if (row < 4) return { topic: 'hit' }
      m.sulkUntil = now + 5 * MIN
      return { topic: 'angry' }
    }
    case 'thrown': return { topic: 'thrown' }
    case 'caught': return { topic: h.left ? 'caught' : 'caughtLast', vars: { left: h.left } }
    case 'prank': return hush ? null : { topic: h.topic, vars: h.vars, motion: h.motion }
    case 'noticed': {
      if (hush || sulking(m, now) || now - lastWord < GAP[level] * 1000 || !once(h.topic, h.every)) return null
      return { topic: h.topic, vars: h.vars, motion: h.motion }
    }
  }
}

/** Вибирає фразу з переліку через «|»: та, що вже звучала, повертається, лише коли сказано більшість решти. */
export function phrase(topic: string, text: string, m: Memory, rnd: () => number = Math.random): string {
  const list = text.split('|').map((x) => x.trim()).filter(Boolean)
  if (list.length < 2) return list[0] ?? ''
  const heard = (Array.isArray(m.heard[topic]) ? m.heard[topic] : []).slice(-Math.max(1, Math.floor(list.length * 0.7)))
  const i = pick(list.map((_, n) => n).filter((n) => !heard.includes(n)), rnd)
  m.heard[topic] = [...heard, i]
  return list[i]
}
