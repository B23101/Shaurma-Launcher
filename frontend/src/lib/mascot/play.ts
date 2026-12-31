import { App } from '../wails'
import { choose, winning, type Cells, type Mark } from './tictactoe'
import type { Tumbler } from './tumble'

/** Друг зі списку друзів, якого персонаж кличе погратися: ім'я та скін. Самому другові нічого не надсилається. */
export interface Friend { name: string; skin: string; cape?: string; slim: boolean }

export interface Actor {
  body: Tumbler
  act(motion: string | null): void
  /** Обличчям ліворуч (−1), праворуч (1) або до глядача (0). */
  look(dir: number): void
  /** Його забагато били: грати більше не хоче. */
  upset?(): boolean
}

/** Дошка на сторінці: середина й сторона в пікселях зони, позначки й виграшний ряд. */
export interface Board { x: number; y: number; size: number; cells: Cells; line: number[] | null }

const shuffle = <T>(list: T[]): T[] => list.map((v) => [Math.random(), v] as const).sort((a, b) => a[0] - b[0]).map(([, v]) => v)
const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))

// Скіни друзів, які вже заходили: гості бувають часто, тож удруге їх не завантажують.
const known = new Map<string, Friend>()

/** Випадковий друг, чий скін вдалося отримати; null — друзів чи скінів немає. */
export async function callFriend(): Promise<Friend | null> {
  try {
    const st = await App.GetFriendsState()
    if (!st?.loggedIn) return null
    for (const f of shuffle(st.friends ?? []).slice(0, 3)) {
      const same = known.get(f.nickname)
      if (same) return same
      try {
        const p = await App.LookupWardrobePlayer(f.nickname)
        const [skin, cape] = await Promise.all([App.GetWardrobeRemoteSkinDataURL(p.skinUrl), p.capeUrl ? App.GetWardrobeCapeDataURL(p.capeUrl).catch(() => '') : ''])
        if (!skin) continue
        const friend = { name: f.nickname, skin, cape: cape || undefined, slim: p.slimArms }
        known.set(f.nickname, friend)
        return friend
      } catch { /* у цього друга скіна немає: спробуємо іншого */ }
    }
  } catch { /* друзі недоступні */ }
  return null
}

