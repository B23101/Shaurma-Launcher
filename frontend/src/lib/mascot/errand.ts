/** Що персонаж робить руками на сторінці: добігає до кнопки, дотягується, натискає, друкує. */
export interface Doer {
  /** Підбігає до елемента й торкається його; false — дорогою його перебили. */
  touch(el: HTMLElement): Promise<boolean>
  act(motion: string | null): void
  /** false — гравець узявся за справу сам, далі персонаж нічого не чіпає. */
  on(): boolean
}

export type Find = 'mod' | 'modpack' | 'shader' | 'resourcepack' | 'datapack'
export type Outcome = 'done' | 'stopped' | 'missing' | 'similar' | 'already' | 'choose' | 'blocked'

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))
const seen = (el: HTMLElement | null) => !!el && el.offsetParent !== null && el.getClientRects().length > 0

/** Чекає, поки потрібне з'явиться на сторінці; null — не дочекався або його зупинили. */
async function appear<T>(d: Doer, look: () => T | null | undefined | false, ms: number): Promise<T | null> {
  for (const end = Date.now() + ms; d.on() && Date.now() < end; await sleep(80)) {
    const got = look()
    if (got) return got
  }
  return null
}
const element = (d: Doer, selector: string, ms = 6000) =>
  appear(d, () => [...document.querySelectorAll<HTMLElement>(selector)].find(seen), ms)

async function press(d: Doer, el: HTMLElement): Promise<boolean> {
  if (!(await d.touch(el)) || !d.on() || !el.isConnected) return false
  el.click()
  return true
}

const TABS = '.tabbar .tab-btn[data-section]'
export const openSection = () => document.querySelector<HTMLElement>(`${TABS}.active`)?.dataset.section ?? ''
export const sections = () => [...document.querySelectorAll<HTMLElement>(TABS)].filter(seen).map((e) => e.dataset.section!)

/** Відкриває розділ на сторінці збірки. */
export async function openTab(d: Doer, section: string): Promise<Outcome> {
  if (!(await element(d, TABS))) return d.on() ? 'missing' : 'stopped'
  const tab = await element(d, `${TABS}[data-section="${CSS.escape(section)}"]`, 600)
  if (!tab) return d.on() ? 'missing' : 'stopped'
  return (await press(d, tab)) ? 'done' : 'stopped'
}

