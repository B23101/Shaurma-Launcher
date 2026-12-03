// Svelte-дія для сторінок збірки й сервера.

export interface TabsFitOptions {
  minPx?: number
  onFit?: () => void
}

export function tabsFit(bar: HTMLElement, options: TabsFitOptions = {}) {
  let opts = options
  let raf = 0
  bar.classList.add('tbf')

  const buttons = () => Array.from(bar.querySelectorAll<HTMLElement>(':scope > .tab-btn'))

  function neededW(bs: HTMLElement[]): number {
    const last = bs[bs.length - 1]
    const cs = getComputedStyle(bar)
    return last.offsetLeft + last.offsetWidth + parseFloat(cs.paddingRight || '0')
      + parseFloat(cs.borderLeftWidth || '0') + parseFloat(cs.borderRightWidth || '0')
  }
  function availW(): number {
    const p = bar.parentElement
    if (!p) return bar.clientWidth
    const cs = getComputedStyle(p)
    return p.clientWidth - parseFloat(cs.paddingLeft || '0') - parseFloat(cs.paddingRight || '0')
  }

  function fit() {
    const bs = buttons()
    if (!bs.length) return
    bar.classList.remove('tbf-fit', 'tbf-tight')
    for (const b of bs) { b.classList.remove('tbf-ico'); b.style.removeProperty('--tbf-px') }
    const setPx = (px: number) => { for (const b of bs) b.style.setProperty('--tbf-px', `${px}px`) }

    const avail = availW()
    if (avail > 0 && bar.offsetWidth > 0) {
      const over = () => neededW(bs) > avail + 0.5
      if (over()) {
        let px = Math.round(parseFloat(getComputedStyle(bs[0]).paddingLeft || '16')) || 16
        const min = opts.minPx ?? 7
        setPx(px)
        bar.classList.add('tbf-fit')
        while (px > min && over()) { px -= 1; setPx(px) }
        if (over()) bar.classList.add('tbf-tight')
        if (over()) {
          const order = bs.filter(b => !b.classList.contains('active')).reverse()
          for (const b of order) { if (!over()) break; b.classList.add('tbf-ico') }
        }
      }
    }
    mo.takeRecords()
    opts.onFit?.()
  }
  function schedule() {
    if (raf) return
    raf = requestAnimationFrame(() => { raf = 0; fit() })
  }

  const mo = new MutationObserver(schedule)
  mo.observe(bar, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['class'] })
  const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(schedule) : null
  ro?.observe(bar)
  if (bar.parentElement) ro?.observe(bar.parentElement)
  const late = setTimeout(schedule, 200)
  schedule()

  return {
    update(next: TabsFitOptions = {}) { opts = next; schedule() },
    destroy() {
      if (raf) cancelAnimationFrame(raf)
      clearTimeout(late)
      mo.disconnect()
      ro?.disconnect()
    },
  }
}
