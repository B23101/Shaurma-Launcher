<script lang="ts">
  import { tick, untrack } from 'svelte'
  import MascotFigure from './MascotFigure.svelte'
  import type { MascotStage } from './mascot3d.svelte'
  import { pickMascot, type MascotItem } from './types'
  import { loadMascots, mascots } from './mascots.svelte'
  import { tossable, type TossView } from './toss'
  import MascotBody from './MascotBody.svelte'
  import MascotGuest from './MascotGuest.svelte'
  import MascotBoard from './MascotBoard.svelte'
  import { callFriend, playTogether, type Actor, type Board, type Friend } from './play'
  import { GRIP, tumbler, type Fall, type Tumbler } from './tumble'
  import { BUSY } from './toss'
  import { busy, fly, inSidebar, POCKETS, prey, returned, taken, temptation, theft, tileOf } from './theft.svelte'
  import MascotGiant from './MascotGiant.svelte'
  import { buttons, lurks, open, type Lurk } from './giant'
  import BuddyTalk from './BuddyTalk.svelte'
  import { peekable, type Doer } from './errand'
  import { buddy, dropLine, feel, idleSeconds, peek, wakeBuddy, type World } from './buddy.svelte'
  import { aside, whim } from './roam'
  import { plan, ruler, where, type Move, type Spot } from './parkour'
  import { CLIMB, HIT } from './poses'
  import { windowActive } from '../ui/windowActive.svelte'
  import { toast } from '../ui/toast.svelte'
  import { t as t9n } from '../i18n.svelte'

  // mini — персонаж супроводжує гравця на інших сторінках: зменшений, стоїть поверх них і сам ходить туди-сюди.
  let { mini = false, world }: { mini?: boolean; world: World } = $props()

  loadMascots()
  // Число тримається, доки сторінку відкрито: «щоразу інший» не міняється від кожної правки.
  let opened = $state(Math.random())
  let away = false
  $effect.pre(() => {
    if (mini) away = true
    else if (away) {
      away = false
      // Хто ходить усюди, той нікуди не зникав: замінювати його посеред ходи не можна.
      if (!untrack(() => mascots.view?.settings.roam)) opened = Math.random()
    }
  })
  const picked = $derived(pickMascot(mascots.view, opened))
  const alive = $derived(picked?.kind === 'character' && !picked.still)
  // На справу він іде зменшеним навіть там, де зазвичай великий: інакше не вміститься на кнопках.
  const small = $derived(mini || (alive && buddy.errand))
  const item = $derived(!small ? picked : picked && alive && (mascots.view?.settings.roam || buddy.errand) ? { ...picked, anim: 'life', pose: undefined, yaw: 0 } : null)
  const id = $derived(item?.id)
  const s = $derived.by(() => {
    const own = mascots.view?.settings
    return own && small ? { ...own, side: 'right' as const, opacity: 100, offsetX: 0, offsetY: 0, flip: false } : own
  })
  const height = $derived(small ? `${s?.roamSize}px` : `${s?.size}%`)
  let failed = $state('')
  let body = $state<HTMLElement | null>(null)
  let stage: MascotStage | null = null
  let v = $state.raw<TossView>({ x: 0, y: 0, angle: 0, squash: 0 })

  let man: Tumbler | null = null
  let dazed = $state(false)
  // Накрадене стирчить із чотирьох кишень штанів: двох по боках і двох ззаду.
  let loot = $state<{ id: string; side: boolean; slot: number; icon: string; glyph: string; color: string }[]>([])
  $effect(() => { const list = $state.snapshot(loot); untrack(() => stage?.pockets(list)) })

  // Що лишається при персонажі, коли сторінка міняє його розмір: місце, зріст і накрадене.
  let carry: { id: string; x: number; unit: number; loot: typeof loot; ids: string[]; side: string[] } | null = null
  // Місце й зріст перед зміною: після неї сторінка вже має нові розміри.
  let before: { x: number; unit: number } | null = null
  $effect.pre(() => { void id; void height; void s?.side; before = untrack(() => man?.at() ?? null) })
  /** Той самий персонаж плавно росте чи меншає там, де стояв, а тоді йде на своє місце. */
  function resume(t: Tumbler, el: HTMLElement, area: HTMLElement) {
    const was = carry
    carry = null
    if (!was || was.id !== id) return
    stage?.resize()
    const p = t.at(), st = stage?.stance(!!s?.flip)
    if (!p || !st) return
    const k = p.unit / was.unit, half = p.unit * 0.5, x = Math.max(half, Math.min(area.clientWidth - half, was.x))
    theft.ids = was.ids; theft.side = was.side
    loot = was.loot
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
    t.place(x)
    el.style.transformOrigin = `${el.offsetWidth / 2 + st.x + x - p.home}px ${el.offsetHeight - st.up}px`
    void el.animate([{ scale: 1 / k }, { scale: 1 }], { duration: 420, easing: 'cubic-bezier(.3,1.3,.5,1)' }).finished.catch(() => {}).then(() => {
      el.style.transformOrigin = ''
      if (man !== t || small || !t.free() || engaged() || Math.abs(x - p.home) < half) return
      void go(t, p.home, ++doing, Math.abs(x - p.home) > p.unit * 3)
    })
  }

  $effect(() => {
    void id; void s?.side; void height; void s?.offsetX; void s?.offsetY; void s?.flip
    const el = body, area = el?.parentElement
    if (!el || !area) return
    const person = untrack(() => item?.kind === 'character'), was = untrack(() => id ?? '')
    untrack(() => { failed = ''; v = { x: 0, y: 0, angle: 0, squash: 0 }; stage?.act(null); stage?.face(null) })
    if (!person) return tossable({
      area, body: el,
      girth: () => (item?.kind === 'image' ? el.offsetWidth / (el.offsetHeight || 1) : 0.5),
      ondraw: (next) => (v = next),
      onact: (act) => stage?.act(act),
    })
    const mirror = () => !!s?.flip
    const t = man = tumbler({
      area, body: el, mirror, above: untrack(() => small),
      stance: () => stage?.stance(mirror()) ?? null,
      ondraw: (next) => { v = next; if (talking) point() },
      onlimbs: (limbs) => stage?.limp(limbs, mirror()),
      onpoke: () => void poked(area),
      onhit: () => { stage?.hurt(); feel({ kind: 'thrown' }); void giveBack(area, 2) },
      ondazed: (on) => (dazed = on),
      onhover: hovered,
    })
    untrack(() => resume(t, el, area))
    const ready = () => !guest && !calling && !engaged() && t.free() && !!stage?.stance(mirror())
    const pranks = [
      temptation('steal', () => ready() && !field(area) && !document.querySelector('.ui-overlay') && raid()),
      temptation('loom', () => { if (!ready() || field(area) || document.querySelector('.ui-overlay')) return false; void loom(); return true }),
      temptation('visit', () => { if (!ready()) return false; void invite(); return true }),
    ]
    return () => {
      for (const stop of pranks) stop()
      const last = before
      carry = last && person === true ? { id: was, x: last.x, unit: last.unit, loot, ids: theft.ids, side: theft.side } : null
      queueMicrotask(() => (carry = null)) // його забирає лише наступний розмір, а не наступна поява
      doing++; t.dispose(); man = null; loot = []; guest = null; board = null; theft.ids = []; theft.side = []; giant = null; riding = buddy.busy = false
      napping = ghost = false; clearTimeout(leaving); buddy.near = false; buddy.spot = null
    }
  })

  // Зайнятий гравцем: розмовляє, грає або виконує прохання. Сам він тоді нікуди не йде.
  const engaged = () => buddy.chat || !!buddy.game || buddy.errand || buddy.busy
  // Живий персонаж говорить, поки його видно; картинки, моделі й застиглі фігури мовчать.
  const speaks = $derived(alive && !!item && failed !== item.id)
  const talking = $derived(speaks && (!!buddy.line || buddy.chat || !!buddy.game || buddy.near))
  /** Запам'ятовує, де зараз голова: там висить хмаринка. */
  function point() {
    const p = man?.at()
    if (!p || giant) return
    const hand = riding && !man?.free() ? cursor() : null
    // Лежачи чи в польоті голова не над ногами: її місце каже фізика. На курсорі хмаринка висить над самим курсором.
    if (hand) buddy.spot = { x: hand.x, y: hand.y - 0.15 * p.unit }
    else if (v.angle && v.head) buddy.spot = { x: p.home + v.head.x, y: p.floor + v.head.y }
    else buddy.spot = { x: p.x, y: p.y - 2.2 * p.unit }
  }
  $effect(() => { if (talking) untrack(point) })
  $effect(() => {
    if (!speaks) return
    return untrack(() => wakeBuddy(() => world, {
      settle: point,
      act: (motion, ms) => { if (man?.free() && !guest && !buddy.errand && !buddy.busy) void perform(motion, ms) },
      invite, work, ride: () => ride(true), loom, raid,
    }))
  })
  async function perform(motion: string, ms: number) {
    const my = ++doing
    napping = motion === 'sleep'
    stage?.face(null)
    stage?.act(motion)
    if (napping) return
    await sleep(ms)
    if (my === doing) stage?.act(null)
  }
  async function invite() {
    const t = man
    if (!t || guest || calling) return false
    calling = true
    try {
      const f = await callFriend()
      if (!f || man !== t || !t.free()) return false
      guest = f
      feel({ kind: 'guest', name: f.name })
      return true
    } finally { calling = false }
  }

  // Поверх сторінки персонаж не заважає: над кнопкою чи полем, що знадобилися, стає прозорим і відходить.
  let ghost = $state(false)
  let leaving: ReturnType<typeof setTimeout> | undefined
  function hovered(over: 'body' | 'under' | null) {
    clearTimeout(leaving)
    if (over === 'body') { point(); buddy.near = true } else leaving = setTimeout(() => (buddy.near = false), 1800)
    if (!mini || buddy.errand || buddy.busy) return
    ghost = over === 'under'
    if (ghost) leaving = setTimeout(() => { buddy.near = false; void stepAside() }, 450)
  }
  async function stepAside(to?: number) {
    const t = man, at = t?.at(), area = body?.parentElement
    if (!t || !at || !area || !t.free() || guest || engaged()) return
    await go(t, to ?? aside(at.x, area.clientWidth, at.unit * 4), ++doing, true)
    if (to === undefined) ghost = false
  }
  /** Поле, у якому зараз пишуть. */
  function field(area: HTMLElement) {
    const f = document.activeElement
    return f?.matches('input, textarea, [contenteditable="true"]') && area.contains(f) && !f.closest('.mascot-talk') ? f : null
  }
  /** Куди відійти, якщо персонаж затуляє поле: false — не затуляє, null — вільного місця збоку немає. */
  function exit(area: HTMLElement, f: Element): number | null | false {
    const p = man?.at()
    if (!p) return false
    const r = f.getBoundingClientRect(), a = area.getBoundingClientRect(), k = a.width / (area.offsetWidth || a.width) || 1
    const left = (r.left - a.left) / k - p.unit * 0.7, right = (r.right - a.left) / k + p.unit * 0.7
    const top = (r.top - a.top) / k, bottom = (r.bottom - a.top) / k
    if (p.x <= left || p.x >= right || bottom < p.y - 2.2 * p.unit || top > p.y) return false
    const ways = [left, right].filter((x) => x > p.unit * 0.5 && x < area.clientWidth - p.unit * 0.5)
    return ways.length ? ways.reduce((m, x) => (Math.abs(x - p.x) < Math.abs(m - p.x) ? x : m)) : null
  }

  // ── Справи на сторінці: добігти, дострибнути, натиснути ──
  let peeked = Date.now() // коли востаннє сам зазирав у розділ
  let tap = $state.raw<{ x: number; y: number; id: number } | null>(null)
  let taps = 0
  const ARM = 2.1 // як високо дістає піднята рука, одиниць моделі

  async function work(job: (d: Doer) => Promise<void>, shy = false) {
    if (buddy.errand) return
    let on = true, at: { x: number; y: number } | null = null
    // Гравець узявся за мишу чи клавіатуру сам — персонаж поступається.
    const yieldTo = (e: Event) => { if (e.isTrusted) on = false }
    const moved = (e: PointerEvent) => {
      if (at && Math.hypot(e.screenX - at.x, e.screenY - at.y) > 6) on = false
      at ??= { x: e.screenX, y: e.screenY }
    }
    const events = ['pointerdown', 'keydown', 'wheel'] as const
    for (const e of events) window.addEventListener(e, yieldTo, { capture: true, passive: true })
    if (shy) window.addEventListener('pointermove', moved, { capture: true, passive: true })
    man?.release()
    for (let i = 0; i < 40 && buddy.busy; i++) await sleep(100)
    buddy.errand = true
    buddy.near = ghost = napping = false
    clearTimeout(leaving)
    guest = null; board = null
    // Став меншим: далі рушає з того самого місця.
    const was = man
    await tick()
    if (man !== was) await sleep(300)
    const d: Doer = { on: () => on, act: (m) => { doing++; stage?.act(m) }, touch: (el) => touch(el, () => on) }
    try { await job(d) } catch (e) { console.warn('[companion]', e) } finally {
      for (const e of events) window.removeEventListener(e, yieldTo, { capture: true })
      window.removeEventListener('pointermove', moved, { capture: true })
      await comeDown()
      over = false
      // На сторінках, де він сам не ходить, лишається договорити.
      if (!s?.roam && on) await sleep(6000)
      buddy.errand = false
    }
  }

  /** Присів, зіскочив, приземлився на зігнуті ноги. */
  async function alight(t: Tumbler) {
    stage?.face(null)
    stage?.act('crouch', { blend: 0.07 })
    await sleep(110)
    if (!t.free()) return
    stage?.act('jump', { blend: 0.08 })
    if (await t.land()) { stage?.act('land', { blend: 0.05 }); await sleep(230) }
  }
  /** Зістрибує на підлогу, якщо стоїть на чомусь або за межами сторінки. */
  async function comeDown() {
    perch = null
    for (let i = 0; i < 40 && giant; i++) await sleep(100)
    const t = man
    if (!t?.free()) return
    const p = t.at(), my = ++doing
    if (p && (p.y < p.floor - 2 || p.x < 0 || p.x > (body?.parentElement?.clientWidth ?? Infinity))) await alight(t)
    if (my === doing) { stage?.act(null); stage?.face(null) }
  }
  // Елемент, на якому він стоїть після дотику. Зник чи зсунувся — персонаж зістрибує.
  let perch: Spot | null = null
  $effect(() => {
    if (!buddy.errand) return
    const timer = setInterval(() => {
      const area = body?.parentElement, p = perch && man?.free() ? man.at() : null
      if (!area || !p || !perch) return
      const now = where(area, perch)
      if (!now || Math.hypot(now.x - p.x, now.y - p.y) > 8) void comeDown()
    }, 150)
    return () => clearInterval(timer)
  })

  /** Присідає, відштовхується й летить дугою. yaw — куди обличчям. */
  async function bound(t: Tumbler, to: { x: number; y: number }, yaw: number, speed = 1): Promise<boolean> {
    stage?.face(yaw * (s?.flip ? -1 : 1))
    stage?.act('crouch', { blend: 0.07, rate: speed })
    await sleep(110 / speed)
    if (!t.free()) return false
    stage?.act('jump', { blend: 0.08, rate: speed })
    return t.hop(to, speed)
  }
  /** Дереться чи злазить: тіло йде вгору ривками в такт рукам. */
  function scale(t: Tumbler, to: { x: number; y: number }, speed: number): Promise<boolean> {
    stage?.act('climb', { blend: 0.12, rate: speed })
    return t.walk(to.x, { y: to.y, beyond: true, pace: 2.5 * speed, pulse: CLIMB / 2 / speed })
  }
  /** Кілька поверхонь одна над одною долає одним махом, як драбину, а не зупиняється на кожній. */
  function smoothed(moves: Move[], from: { x: number; y: number; unit: number }): Move[] {
    const out: Move[] = []
    let x = from.x, y = from.y
    moves.forEach((m, i) => {
      const next = moves[i + 1], up = Math.sign(y - m.to.y), u = from.unit
      const column = m.how === 'hop' && next?.how === 'hop' && m.to.kind === 'top' && next.to.kind === 'top'
        && Math.abs(next.to.x - m.to.x) < u * 0.45 && Math.sign(m.to.y - next.to.y) === up && Math.abs(x - m.to.x) < u * 0.45
      if (column) return
      out.push(m)
      x = m.to.x; y = m.to.y
    })
    return out
  }

  const HASTE = 4.5 // за стільки секунд має дістатися будь-куди
  /** Дістається елемента верхами кнопок, збірок і стінами. false — перебили або шлях зник, null — шляху немає. */
  async function parkour(t: Tumbler, area: HTMLElement, el: HTMLElement, on: () => boolean, as?: number): Promise<boolean | null> {
    const start = t.at(), way = start && plan(area, el, start)
    if (!start || !way) return null
    const my = as ?? ++doing, speed = Math.max(1, Math.min(1.8, way.cost / 3 / HASTE))
    napping = false
    perch = null
    const live = () => on() && my === doing
    const steps = smoothed(way.moves, start)
    let rear = 0 // спиною до глядача, доки дереться: ±π, щоб між рухами не обертатися через обличчя
    for (const { how, to } of steps) {
      const p = where(area, to), here = t.at()
      if (!p || !here) return false
      const u = here.unit, rise = here.y - p.y, dx = p.x - here.x
      const dir = Math.abs(dx) < u * 0.25 ? 0 : Math.sign(dx)
      const turn = (x: number) => stage?.face(x * (s?.flip ? -1 : 1))
      if (how === 'run') {
        rear = 0; stage?.act('run', { blend: 0.12 }); turn(dir * 1.2)
        if (!(await t.walk(p.x, { y: p.y, beyond: true, pace: 4.4 * speed })) || !live()) return false
      } else if (how === 'climb') {
        rear = 0; turn((to.side ?? 0) * 1.45)
        if (!(await scale(t, p, speed)) || !live()) return false
      } else if (to.kind !== 'hang' && rise > u * 0.35) {
        rear ||= dir < 0 ? -Math.PI : Math.PI
        // Угору не долітає: хапається за край, підтягується й вилазить. Просто над собою — одразу дереться.
        if (Math.abs(dx) > u * 0.45) {
          const grab = { x: p.x, y: Math.max(p.y + u * 1.1, Math.min(here.y, p.y + u * 1.9)) }
          if (!(await bound(t, grab, rear - dir * 0.7, speed)) || !live()) return false
          stage?.act('hang', { blend: 0.08 })
          await sleep(170 / speed)
          if (!live()) return false
        }
        turn(rear)
        const edge = u * 0.7
        const here2 = t.at()
        if (here2 && here2.y - p.y > edge + 4 && (!(await scale(t, { x: p.x, y: p.y + edge }, speed)) || !live())) return false
        stage?.act('mantle', { blend: 0.1, rate: speed })
        if (!(await t.walk(p.x, { y: p.y, beyond: true, pace: 2 * speed })) || !live()) return false
        await sleep(70 / speed)
      } else if (to.kind !== 'hang' && rise < -u * 1.2 && Math.abs(dx) < u * 0.45) {
        // Просто вниз злазить, як драбиною.
        turn(rear ||= Math.PI)
        if (!(await scale(t, p, speed)) || !live()) return false
      } else {
        rear = 0
        if (!(await bound(t, p, dir * 1.1, speed)) || !live()) return false
        if (to.kind !== 'hang') { stage?.act('land', { blend: 0.05, rate: speed }); await sleep(150 / speed) }
      }
      if (!live()) return false
      // Кнопка чи збірка пружно просідає під ногами.
      if (how === 'hop' && to.kind === 'top' && to.el && to.el.offsetHeight < u * 2.5) to.el.animate([{ translate: '0 0' }, { translate: '0 3px' }, { translate: '0 0' }], 200)
    }
    const goal = way.moves.at(-1)?.to
    stage?.face(null)
    stage?.act(goal?.kind === 'hang' ? 'hang' : null)
    await sleep(goal?.kind === 'hang' ? 260 : 120)
    if (!on() || my !== doing) return false
    if (goal?.kind === 'hang') setTimeout(() => { if (my === doing) void comeDown() }, 750)
    else perch = goal ?? null
    return true
  }

  /** Дістається елемента й торкається його: паркуром, а якщо шляху немає — підбігає знизу й підстрибує. */
  async function touch(el: HTMLElement, on: () => boolean): Promise<boolean> {
    // Після переходу на іншу сторінку він з'являється там не одразу.
    for (let i = 0; i < 60 && on() && !(man?.free() && stage?.stance(!!s?.flip)); i++) await sleep(100)
    const t = man, area = body?.parentElement
    if (!on() || !el.isConnected) return false
    // Без анімацій або без самого персонажа справа однаково робиться.
    if (!t || !area || !t.free() || matchMedia('(prefers-reduced-motion: reduce)').matches) return true
    const spot = () => {
      const r = ruler(area)(el)
      return { x: r.left + Math.min(r.width / 2, 160), y: r.top + r.height / 2 }
    }
    // Б'є по кнопці долонею: вона прогинається саме тієї миті, коли рука торкнулась.
    const hit = async (pose: 'press' | 'pressup') => {
      const my = doing
      if (pose === 'press') stage?.face((Math.random() < 0.5 ? -0.55 : 0.55) * (s?.flip ? -1 : 1))
      stage?.act(pose, { blend: 0.07 })
      await sleep(HIT * 1000)
      if (!on() || my !== doing || !el.isConnected) return false
      const id = ++taps
      tap = { ...spot(), id }
      setTimeout(() => { if (tap?.id === id) tap = null }, 600)
      el.animate([{ scale: '1', filter: 'none' }, { scale: '.92', filter: 'brightness(1.35)', offset: 0.3 }, { scale: '1.03', offset: 0.7 }, { scale: '1', filter: 'none' }], { duration: 300, easing: 'ease-out' })
      await sleep(pose === 'press' ? 210 : 120)
      if (pose === 'press' && my === doing) stage?.face(null)
      return on()
    }
    // Кнопка у відкритому вікні: він виходить поверх нього й дотягується знизу.
    over = !!el.closest('.ui-overlay')
    // Зрідка замість бігу визирає велетнем і тицяє сам.
    if (!over && Math.random() < 0.2 && reachable(el).length && !guest) {
      if (await appear(t, el, on)) return true
      if (!on() || !el.isConnected) return false
      await comeDown()
    }
    // Сторінка могла змінитися, поки він стрибав: тоді шлях шукається ще раз.
    for (let i = 0; i < 2 && !over; i++) {
      const done = await parkour(t, area, el, on)
      if (done) return hit(perch ? 'press' : 'pressup')
      if (!on() || !el.isConnected) return false
      if (done === null) break
      if (!t.free()) return false
    }
    await comeDown()
    for (let i = 0; i < 2; i++) { // поки біг, сторінка могла зсунутись
      const here = t.at(), to = spot()
      if (!here || Math.abs(here.x - to.x) < here.unit * 0.4) break
      // Далеко біжить швидше, щоб на нього не доводилося чекати.
      const pace = Math.max(3.4, Math.min(9, Math.abs(here.x - to.x) / here.unit / 1.5))
      if (!(await go(t, to.x, ++doing, true, pace)) || !on()) return false
    }
    const here = t.at(), to = spot()
    if (!here || !el.isConnected) return false
    const my = ++doing, feet = to.y + ARM * here.unit
    stage?.act('reach')
    if (feet < here.y - 4) {
      const { top, down } = t.leap({ x: to.x, y: feet })
      if (!(await top)) return false
      void down.then(() => { if (my === doing) stage?.act(null) })
    } else await sleep(260)
    return hit('pressup')
  }

  // ── Велетень з-за краю ──
  let over = $state(false)
  let giant = $state.raw<{ el: HTMLElement; item: MascotItem; on: () => boolean; press: (ok: boolean) => void; end: () => void } | null>(null)
  const reachable = (el: HTMLElement): Lurk[] => {
    const r = el.getBoundingClientRect()
    return lurks(r.left + r.width / 2, r.top + r.height / 2, innerWidth, innerHeight)
  }
  function lurk(W: number, H: number, x: number, y: number): Lurk | null {
    const ways = lurks(x, y, W, H), best = ways[Math.floor(Math.random() * ways.length)] ?? null
    // Поки він велетень, хмаринка висить біля великої голови.
    const area = body?.parentElement, a = area?.getBoundingClientRect()
    if (best && area && a) {
      const k = a.width / (area.offsetWidth || a.width) || 1
      buddy.spot = { x: best.head.x + (W / 2 - best.head.x > 0 ? 1 : -1) * best.unit * 0.6 - a.left / k, y: best.head.y - a.top / k }
    }
    return best
  }
  /** Вибігає за край, а звідти визирає велетнем і тисне на елемент. Повертається, щойно натиснув; false — не вийшло. */
  async function appear(t: Tumbler, el: HTMLElement, on: () => boolean): Promise<boolean> {
    const area = body?.parentElement, at = t.at()
    if (!area || !at || !item) return false
    const my = ++doing, W = area.clientWidth, right = at.x > W / 2
    napping = false
    stage?.act('run')
    stage?.face((right ? 1.2 : -1.2) * (s?.flip ? -1 : 1))
    const there = await t.walk(right ? W + at.unit * 1.3 : -at.unit * 1.3, { pace: 5, beyond: true })
    if (my !== doing) return false
    stage?.act(null); stage?.face(null)
    if (!there || !on() || !el.isConnected) return false
    const figure = item
    return new Promise((done) => (giant = { el, item: figure, on, press: done, end: () => { giant = null } }))
  }
  /** Власна витівка: тицяє в якусь кнопку, але сама кнопка від цього не спрацьовує. */
  async function loom(): Promise<boolean> {
    const t = man, home = t?.at()?.x
    const list = buttons().filter((b) => reachable(b).length)
    const el = list[Math.floor(Math.random() * list.length)]
    if (!t || home === undefined || !el || !t.free() || buddy.busy || guest || matchMedia('(prefers-reduced-motion: reduce)').matches) return false
    let calm = true
    const scare = (e: Event) => { if (e.isTrusted) calm = false }
    buddy.busy = true
    buddy.near = false
    try {
      dropLine()
      const pressed = appear(t, el, () => calm && open(el))
      window.addEventListener('pointerdown', scare, true)
      window.addEventListener('keydown', scare, true)
      const ok = await pressed
      if (giant) feel({ kind: 'prank', topic: ok ? 'giant' : 'giantCaught' })
      while (giant && man === t) await sleep(100)
      const my = ++doing
      if (man === t && t.free()) await go(t, home, my, true)
      return true
    } finally {
      window.removeEventListener('pointerdown', scare, true)
      window.removeEventListener('keydown', scare, true)
      if (man === t) await comeDown()
      buddy.busy = false
    }
  }

  // ── Катання на курсорі ──
  let mouse = { clientX: -1, clientY: -1, at: 0 }
  let riding = $state(false)
  let rested = Date.now() + 40_000 // до цього часу сам не чіпляється
  $effect(() => {
    if (!speaks) return
    const track = (e: PointerEvent) => { mouse = { clientX: e.clientX, clientY: e.clientY, at: e.pointerType === 'mouse' && !e.buttons ? Date.now() : 0 } }
    window.addEventListener('pointermove', track, { passive: true, capture: true })
    // Курсор завмер поруч, а клацати там нема на що: можна вчепитися.
    const timer = setInterval(() => {
      const t = man, still = Date.now() - mouse.at
      if (!t?.free() || still < 700 || still > 6000 || Date.now() < rested || guest || calling || napping || engaged() || buddy.line || !windowActive.active) return
      const p = t.at(), c = cursor()
      if (!p || !c || Math.abs(c.x - p.x) > p.unit * 2.6 || p.y - c.y < p.unit * 1.2 || p.y - c.y > p.unit * 4.2) return
      if (matchMedia('(prefers-reduced-motion: reduce)').matches || document.querySelector('.ui-overlay') || document.elementFromPoint(mouse.clientX, mouse.clientY)?.closest(`${BUSY}, .mascot-talk`)) return
      void ride()
    }, 350)
    return () => { window.removeEventListener('pointermove', track, true); clearInterval(timer) }
  })
  /** Де курсор, у пікселях зони; null — його тут немає. */
  function cursor() {
    const area = body?.parentElement, a = area?.getBoundingClientRect()
    if (!area || !a || mouse.clientX < a.left || mouse.clientX > a.right || mouse.clientY < a.top || mouse.clientY > a.bottom) return null
    const k = a.width / (area.offsetWidth || a.width) || 1
    return { x: (mouse.clientX - a.left) / k, y: (mouse.clientY - a.top) / k }
  }
  /** Підбігає до курсора, стрибає й чіпляється. chase — попросили: добіжить здалеку. */
  async function ride(chase = false): Promise<boolean> {
    const t = man, area = body?.parentElement
    if (!t?.free() || !area || !cursor() || buddy.busy || guest) return false
    buddy.busy = true
    buddy.near = ghost = napping = false
    clearTimeout(leaving)
    const my = ++doing
    let hung = false
    riding = true
    try {
      // Поки він біг чи летів, курсор міг утекти: пробує ще раз.
      for (let i = 0; i < 3 && !hung; i++) {
        let c = cursor(), p = t.at()
        if (!c || !p) break
        if (Math.abs(c.x - p.x) > p.unit * 1.2) {
          if (!(await go(t, c.x, my, true, chase ? 6 : 4))) return true
          c = cursor(); p = t.at()
          if (!c || !p) break
        }
        if (!(await bound(t, { x: c.x + p.unit * 0.35, y: c.y + GRIP * p.unit }, Math.abs(c.x - p.x) < p.unit * 0.3 ? 0 : Math.sign(c.x - p.x) * 0.8)) || my !== doing) return true
        const now = cursor(), here = t.at()
        if (now && here && Math.hypot(now.x + here.unit * 0.35 - here.x, Math.min(now.y + GRIP * here.unit, here.floor) - here.y) < here.unit * 1.5) hung = t.ride(mouse, 16 + Math.random() * 14, landed)
        if (!hung) { await t.land(); stage?.act(null); stage?.face(null); if (my !== doing) return true }
      }
      if (hung) { stage?.face(null); stage?.act(null); feel({ kind: 'prank', topic: 'ride' }) }
      else feel({ kind: 'prank', topic: 'rideMiss', motion: 'shrug' })
      return true
    } finally { if (!hung) { riding = false; rested = Date.now() + 60_000; buddy.busy = false } }
  }
  function landed(why: Fall) {
    rested = Date.now() + (120 + Math.random() * 150) * 1000
    riding = buddy.busy = false
    if (why !== 'hit') feel({ kind: 'prank', topic: why === 'shaken' ? 'rideShaken' : why === 'click' ? 'rideClick' : 'rideEnd' })
  }

  let napping = $state(false)
  $effect(() => {
    if (!mini || !speaks) return
    let left = 3, shy = false
    const timer = setInterval(() => {
      const t = man, area = body?.parentElement
      if (!t || !area || !windowActive.active) return
      if (buddy.errand) return
      const f = field(area), way = f ? exit(area, f) : false
      if (way !== false) { shy = ghost = true; if (way !== null) void stepAside(way) }
      else if (shy) shy = ghost = false
      if (napping && idleSeconds() < 3 && !engaged()) { napping = false; doing++; stage?.act(null); feel({ kind: 'back' }); left = 4; return }
      if (f || napping || guest || calling || engaged() || buddy.near || buddy.line || !t.free() || !stage?.stance(false)) return
      if (matchMedia('(prefers-reduced-motion: reduce)').matches || --left > 0) return
      left = 4 + Math.random() * 9
      // Гравець відійшов від сторінки збірки: цікаво, що там у сусідньому розділі.
      if (world.pack && !world.playing.length && s?.talk !== 'off' && idleSeconds() > 45 && Date.now() - peeked > 240_000 && !document.querySelector('.ui-overlay') && peekable()) { peeked = Date.now(); void peek(); return }
      if (idleSeconds() > 240) { void perform('sleep', 0); return }
      const w = whim()
      if (w.kind === 'go') void go(t, w.x * area.clientWidth, ++doing, w.run)
      else { left += w.seconds; void perform(w.motion, w.seconds * 1000) }
    }, 1000)
    return () => clearInterval(timer)
  })

  let guest = $state.raw<Friend | null>(null)
  let calling = false
  let board = $state.raw<Board | null>(null)
  async function host(visitor: Actor) {
    const t = man, area = body?.parentElement
    if (!t || !area) { guest = null; return }
    const my = ++doing, came = guest
    const me: Actor = {
      body: t, act: (m) => stage?.act(m),
      look: (dir) => stage?.face(dir ? dir * 1.2 * (s?.flip ? -1 : 1) : null),
    }
    const home = t.at()?.x ?? 0
    // Клацання по господареві перебиває лише його позу, гра триває.
    await playTogether(me, visitor, area.clientWidth, home, () => man === t && guest === came, (b) => (board = b))
    if (guest === came) guest = null
    if (my === doing) { me.act(null); me.look(0) }
  }

  const hip = (t: Tumbler, slot: number) => { const p = t.at(); return p && { x: p.x + pocketSide() * (slot % 2 ? -1 : 1) * p.unit, y: p.y - 0.66 * p.unit } }
  // Права кишеня на екрані: зліва, а віддзеркалена — справа.
  const pocketSide = () => -0.28 * Math.cos(item?.yaw ?? 0) * (s?.flip ? -1 : 1)
  // Кожна нова дія перериває попередню: стара бачить, що номер змінився, і зупиняється.
  let doing = 0
  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

  /** Іде до точки. false — дорогою його зупинили або він узявся за інше. */
  async function go(t: Tumbler, to: number, my: number, run = false, pace = run ? 3 : 1.5) {
    napping = false
    stage?.act(run ? 'run' : 'walk')
    stage?.face((to > (t.at()?.x ?? 0) ? 1.2 : -1.2) * (s?.flip ? -1 : 1))
    const ok = await t.walk(to, { pace })
    if (my !== doing) return false
    stage?.face(null)
    stage?.act(null)
    return ok
  }

  /** Набіг: цупить кілька збірок поспіль. false — красти нічого або нікуди. */
  function raid(): boolean {
    const t = man, area = body?.parentElement
    if (!t?.free() || !area || guest || buddy.busy) return false
    const tiles = prey(area), room = POCKETS - taken()
    if (!tiles.length || room <= 0) return false
    // Хоч одну збірку лишає на місці.
    void steal(area, t, Math.min(room, Math.max(1, tiles.length - 1), 1 + Math.floor(Math.random() * 3)))
    return true
  }
  async function steal(area: HTMLElement, t: Tumbler, count: number) {
    const home = t.at()?.x ?? 0, my = ++doing, names: string[] = []
    buddy.busy = true
    outside++
    try {
      for (let i = 0; i < count; i++) {
        // Сторінка й бічна панель приваблюють однаково, хоч де збірок більше.
        const all = prey(area), side = all.filter(inSidebar), page = all.filter((x) => !inSidebar(x))
        const tiles = side.length && (!page.length || Math.random() < 0.5) ? side : page, tile = tiles[Math.floor(Math.random() * tiles.length)]
        const name = tile && (await grab(area, t, tile, my))
        if (!name) break
        names.push(name)
        await sleep(350)
        if (my !== doing || man !== t) break
      }
      // З бічної панелі зістрибує вже з повною кишенею.
      const p = t.at()
      if (my === doing && man === t && t.free() && p && (p.y < p.floor - 2 || p.x < 0)) await alight(t)
    } finally {
      if (my !== doing && man === t) await comeDown()
      outside--
      perch = null
      buddy.busy = false
    }
    if (names.length) toast(names.length > 1 ? t9n('mascot.stoleMany', { name: item?.name ?? '', count: names.length }) : t9n('mascot.stole', { name: item?.name ?? '', pack: names[0] }), 'info', 9000)
    if (my !== doing || !t.free()) return
    await go(t, home, my)
    if (my !== doing) return
    if (names.length && taken()) { stage?.act('innocent'); feel({ kind: 'prank', topic: 'stole' }) }
  }
  // Скільки справ зараз виходять за край зони: доти вона його не обрізає.
  let outside = $state(0)
  /** Підходить до плитки й ховає її в кишеню. До бічної панелі малий дістається паркуром, а великий тягнеться з краю сторінки. Повертає назву збірки; null — не вдалося. */
  async function grab(area: HTMLElement, t: Tumbler, tile: HTMLElement, my: number): Promise<string | null> {
    const id = tile.dataset.packId!, side = inSidebar(tile)
    const box = tile.getBoundingClientRect(), a = area.getBoundingClientRect()
    const climbed = side && small ? await parkour(t, area, tile, () => my === doing && man === t && !busy(tile), my) : null
    if (climbed === false) return null
    if (climbed) stage?.act('squat')
    else {
      if (!(await go(t, side ? 0 : ((box.left + box.width / 2 - a.left) * area.offsetWidth) / a.width, my, loot.length > 0))) return null
      stage?.face(side ? -0.9 * (s?.flip ? -1 : 1) : null)
      stage?.act(side ? 'draw' : 'reach')
    }
    await sleep(500)
    // Поки він ішов, збірку могли запустити, перетягнути чи навести на неї курсор.
    if (my !== doing) return null
    const slot = [0, 1, 2, 3].find((n) => !loot.some((l) => l.slot === n)), p = slot === undefined ? null : hip(t, slot)
    if (man !== t || !t.free() || slot === undefined || !p || !tile.isConnected || busy(tile)) { stage?.face(null); stage?.act(null); return null }
    const name = tile.querySelector('.it-name, .sp-name-txt')?.textContent?.trim() ?? ''
    const ic = tile.querySelector<HTMLElement>('.it-ic, .sp-ic')
    const icon = ic?.querySelector('img')?.src ?? '', mark = ic?.querySelector('i')
    const glyph = mark ? getComputedStyle(mark, '::before').content.replace(/^"|"$/g, '') : ''
    const color = getComputedStyle(ic ?? tile).getPropertyValue('--pcol').trim() || '#ff8a00'
    const flight = fly(area, tile, p, false)
    if (side) theft.side = [...theft.side, id]
    else theft.ids = [...theft.ids, id]
    await sleep(350)
    if (my === doing) { stage?.face(null); stage?.act('pocket') }
    await flight
    if (man !== t || ![...theft.ids, ...theft.side].includes(id)) return null
    loot = [...loot, { id, side, slot, icon, glyph, color }]
    return name
  }

  // Від удару червоніє й сахається, а з повних кишень вилітає одна збірка. Віддавши останню, кається.
  async function poked(area: HTMLElement) {
    const my = ++doing
    napping = false
    const had = loot.length > 0
    feel(had ? { kind: 'caught', left: loot.length - 1 } : { kind: 'hit' })
    if (had) void giveBack(area)
    stage?.hurt()
    stage?.face(null)
    stage?.act('ouch')
    await sleep(420)
    if (my !== doing) return
    if (had) {
      stage?.act(loot.length ? 'innocent' : 'sorry')
      await sleep(2000)
    }
    if (my === doing) stage?.act(null)
  }

  /** Вибиває з кишень останні збірки: кожна летить на своє місце. */
  async function giveBack(area: HTMLElement, count = 1) {
    const t = man, out = loot.slice(-count)
    if (!t || !out.length) return
    loot = loot.slice(0, -out.length)
    outside++
    await Promise.all(out.map(async (l, i) => {
      await sleep(i * 140)
      const tile = tileOf(l.id, l.side), p = hip(t, l.slot)
      if (tile && p) await fly(area, tile, p, true)
      returned(l.id)
    }))
    outside--
  }
