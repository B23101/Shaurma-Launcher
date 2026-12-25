import { CLICKABLE } from './pressFx'

// Клік належить кнопці, на якій натиснули. Браузер віддає його тому, що опинилось під курсором у мить відпускання:
// кнопка встигає стиснутися від анімації, список — зсунутися, а значок — перемалюватися. Тоді клік дістався б
// сусідній картці або зник, хоча натискання було видно.

/** Далі за це — вже перетягування, а не клік. */
const MOVE = 6

interface Press { el: HTMLElement; x: number; y: number; id: number; moved: boolean }

let press: Press | null = null

const isOff = (el: HTMLElement) => (el as HTMLButtonElement).disabled || el.getAttribute('aria-disabled') === 'true' || !!el.closest('[inert]')
const layerOf = (el: Element | null) => el?.closest('.ui-overlay, [role="dialog"]') ?? null

function onDown(e: PointerEvent) {
  press = null
  if (e.button !== 0 || !e.isPrimary) return
  const el = (e.target as Element | null)?.closest?.<HTMLElement>(CLICKABLE)
  if (el && !isOff(el)) press = { el, x: e.clientX, y: e.clientY, id: e.pointerId, moved: false }
}

function onMove(e: PointerEvent) {
  if (press && e.pointerId === press.id && Math.hypot(e.clientX - press.x, e.clientY - press.y) > MOVE) press.moved = true
}

function forget() { press = null }

function onUp(e: PointerEvent) {
  const p = press
  if (!p || e.pointerId !== p.id) return
  onMove(e)
  // Клік приходить одразу за відпусканням. Якщо його немає, елемент під курсором встиг зникнути.
  setTimeout(() => {
    if (press !== p) return
    press = null
    if (usable(p, e)) deliver(p.el, e)
  })
}

/** Чи справді це був клік по кнопці: вона на місці, її не вимкнено й не накрило вікном. */
function usable(p: Press, e: MouseEvent): boolean {
  return !p.moved && p.el.isConnected && !isOff(p.el) && layerOf(document.elementFromPoint(e.clientX, e.clientY)) === layerOf(p.el)
}

function deliver(el: HTMLElement, e: MouseEvent) {
  el.dispatchEvent(new MouseEvent('click', {
    bubbles: true, cancelable: true, composed: true, view: window, detail: 1, clientX: e.clientX, clientY: e.clientY,
    ctrlKey: e.ctrlKey, shiftKey: e.shiftKey, altKey: e.altKey, metaKey: e.metaKey,
  }))
}

function onClick(e: MouseEvent) {
  const p = press
  if (!p || !e.isTrusted || e.detail === 0) return
  press = null
  const to = e.target as Node | null
  // Після перетягування клік лишається браузеру: на нього чекають списки, які сортуються мишею.
  if (!to || p.moved || p.el.contains(to) || !to.contains(p.el)) return
  e.stopImmediatePropagation()
  e.preventDefault()
  if (usable(p, e)) deliver(p.el, e)
}

/** Вмикає захист кліків для всього вікна. */
export function installClickGuard(): () => void {
  const on = { capture: true, passive: true }
  window.addEventListener('pointerdown', onDown, on)
  window.addEventListener('pointermove', onMove, on)
  window.addEventListener('pointerup', onUp, on)
  window.addEventListener('pointercancel', forget, on)
  window.addEventListener('dragstart', forget, on)
  window.addEventListener('blur', forget)
  window.addEventListener('click', onClick, true)
  return () => {
    forget()
    window.removeEventListener('pointerdown', onDown, on)
    window.removeEventListener('pointermove', onMove, on)
    window.removeEventListener('pointerup', onUp, on)
    window.removeEventListener('pointercancel', forget, on)
    window.removeEventListener('dragstart', forget, on)
    window.removeEventListener('blur', forget)
    window.removeEventListener('click', onClick, true)
  }
}
