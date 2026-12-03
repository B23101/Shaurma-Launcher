// Масштаб інтерфейсу.
import { Window } from '../wails'

// Готові пресети власної теми.
export function setCssUIZoom(z: number) {
  const el = document.documentElement
  if (z === 1) {
    el.style.removeProperty('zoom')
    el.style.removeProperty('width')
    el.style.removeProperty('height')
    el.removeAttribute('data-ui-zoom')
    return
  }
  el.style.setProperty('zoom', String(z))
  el.style.setProperty('width', `${100 / z}vw`)
  el.style.setProperty('height', `${100 / z}vh`)
  el.setAttribute('data-ui-zoom', 'css')
}

export function applyUIScale(v: number | undefined) {
  const pct = Math.max(70, Math.min(150, Math.round(Number(v) || 100)))
  const z = pct / 100
  if (z < 1) {
    Window.SetZoom(1).catch(() => {})
    setCssUIZoom(z)
    return
  }
  Window.SetZoom(z).then(() => setCssUIZoom(1)).catch(() => setCssUIZoom(z))
}
