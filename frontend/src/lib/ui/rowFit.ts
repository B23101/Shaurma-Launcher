// Svelte-дія для тулбарів сторінки збірки та сервера.

export function rowFit(bar: HTMLElement) {
  let raf = 0
  bar.classList.add('rf')

  function overflows(): boolean {
    bar.classList.add('rf-measure')
    const cs = getComputedStyle(bar)
    const inner = bar.getBoundingClientRect().right
      - parseFloat(cs.paddingRight || '0') - parseFloat(cs.borderRightWidth || '0')
    let right = -Infinity
    for (const el of Array.from(bar.children) as HTMLElement[]) {
      if (!el.offsetWidth) continue
      right = Math.max(right, el.getBoundingClientRect().right)
    }
    bar.classList.remove('rf-measure')
    return right > inner + 0.5
  }

  function fit() {
    bar.classList.remove('rf-compact', 'rf-wrap')
    if (!bar.offsetWidth || getComputedStyle(bar).flexDirection.startsWith('column')) return
    if (!overflows()) return
    bar.classList.add('rf-compact')
    if (overflows()) bar.classList.add('rf-wrap')
  }

  function schedule() {
    cancelAnimationFrame(raf)
    raf = requestAnimationFrame(() => {
      fit()
      mo.takeRecords()
    })
  }

  const ro = new ResizeObserver(schedule)
  ro.observe(bar)
  const mo = new MutationObserver(schedule)
  mo.observe(bar, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['class'] })
  schedule()

  return {
    destroy() {
      cancelAnimationFrame(raf)
      ro.disconnect()
      mo.disconnect()
      bar.classList.remove('rf', 'rf-compact', 'rf-wrap', 'rf-measure')
    },
  }
}