/** Гість приходить з-за краю, вони граються й прощаються. alive стає false, коли сторінку закрили. Побитий гість тікає. */
export async function playTogether(host: Actor, guest: Actor, width: number, home: number, alive: () => boolean, onboard: (b: Board | null) => void): Promise<void> {
  const unit = host.body.at()?.unit ?? 0
  if (!unit || width < unit * 2.6) return
  // Приходить з того боку, де більше місця.
  const side = home > width / 2 ? -1 : 1
  const gap = unit * 1.25
  const outside = side < 0 ? -unit * 1.2 : width + unit * 1.2
  const all = [host, guest]
  const on = () => alive() && !guest.upset?.()
  const nap = async (ms: number) => { for (let left = ms; left > 0 && on(); left -= 100) await sleep(Math.min(left, 100)) }

  // Кого схопили чи кинули, той спершу встає; довше ніж 10 секунд на нього не чекають.
  const settle = async () => { for (let i = 0; i < 50 && on() && !all.every((a) => a.body.free()); i++) await sleep(200) }
  const go = async (a: Actor, to: number, run = false, beyond = false) => {
    if (!on()) return
    const from = a.body.at()?.x ?? to
    if (Math.abs(to - from) < unit * 0.05) return
    a.look(Math.sign(to - from)); a.act(run ? 'run' : 'walk')
    await a.body.walk(to, { pace: run ? 3.2 : 1.6, beyond })
    a.look(0); a.act(null)
  }
  const both = async (motion: string, ms: number, facing = true) => {
    if (!on()) return
    await settle()
    if (!on()) return
    host.look(facing ? side * 0.5 : 0); guest.look(facing ? -side * 0.5 : 0)
    for (const a of all) if (a.body.free()) a.act(motion)
    await nap(ms)
  }
  const meet = async () => { await settle(); const x = host.body.at()?.x ?? home; await go(guest, x + side * gap) }

  // Гість іде зі сторінки. Кого дорогою схопили, той лишається, доки його не відпустять, а тоді йде далі.
  const depart = async (motion: 'walk' | 'run', pace: number) => {
    while (alive()) {
      if (!guest.body.free()) { await sleep(200); continue }
      guest.look(side); guest.act(motion)
      if (await guest.body.walk(outside, { pace, beyond: true })) return
      guest.look(0); guest.act(null)
      await sleep(300)
      if (motion === 'walk' && guest.upset?.()) { await flee(); return }
    }
  }

  // Образився: щойно підведеться, щодуху біжить геть, а господар лишається винуватим.
  const flee = async () => {
    onboard(null)
    host.look(side * 0.5); host.act('sorry')
    await depart('run', 4)
    if (alive()) await sleep(900)
  }

  const ticTacToe = async () => {
    await settle()
    const wide = width >= unit * 4
    // Дошка стоїть між гравцями, а у вузькому вікні висить над ними.
    const span = wide ? unit * 2.3 : gap
    const near = Math.max(unit * 0.6, Math.min(width - unit * 0.6, home))
    const far = Math.max(unit * 0.6, Math.min(width - unit * 0.6, near + side * span))
    await go(host, far - side * span)
    await go(guest, far)
    const h = host.body.at(), g = guest.body.at()
    if (!on() || !h || !g) return
    const size = unit * (wide ? 1.05 : 1.2)
    const board: Board = { x: (h.x + g.x) / 2, y: Math.max(size / 2 + 8, h.y - unit * (wide ? 1.25 : 2.95)), size, cells: Array(9).fill(''), line: null }
    const show = () => onboard({ ...board, cells: [...board.cells] })
    try {
      show()
      let turn = Math.random() < 0.5 ? 0 : 1
      const marks: Mark[] = turn ? ['o', 'x'] : ['x', 'o'] // хрестики ходять першими
      const rest = () => { host.look(side); guest.look(-side); for (const a of all) if (a.body.free()) a.act('look') }
      rest()
      await nap(700)
      while (on() && !board.line && board.cells.includes('')) {
        await settle()
        if (!on()) return
        rest()
        all[turn].act('think')
        await nap(600 + Math.random() * 700)
        await settle()
        if (!on()) return
        all[turn].act(wide ? 'draw' : 'reach')
        await nap(350)
        if (!on()) return
        board.cells[choose(board.cells, marks[turn])] = marks[turn]
        board.line = winning(board.cells)
        show()
        await nap(450)
        if (!board.line) turn = 1 - turn
      }
      if (!on()) return
      host.look(0); guest.look(0)
      if (board.line) { all[turn].act('cheer'); all[1 - turn].act('sorry') } else for (const a of all) a.act('think')
      await nap(3200)
    } finally { if (alive()) onboard(null) }
  }

  guest.body.place(outside)
  host.look(side); host.act('wave')
  await go(guest, home + side * gap)
  await both('wave', 1800)

  const games = shuffle([
    () => both('dance', 6000, false),
    async () => { for (let i = 0; i < 3 && on(); i++) { await both('reach', 550); await both('cheer', 800) } },
    async () => { // наздоганяють одне одного
      await settle()
      const far = side < 0 ? unit * 0.6 : width - unit * 0.6
      for (const lap of [far, home, far, home]) {
        if (!on()) return
        await Promise.all([go(guest, lap + (lap === home ? side * gap : 0), true), sleep(350).then(() => go(host, lap === home ? home : lap - side * gap, true))])
      }
    },
    () => both('sit', 8000),
    ticTacToe,
    () => both('cheer', 3000, false),
  ]).slice(0, 3)
  for (const game of games) { if (!on()) break; await meet(); await game() }
  if (!alive()) return
  if (guest.upset?.()) { await flee(); return }

  await both('wave', 1800)
  if (guest.upset?.()) { await flee(); return }
  guest.act(null)
  await Promise.all([depart('walk', 1.6), go(host, home)])
}
