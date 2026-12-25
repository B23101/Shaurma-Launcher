// Спільне позиціонування випадних меню: не вилазять за край екрана.

const GAP = 4
const EDGE = 8

/** Екран і масштаб у тих самих одиницях, що й getBoundingClientRect (CSS-zoom інтерфейсу це змінює). */
function viewport() {
  const probe = document.createElement('div')
  probe.style.cssText = 'position:fixed;inset:0;visibility:hidden;pointer-events:none'
  document.body.appendChild(probe)
  const full = probe.getBoundingClientRect()
  const scale = full.width / (probe.offsetWidth || full.width) || 1
  probe.remove()
  return { w: full.right, h: full.bottom, scale }
}

/** Меню, винесене в body: відкривається вниз, а якщо там тісно — вгору; висота обмежена вільним місцем. */
export function placeFixed(menu: HTMLElement, anchor: HTMLElement, { minW = 190, maxH = 280 } = {}) {
  const { w, h, scale } = viewport()
  const a = anchor.getBoundingClientRect()
  const width = Math.min(Math.max(a.width, minW * scale), w - EDGE * 2)
  Object.assign(menu.style, { position: 'fixed', right: 'auto', minWidth: `${width / scale}px`, overflowY: 'auto' })
  const need = Math.min(menu.scrollHeight + 2, maxH) * scale
  const below = h - a.bottom - GAP - EDGE
  const above = a.top - GAP - EDGE
  const up = need > below && above > below
  menu.style.maxHeight = `${Math.min(maxH, (up ? above : below) / scale)}px`
  const mw = Math.max(menu.offsetWidth * scale, width)
  menu.style.left = `${Math.max(EDGE, Math.min(a.left, w - mw - EDGE)) / scale}px`
  menu.style.top = up ? 'auto' : `${(a.bottom + GAP) / scale}px`
  menu.style.bottom = up ? `${(h - a.top + GAP) / scale}px` : 'auto'
}

/** Видима область елемента: екран, обрізаний прокрутними предками. */
function visibleArea(el: HTMLElement) {
  const v = viewport()
  let top = 0
  let bottom = v.h
  for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
    if (getComputedStyle(p).overflowY === 'visible') continue
    const r = p.getBoundingClientRect()
    top = Math.max(top, r.top)
    bottom = Math.min(bottom, r.bottom)
  }
  return { top, bottom, scale: v.scale }
}

/**
 * use:fitMenu — для меню під кнопкою (absolute) і контекстних меню (fixed).
 * Перевертає вгору або піднімає меню, якщо знизу не вміщається.
 */
export function fitMenu(node: HTMLElement) {
  const run = () => {
    const anchor = node.parentElement
    if (!anchor) return
    for (const p of ['top', 'bottom', 'max-height', 'overflow-y']) {
      if (node.dataset.fit) node.style.removeProperty(p)
    }
    const fixed = getComputedStyle(node).position === 'fixed'
    const area = fixed ? { ...viewport(), top: 0, bottom: viewport().h } : visibleArea(anchor)
    const need = node.offsetHeight * area.scale
    if (fixed) {
      // Контекстне меню має власні left/top: лише піднімаємо його.
      node.dataset.top ??= node.style.top
      node.style.top = node.dataset.top
      const over = node.offsetTop * area.scale + need - (area.bottom - EDGE)
      if (over > 0) node.style.top = `${Math.max(EDGE, node.offsetTop * area.scale - over) / area.scale}px`
      return
    }
    const a = anchor.getBoundingClientRect()
    const below = area.bottom - a.bottom - GAP - EDGE
    const above = a.top - area.top - GAP - EDGE
    if (need <= below) return
    node.dataset.fit = '1'
    const up = above > below
    if (up) {
      node.style.top = 'auto'
      node.style.bottom = `calc(100% + ${GAP}px)`
    }
    const room = up ? above : below
    if (need > room) {
      node.style.maxHeight = `${room / area.scale}px`
      node.style.overflowY = 'auto'
    }
  }
  run()
  // Вміст може з'явитися пізніше (завантаження, розгорнутий підсписок).
  const mo = new MutationObserver(run)
  mo.observe(node, { childList: true, subtree: true })
  window.addEventListener('resize', run)
  return { destroy() { mo.disconnect(); window.removeEventListener('resize', run) } }
}
