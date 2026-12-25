import { flushSync, untrack } from 'svelte'

export interface VirtualWindowOptions {
  /** Коротші списки малюються цілком. */
  min: number
  /** Скільки рядків тримати за межами екрана з кожного боку. */
  buffer: number
  gap: number
  rowSelector: string
  /** Висота рядка, поки жодного не виміряно. */
  estimate?: number
}

function findScrollParent(el: HTMLElement): HTMLElement {
  let p = el.parentElement
  while (p && p !== document.body && p !== document.documentElement) {
    const oy = getComputedStyle(p).overflowY
    if (oy === 'auto' || oy === 'scroll' || oy === 'overlay') return p
    p = p.parentElement
  }
  return (document.scrollingElement as HTMLElement) ?? document.documentElement
}

/**
 * Малює лише видиму частину довгого списку. Висота кожного рядка вимірюється, коли він уперше з'являється, а
 * різниця з очікуваною одразу повертається прокруткою: рядок, на який дивиться гравець, лишається на місці.
 */
export class VirtualWindow {
  start = $state(0)
  end = $state(0)
  active = $state(false)
  #top = $state(0)
  #bottom = $state(0)

  #keys: string[] = []
  #heights = new Map<string, number>()
  #estimate: number
  #measured = false
  #opts: VirtualWindowOptions
  #list: HTMLElement | null = null
  #scroll: HTMLElement | null = null
  #anchor: { row: HTMLElement; top: number } | null = null
  #raf = 0
  #ro: ResizeObserver | null = null
  #onScroll = () => { this.#anchor = null; this.#schedule() }

  constructor(opts: VirtualWindowOptions) {
    this.#opts = opts
    this.#estimate = (opts.estimate ?? 70) + opts.gap
  }

  // Перехід на відступах віддавав би старі розміри саме тоді, коли список вирівнюється.
  get style(): string {
    return this.active ? `transition:none!important;padding-top:${this.#top}px;padding-bottom:${this.#bottom}px` : ''
  }

  attach(list: HTMLElement) {
    this.detach()
    this.#list = list
    this.#scroll = findScrollParent(list)
    const target: EventTarget = this.#scroll === document.scrollingElement ? window : this.#scroll
    target.addEventListener('scroll', this.#onScroll, { passive: true })
    if (typeof ResizeObserver !== 'undefined') {
      this.#ro = new ResizeObserver(() => this.#schedule())
      this.#ro.observe(this.#scroll)
      this.#ro.observe(list)
    }
    this.#schedule()
  }

  detach() {
    if (this.#scroll) {
      const target: EventTarget = this.#scroll === document.scrollingElement ? window : this.#scroll
      target.removeEventListener('scroll', this.#onScroll)
    }
    this.#ro?.disconnect()
    this.#ro = null
    if (this.#raf) cancelAnimationFrame(this.#raf)
    this.#raf = 0
    this.#list = this.#scroll = this.#anchor = null
  }

  /** Новий склад списку: ключі рядків у тому порядку, в якому вони показані. */
  setKeys(keys: string[]) {
    this.#keys = keys
    untrack(() => this.#recalc())
    this.#schedule()
  }

  #schedule() {
    if (this.#raf) return
    this.#raf = requestAnimationFrame(() => {
      this.#raf = 0
      untrack(() => this.#frame())
    })
  }

  #rows(): HTMLElement[] {
    return this.#list ? [...this.#list.querySelectorAll<HTMLElement>(this.#opts.rowSelector)] : []
  }

  #viewTop(): number {
    return this.#scroll === document.scrollingElement ? 0 : this.#scroll!.getBoundingClientRect().top
  }

  // Усе в межах одного кадру: гравець бачить уже вирівняний список.
  #frame() {
    if (!this.#list || !this.#scroll) return
    if (!this.active) { this.#recalc(); return }
    const held = this.#anchor?.row.isConnected ? this.#anchor : this.#findAnchor()
    for (let pass = 0; pass < 3; pass++) {
      this.#measure()
      const before = `${this.start}/${this.end}/${this.#top}/${this.#bottom}`
      this.#recalc()
      flushSync()
      if (held?.row.isConnected) {
        const drift = held.row.getBoundingClientRect().top - held.top
        // Далеке переміщення означає інший порядок рядків: гнатися за одним із них не треба.
        if (Math.abs(drift) > 0.5 && Math.abs(drift) < this.#scroll.clientHeight) this.#scroll.scrollTop += drift
      }
      if (before === `${this.start}/${this.end}/${this.#top}/${this.#bottom}`) break
    }
    this.#anchor = this.#findAnchor()
  }

  #findAnchor() {
    const line = this.#viewTop() + 1
    const row = this.#rows().find((r) => r.getBoundingClientRect().bottom > line)
    return row ? { row, top: row.getBoundingClientRect().top } : null
  }

  #measure() {
    const rows = this.#rows()
    let sum = 0
    rows.forEach((row, i) => {
      const h = row.offsetHeight + this.#opts.gap
      const key = this.#keys[this.start + i]
      if (key !== undefined && h > this.#opts.gap) this.#heights.set(key, h)
      sum += h
    })
    // Оцінка береться один раз: якби вона мінялась, зсувався б увесь список.
    if (!this.#measured && rows.length > 1) {
      this.#estimate = sum / rows.length
      this.#measured = true
    }
  }

  #height(i: number): number { return this.#heights.get(this.#keys[i]) ?? this.#estimate }

  #recalc() {
    const total = this.#keys.length
    const { min, buffer } = this.#opts
    if (total <= min || !this.#list || !this.#scroll) {
      this.active = total > min
      this.start = 0
      this.end = Math.min(total, min)
      this.#top = 0
      this.#bottom = this.active ? (total - this.end) * this.#estimate : 0
      return
    }
    const viewH = this.#scroll === document.scrollingElement ? window.innerHeight : this.#scroll.clientHeight
    const from = this.#viewTop() - this.#list.getBoundingClientRect().top
    let first = 0, y = 0
    while (first < total - 1 && y + this.#height(first) <= from) y += this.#height(first++)
    let last = first
    while (last < total && y < from + viewH) y += this.#height(last++)
    const start = Math.max(0, first - buffer)
    const end = Math.min(total, Math.max(last + buffer, start + buffer * 2))
    let top = 0, bottom = 0
    for (let i = 0; i < start; i++) top += this.#height(i)
    for (let i = end; i < total; i++) bottom += this.#height(i)
    this.active = true
    this.start = start
    this.end = end
    this.#top = Math.round(top)
    this.#bottom = Math.round(bottom)
  }
}