const plain = (s: string) => s.toLowerCase().replace(/[’'`ʼ]/g, '').replace(/[^\p{L}\p{N}]+/gu, ' ').trim()

/** Номер назви, найближчої до шуканої: та сама, починається так само або містить усі слова. −1 — схожої немає. */
export function closest(wanted: string, titles: string[]): number {
  const want = plain(wanted), words = want.split(' ')
  if (!want) return -1
  let best = -1, score = 0
  titles.forEach((title, i) => {
    const name = plain(title), own = name.split(' ')
    const n = name === want || name.replaceAll(' ', '') === want.replaceAll(' ', '') ? 4
      : name.startsWith(want + ' ') ? 3
      : words.every((w) => own.includes(w)) ? 2
      : words.every((w) => own.some((x) => x.startsWith(w))) ? 1 : 0
    if (n > score) { score = n; best = i }
  })
  return best
}

/** Друкує в поле по літері, як це робила б людина. */
async function type(d: Doer, field: HTMLInputElement, text: string): Promise<boolean> {
  const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!
  const put = (v: string) => { set.call(field, v); field.dispatchEvent(new InputEvent('input', { bubbles: true })) }
  put('')
  d.act('draw')
  for (let i = 1; i <= text.length; i++) {
    await sleep(60 + Math.random() * 80)
    if (!d.on() || !field.isConnected) return false
    put(text.slice(0, i))
  }
  d.act(null)
  return true
}

/** Шукає в каталозі й відкриває сторінку знайденого. similar — точного збігу немає, вибір лишається гравцеві. */
export async function findInCatalog(d: Doer, name: string, kind: Find, act: (d: Doer, card: HTMLElement) => Promise<Outcome> = async (d, card) => ((await press(d, card)) ? 'done' : 'stopped')): Promise<Outcome> {
  const field = await element(d, '.cb-search input', 12_000) as HTMLInputElement | null
  if (!field) return d.on() ? 'missing' : 'stopped'
  const tab = await element(d, `.cb-tab[data-type="${kind}"]`, 300)
  if (tab && !tab.classList.contains('active') && !(await press(d, tab))) return 'stopped'
  if (!(await d.touch(field)) || !d.on()) return 'stopped'
  field.focus({ preventScroll: true })
  if (!(await type(d, field, name))) return 'stopped'
  d.act('think')
  await sleep(900) // пошук починається, щойно перестали друкувати
  const wrap = field.closest('.cb-layout') ?? document
  const cards = () => [...wrap.querySelectorAll<HTMLElement>('.cb-main .cb-grid .cb-card:not(.cb-card-skel)')]
  const title = (c: HTMLElement) => c.querySelector('.cb-card-title')?.textContent ?? ''
  const busy = () => !!wrap.querySelector('.cb-main .cb-card-skel, .cb-main .cb-refreshing, .cb-main .cb-cf-loading')
  // Точної назви досить і з першого каталогу; без неї чекаємо, поки відповість і другий.
  await appear(d, () => {
    const i = closest(name, cards().map(title))
    return !busy() || (i >= 0 && plain(title(cards()[i])) === plain(name) && !wrap.querySelector('.cb-main .cb-card-skel'))
  }, 25_000)
  d.act(null)
  if (!d.on()) return 'stopped'
  const list = cards()
  if (!list.length) return 'missing'
  const i = closest(name, list.map(title))
  if (i < 0) return 'similar'
  field.blur()
  list[i].scrollIntoView({ block: 'center', behavior: 'smooth' })
  await sleep(450)
  // Поки картку прокручували, другий каталог міг додати свої й перемалювати список.
  const now = cards(), again = closest(name, now.map(title))
  return again >= 0 && d.on() ? act(d, now[again]) : 'stopped'
}

const DIALOG = '.ui-overlay .ui-modal'
/**
 * Тисне «Встановити» на картці й відповідає на запитання вікна. target — збірку вже вибрано в каталозі.
 * already — уже стоїть, choose — далі має вирішити гравець, blocked — вікно не відкрилося: немає підхожої версії.
 */
export const installCard = (target: boolean, kind: Find) => async (d: Doer, card: HTMLElement): Promise<Outcome> => {
  const button = () => card.querySelector<HTMLButtonElement>('.cb-install-btn')
  const ready = await appear(d, () => { const b = button(); return b && !b.disabled && !b.querySelector('.ti-loader') ? b : null }, 15_000)
  if (!ready) return d.on() ? 'blocked' : 'stopped'
  if (target && ready.querySelector('.ti-refresh')) return 'already'
  if (!(await press(d, ready))) return 'stopped'
  // Без вибраної збірки вікно питає, куди ставити: чужого вибору він не робить.
  if (!target && kind !== 'modpack') return (await element(d, DIALOG, 8000)) ? 'choose' : 'stopped'
  const next = await appear(d, () => {
    if (button()?.querySelector('.ti-loader')) return 'busy' as const // ставиться без запитань
    const dialog = document.querySelector<HTMLElement>(DIALOG)
    if (dialog?.querySelector('.btn-secondary')) return 'busy-choice' as const // така збірка вже є: оновити чи створити копію
    return dialog?.querySelector<HTMLButtonElement>('.btn-primary:not(:disabled)')
  }, 20_000)
  if (!next) return d.on() ? 'blocked' : 'stopped'
  if (next === 'busy') return 'done'
  if (next === 'busy-choice') return 'choose'
  await sleep(350) // вікно ще виїжджає
  return (await press(d, next)) ? 'done' : 'stopped'
}

/** Чи можна зазирати в інші розділи без дозволу: гравець нічого не пише і не змінює налаштувань. */
export function peekable(): boolean {
  if (!['servers', 'content', 'files', 'worlds', 'gallery'].includes(openSection())) return false
  return ![...document.querySelectorAll<HTMLInputElement>('.tab-panel-host input:not([type="checkbox"]):not([type="radio"]):not([type="range"]), .tab-panel-host textarea')].some((f) => f.value)
}
