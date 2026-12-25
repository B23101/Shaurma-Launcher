// Власний пікер замість системного діалогу. Перехоплює клік по будь-якому <input type="color">
// і віддає вибір назад тими самими подіями input/change, тож bind:value та oninput працюють без змін.

const CSS = `
.sh-cp { position: fixed; z-index: 2147482000; box-sizing: border-box; width: 220px; padding: 10px; border-radius: 12px;
  background: var(--bg-input-hi, #242424); border: 1px solid var(--border-hi, rgba(255,255,255,.14)); box-shadow: 0 18px 40px rgba(0,0,0,.6); }
.sh-cp-area, .sh-cp-hue { position: relative; cursor: crosshair; touch-action: none; }
.sh-cp-area { height: 120px; border-radius: 8px; }
.sh-cp-hue { height: 14px; margin: 12px 0; border-radius: 99px; background: linear-gradient(90deg,red,#ff0,#0f0,#0ff,#00f,#f0f,red); }
.sh-cp i { position: absolute; width: 12px; height: 12px; margin: -6px; border-radius: 50%; border: 2px solid #fff; box-shadow: 0 0 3px #000; pointer-events: none; }
.sh-cp-hue i { top: 50%; }
.sh-cp input { box-sizing: border-box; width: 100%; padding: 6px 8px; border-radius: 8px; text-align: center; text-transform: uppercase;
  background: var(--bg, #111); color: var(--text, #fff); border: 1px solid var(--border-hi, rgba(255,255,255,.14)); font: 600 12px var(--font-ui, sans-serif); }
`

const clamp = (n: number) => Math.min(1, Math.max(0, n))

function toHsv(hex: string): [number, number, number] {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
  const max = Math.max(r, g, b)
  const d = max - Math.min(r, g, b)
  const h = !d ? 0 : max === r ? ((g - b) / d + 6) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4
  return [h * 60, max ? d / max : 0, max]
}

function toHex(h: number, s: number, v: number): string {
  const f = (n: number) => {
    const k = (n + h / 60) % 6
    return Math.round(255 * (v - v * s * Math.max(0, Math.min(k, 4 - k, 1)))).toString(16).padStart(2, '0')
  }
  return `#${f(5)}${f(3)}${f(1)}`
}

let close: (() => void) | null = null

function open(input: HTMLInputElement) {
  close?.()
  const start = input.value
  let [h, s, v] = toHsv(start)

  const box = document.createElement('div')
  box.className = 'sh-cp'
  box.setAttribute('role', 'dialog')
  box.innerHTML = '<div class="sh-cp-area"><i></i></div><div class="sh-cp-hue"><i></i></div><input maxlength="7" spellcheck="false" aria-label="HEX">'
  const area = box.querySelector<HTMLElement>('.sh-cp-area')!
  const hue = box.querySelector<HTMLElement>('.sh-cp-hue')!
  const hex = box.querySelector('input')!

  function paint(typing = false) {
    area.style.background = `linear-gradient(transparent,#000),linear-gradient(90deg,#fff,${toHex(h, 1, 1)})`
    const dot = area.firstElementChild as HTMLElement
    dot.style.left = `${s * 100}%`
    dot.style.top = `${(1 - v) * 100}%`
    ;(hue.firstElementChild as HTMLElement).style.left = `${(h / 360) * 100}%`
    if (!typing) hex.value = toHex(h, s, v)
  }

  function emit(value: string) {
    input.value = value
    input.dispatchEvent(new Event('input', { bubbles: true }))
  }

  function drag(el: HTMLElement, move: (x: number, y: number) => void) {
    const at = (e: PointerEvent) => {
      const r = el.getBoundingClientRect()
      move(clamp((e.clientX - r.left) / r.width), clamp((e.clientY - r.top) / r.height))
      paint()
      emit(toHex(h, s, v))
    }
    el.addEventListener('pointerdown', (e) => { el.setPointerCapture(e.pointerId); at(e) })
    el.addEventListener('pointermove', (e) => { if (el.hasPointerCapture(e.pointerId)) at(e) })
  }
  drag(area, (x, y) => { s = x; v = 1 - y })
  drag(hue, (x) => { h = x * 359.9 })

  hex.addEventListener('input', (e) => {
    e.stopPropagation()
    const value = '#' + hex.value.replace('#', '').toLowerCase()
    if (!/^#[0-9a-f]{6}$/.test(value)) return
    ;[h, s, v] = toHsv(value)
    paint(true)
    emit(value)
  })

  // Щоб кліки в пікері не закривали меню чи модалку під ним.
  for (const type of ['pointerdown', 'mousedown', 'click']) box.addEventListener(type, (e) => e.stopPropagation())

  const outside = (e: Event) => { if (!box.contains(e.target as Node)) close?.() }
  const key = (e: KeyboardEvent) => {
    if (e.key !== 'Escape' && !(e.key === 'Enter' && e.target === hex)) return
    e.preventDefault()
    e.stopImmediatePropagation()
    close?.()
  }
  const gone = new MutationObserver(() => { if (!input.isConnected) close?.() })
  const resize = () => close?.()

  document.body.appendChild(box)
  paint()

  // Прихований input має нульовий розмір, тому рахуємо позицію від його label.
  const r = (input.closest('label') ?? input).getBoundingClientRect()
  const top = r.bottom + 8 + box.offsetHeight > innerHeight ? r.top - box.offsetHeight - 8 : r.bottom + 8
  box.style.left = `${Math.max(8, Math.min(r.left, innerWidth - box.offsetWidth - 8))}px`
  box.style.top = `${Math.max(8, top)}px`

  window.addEventListener('pointerdown', outside, true)
  window.addEventListener('keydown', key, true)
  window.addEventListener('resize', resize)
  gone.observe(document.body, { childList: true, subtree: true })

  close = () => {
    close = null
    window.removeEventListener('pointerdown', outside, true)
    window.removeEventListener('keydown', key, true)
    window.removeEventListener('resize', resize)
    gone.disconnect()
    box.remove()
    if (input.value !== start) input.dispatchEvent(new Event('change', { bubbles: true }))
  }
}

export function initColorPicker() {
  const style = document.createElement('style')
  style.textContent = CSS
  document.head.appendChild(style)
  // capture: встигаємо скасувати системний діалог до будь-яких обробників.
  document.addEventListener('click', (e) => {
    const el = e.target
    if (!(el instanceof HTMLInputElement) || el.type !== 'color' || el.disabled) return
    e.preventDefault()
    open(el)
  }, true)
}
