import { windowActive } from '../ui/windowActive.svelte'

/** Збірки, плитки яких персонаж сховав у кишені. Самі збірки на диску не змінюються. */
/** ids — плитки зі сторінки збірок, side — рядки бічної панелі. Те, що взято в одному місці, в іншому лишається: до збірки завжди можна дістатися. */
export const theft = $state<{ ids: string[]; side: string[] }>({ ids: [], side: [] })
export const taken = () => theft.ids.length + theft.side.length
/** Більше в кишені не влізе. */
export const POCKETS = 4
export const returned = (id: string) => { theft.ids = theft.ids.filter((x) => x !== id); theft.side = theft.side.filter((x) => x !== id) }

// Скільки хвилин між витівками. Час рахується, лише поки персонажа видно, і не скидається, коли гравець іде на іншу сторінку.
const PAUSE = { steal: [9, 16], visit: [4, 8], loom: [6, 12] } as const
type Prank = keyof typeof PAUSE
const pause = (p: Prank) => (PAUSE[p][0] + Math.random() * (PAUSE[p][1] - PAUSE[p][0])) * 60
const wait: Record<Prank, number> = { steal: pause('steal'), visit: 90 + Math.random() * 60, loom: 150 + Math.random() * 120 }

/** Час від часу пробує щось утнути: поцупити збірки, покликати друга чи визирнути велетнем з-за краю. attempt повертає false, якщо зараз не можна. */
export function temptation(prank: Prank, attempt: () => boolean): () => void {
  const timer = setInterval(() => {
    if (!windowActive.active || (taken() && prank !== 'steal') || matchMedia('(prefers-reduced-motion: reduce)').matches) return
    if (--wait[prank] > 0) return
    wait[prank] = attempt() ? pause(prank) : 20
  }, 1000)
  return () => clearInterval(timer)
}

/** Плитки, які можна взяти: їх видно повністю, збірка нічим не зайнята, а курсор не на ній. */
export function prey(area: HTMLElement): HTMLElement[] {
  if (document.querySelector('.drag-src')) return []
  const list = document.querySelector<HTMLElement>('.sidebar .sb-packs')
  return [...within(area, '.tile-grid > .inst-tile[data-pack-id]'), ...(list ? within(list, '.sb-pack[data-pack-id]') : [])]
}
function within(box: HTMLElement, selector: string): HTMLElement[] {
  const a = box.getBoundingClientRect(), gone = [...theft.ids, ...theft.side]
  return [...box.querySelectorAll<HTMLElement>(selector)].filter((el) => {
    const r = el.getBoundingClientRect()
    return r.width > 0 && r.top >= a.top && r.bottom <= a.bottom && !gone.includes(el.dataset.packId!) && !busy(el)
  })
}
/** Збірка запущена, відкрита, встановлюється або гравець саме тримається за неї. */
export const busy = (el: HTMLElement) => el.matches('.running, .sb-pack.active, .drag-src, .stolen, :hover, :focus-within') || !!el.querySelector('.it-sub.live, .sp-sub.live')
export const inSidebar = (el: HTMLElement) => el.matches('.sb-pack')

export const tileOf = (id: string, side: boolean) => document.querySelector<HTMLElement>(`${side ? '.sidebar .sb-packs' : '.work .tile-grid'} [data-pack-id="${CSS.escape(id)}"]`)

/** Копія плитки летить у кишеню (точка в пікселях зони) або вилітає з неї від удару й, перекидаючись, сідає на своє місце. */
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
  copy.style.cssText += `;position:absolute;left:${left}px;top:${top}px;width:${w}px;height:${h}px;margin:0;z-index:6;pointer-events:none;visibility:visible;animation:none;transition:none`
  area.appendChild(copy)
  const dx = pocket.x - left - w / 2, dy = pocket.y - top - h / 2
  const path = back ? [
    { transform: `translate(${dx}px, ${dy}px) scale(.1) rotate(0deg)`, opacity: 0.8 },
    { transform: `translate(${dx * 0.85}px, ${dy - 130}px) scale(.4) rotate(200deg)`, opacity: 1, offset: 0.35 },
    { transform: `translate(${dx * 0.3}px, ${dy * 0.3 - 60}px) scale(.8) rotate(330deg)`, opacity: 1, offset: 0.75 },
    { transform: 'translate(0px, 0px) scale(1) rotate(360deg)', opacity: 1 },
  ] : [
    { transform: 'none', opacity: 1 },
    { transform: `translate(${dx * 0.55}px, ${dy * 0.35 - 40}px) scale(.55) rotate(-8deg)`, opacity: 1, offset: 0.5 },
    { transform: `translate(${dx}px, ${dy}px) scale(.1) rotate(6deg)`, opacity: 0.7 },
  ]
  try { await copy.animate(path, { duration: back ? 850 : 700, easing: 'ease-in-out' }).finished } catch { /* сторінку закрили посеред польоту */ }
  copy.remove()
}
