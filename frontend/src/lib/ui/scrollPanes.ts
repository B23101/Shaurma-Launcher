// Прокрутка вкладених списків: кожен рухається сам, а сторінка під ним стоїть.

const scrolls = (el: Element) => {
  if (el.scrollHeight <= el.clientHeight + 1) return false
  const oy = getComputedStyle(el).overflowY
  return oy === 'auto' || oy === 'scroll'
}

/**
 * Список, який справді прокручується, не передає прокрутку сторінці, коли доходить до краю. Короткий список
 * нічого не затримує, тому стан визначається тоді, коли на нього наводять.
 */
export function initScrollPanes() {
  let last: Element | null = null
  document.addEventListener('pointerover', (e) => {
    let el = e.target instanceof Element ? e.target : null
    if (!el || el === last) return
    last = el
    for (; el && el !== document.body; el = el.parentElement) {
      if (el.classList.contains('content')) return
      if (!(el instanceof HTMLElement)) continue
      if (scrolls(el)) { el.style.overscrollBehaviorY = 'contain'; return }
      if (el.style.overscrollBehaviorY === 'contain') el.style.overscrollBehaviorY = ''
    }
  }, { passive: true })
}

/** Svelte-дія: розтягує блок до низу вікна, щоб прокручувались його панелі, а не вся сторінка. */
export function fillHeight(node: HTMLElement, min = 380) {
  const scroller = node.closest<HTMLElement>('.content')
  if (!scroller) return
  const fit = () => {
    const top = node.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop
    const pad = parseFloat(getComputedStyle(scroller).paddingBottom) || 0
    node.style.height = `${Math.max(min, Math.floor(scroller.clientHeight - top - pad))}px`
  }
  const ro = new ResizeObserver(fit)
  ro.observe(scroller)
  // Блоки над панелями можуть з'явитися пізніше й посунути їх.
  for (let el: Element | null = node; el && el !== scroller; el = el.parentElement) {
    for (let up = el.previousElementSibling; up; up = up.previousElementSibling) ro.observe(up)
  }
  fit()
  return { destroy: () => ro.disconnect() }
}
