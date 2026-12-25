import { windowActive } from '../ui/windowActive.svelte'

/** Збірка, плитку якої персонаж сховав у кишеню. Сама збірка на диску не змінюється. */
export const theft = $state<{ id: string }>({ id: '' })

const MINUTE = 60
// Час рахується, лише поки сторінку збірок видно, і не скидається, коли гравець відходить на іншу.
let wait = pause()
function pause() { return (11 + Math.random() * 8) * MINUTE }

/** Приблизно чотири рази на годину перегляду сторінки пробує щось утнути: поцупити збірку чи покликати друга. attempt повертає false, якщо зараз не можна. */
export function temptation(attempt: () => boolean): () => void {
  const timer = setInterval(() => {
    if (!windowActive.active || theft.id || matchMedia('(prefers-reduced-motion: reduce)').matches) return
    if (--wait > 0) return
    wait = attempt() ? pause() : 20
  }, 1000)
  return () => clearInterval(timer)
}

/** Плитка, яку можна взяти: її видно повністю, збірка нічим не зайнята, а курсор не на ній. */
export function prey(area: HTMLElement): HTMLElement | null {
  const a = area.getBoundingClientRect()
  if (area.querySelector('.tile-grid .drag-src')) return null
  const tiles = [...area.querySelectorAll<HTMLElement>('.tile-grid > .inst-tile[data-pack-id]')].filter((el) => {
    const r = el.getBoundingClientRect()
    return r.width > 0 && r.top >= a.top && r.bottom <= a.bottom && !el.matches('.running, :hover, :focus-within') && !el.querySelector('.it-sub.live')
  })
  return tiles[Math.floor(Math.random() * tiles.length)] ?? null
}

export const tileOf = (area: HTMLElement, id: string) => area.querySelector<HTMLElement>(`.tile-grid [data-pack-id="${CSS.escape(id)}"]`)

/** Копія плитки летить у кишеню (точка в пікселях зони) або з кишені на своє місце. */
export async function fly(area: HTMLElement, tile: HTMLElement, pocket: { x: number; y: number }, back: boolean) {
  const a = area.getBoundingClientRect(), r = tile.getBoundingClientRect()
  const k = a.width / (area.offsetWidth || a.width) || 1
  const left = (r.left - a.left) / k, top = (r.top - a.top) / k, w = r.width / k, h = r.height / k
  const copy = tile.cloneNode(true) as HTMLElement
  copy.classList.remove('stolen', 'rise-in')
  copy.removeAttribute('data-pack-id')
  copy.inert = true
  const drawn = tile.querySelectorAll('canvas')
  copy.querySelectorAll('canvas').forEach((c, i) => { if (drawn[i].width && drawn[i].height) c.getContext('2d')?.drawImage(drawn[i], 0, 0) })
  copy.style.cssText += `;position:absolute;left:${left}px;top:${top}px;width:${w}px;height:${h}px;margin:0;z-index:3;pointer-events:none;visibility:visible;animation:none;transition:none`
  area.appendChild(copy)
  const dx = pocket.x - left - w / 2, dy = pocket.y - top - h / 2
  const path = [
    { transform: 'none', opacity: 1 },
    { transform: `translate(${dx * 0.55}px, ${dy * 0.35 - 40}px) scale(.55) rotate(-8deg)`, opacity: 1, offset: 0.5 },
    { transform: `translate(${dx}px, ${dy}px) scale(.1) rotate(6deg)`, opacity: 0.7 },
  ]
  try { await copy.animate(path, { duration: 700, easing: 'ease-in-out', direction: back ? 'reverse' : 'normal' }).finished } catch { /* сторінку закрили посеред польоту */ }
  copy.remove()
}