</script>

{#if item && s && failed !== item.id}
  <div bind:this={body} class="mascot {s.side}" class:mini={small} class:trek={buddy.errand || outside > 0} class:riding class:over class:ghost class:free={item.kind === 'image'} aria-hidden="true"
    style:height={height} style:opacity={ghost ? 0.25 : s.opacity / 100} style:margin-bottom="{-s.offsetY}px" style:--dx="{s.offsetX}px">
    <MascotBody {v} {dazed} flip={s.flip}>
      {#key item.id}<MascotFigure {item} loose={item.kind === 'character'} onstage={(x) => { if (x && x !== stage) x.pockets($state.snapshot(loot)); stage = x }} onerror={() => (failed = item.id)} />{/key}
    </MascotBody>
  </div>
  {#if board}<MascotBoard {board} above={small} />{/if}
  {#if guest}
    <MascotGuest friend={guest} host={item} {height} above={small} opacity={s.opacity} lift={s.offsetY} onactor={(a) => { if (a) void host(a) }} />
  {/if}
  {#if tap}{#key tap.id}<i class="tap" class:over style:left="{tap.x}px" style:top="{tap.y}px"></i>{/key}{/if}
  {#if giant}{#key giant}<MascotGiant item={giant.item} target={giant.el} {lurk} on={giant.on} onpress={giant.press} onend={giant.end} />{/key}{/if}
  {#if speaks}<BuddyTalk name={item.name} />{/if}
{/if}

<style>
  .mascot { position: absolute; bottom: 0; z-index: 0; aspect-ratio: 1; max-width: 100%; pointer-events: none; animation: come .35s ease-out; }
  .tap { position: absolute; z-index: 6; width: 34px; height: 34px; margin: -17px; border: 3px solid var(--orange); border-radius: 50%; pointer-events: none; animation: tap .55s ease-out both; }
  @keyframes tap { from { opacity: 1; scale: .2; } to { opacity: 0; scale: 1.5; } }
  .mini, .riding { z-index: 5; }
  .over { z-index: 2100001; }
  .mini { transition: opacity .2s; }
  /* Дорогою до справи він забігає на бічну панель: зона не обрізає його своїм краєм. */
  :global(.work:has(> .mascot.trek)) { overflow: visible; }
  .right { right: calc(14px - var(--dx)); }
  .left { left: calc(14px + var(--dx)); }
  .center { left: calc(50% + var(--dx)); translate: -50% 0; }
  .free { aspect-ratio: auto; }
  .free :global(.face img) { width: auto; max-width: 60vw; }
  @keyframes come { from { opacity: 0; } }
</style>
