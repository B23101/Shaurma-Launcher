<script lang="ts">
  import { onMount } from 'svelte'
  import Portal from '../ui/Portal.svelte'
  import MascotFigure from './MascotFigure.svelte'
  import type { MascotStage } from './mascot3d.svelte'
  import { SHOULDER, type Lurk } from './giant'
  import type { MascotItem } from './types'

  // Персонаж на пів екрана: повільно визирає з-за краю, роздивляється й кілька разів тицяє пальцем у кнопку.
  let { item, target, lurk, on, onpress, onend }: {
    item: MascotItem
    target: HTMLElement
    /** Де він стане у вікні W×H. */
    lurk: (W: number, H: number, x: number, y: number) => Lurk | null
    /** false — його сполохали, час ховатися. */
    on: () => boolean
    /** Палець торкнувся кнопки; false — не дотягнувся. */
    onpress: (ok: boolean) => void
    onend: () => void
  } = $props()

  const BOX = 480 // розмір сцени; до велетня її розтягує CSS, щоб не малювати зайвих пікселів
  let layer = $state<HTMLElement | null>(null)
  let figure = $state<HTMLElement | null>(null)
  let spot = $state.raw<Lurk | null>(null)
  let stage: MascotStage | null = null
  let gone = false, begun = false

  onMount(() => {
    const a = layer?.getBoundingClientRect(), r = target.getBoundingClientRect()
    const k = a && layer ? a.width / layer.offsetWidth || 1 : 1
    spot = a && layer ? lurk(layer.offsetWidth, layer.offsetHeight, (r.left + r.width / 2 - a.left) / k, (r.top + r.height / 2 - a.top) / k) : null
    if (!spot) { onpress(false); onend() }
    // Сцена не завантажилась: чекати нема на що.
    const late = setTimeout(() => { if (!begun) { onpress(false); onend() } }, 8000)
    return () => { gone = true; clearTimeout(late); onpress(false); onend() }
  })

  // Піднята рука: поза «стоїть» уже відводить її на 0,06.
  const look: MascotItem | null = $derived(spot && {
    ...item, id: 'giant', anim: 'stand', still: false, yaw: 0, speed: 1,
    pose: { [spot.arm < 0 ? 'raz' : 'laz']: spot.raise - 0.06, hz: spot.arm * -0.12, hy: spot.arm * 0.25 },
  })
  const nap = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))

  function ready(s: MascotStage | null) {
    stage = s
    if (s && !begun) { begun = true; void play() }
  }

  async function play() {
    const st = stage?.stance(false), el = figure, at = spot
    if (!st || !el || !at) { onpress(false); onend(); return }
    const k = at.unit / st.unit
    const px = BOX / 2 + st.x + at.arm * SHOULDER.x * st.unit, py = BOX - st.up - SHOULDER.y * st.unit
    // back — наскільки він сховався за край, pull — наскільки відвів палець від кнопки, в одиницях моделі.
    const pose = (back: number, pull: number, tilt = 0) => {
      const x = at.x - (at.inward[0] * back + at.poke[0] * pull) * at.unit, y = at.y - (at.inward[1] * back + at.poke[1] * pull) * at.unit
      return `translate(${x}px, ${y}px) rotate(${at.lean + tilt}rad) scale(${k}) translate(${-px}px, ${-py}px)`
    }
    let now = pose(1.5, 0.3)
    const move = async (to: string, duration: number, easing = 'ease-in-out') => {
      if (gone) return
      const a = el.animate([{ transform: now }, { transform: to }], { duration, easing, fill: 'forwards' })
      now = to
      await a.finished.catch(() => {})
    }
    el.style.transform = now
    el.style.visibility = 'visible'
    const lean = -Math.sign(at.lean || at.arm) * 0.05
    await move(pose(0.45, 0.3, lean), 1100, 'cubic-bezier(.2,.8,.3,1)')
    for (let i = 0; i < 8 && on(); i++) await nap(100)
    if (on()) await move(pose(0, 0.22, -lean), 650)
    for (let i = 0; i < 3 && on(); i++) await nap(100)
    // Двічі приміряється, третім дотиком натискає.
    for (const reach of [0.08, 0.05, 0]) {
      if (!on()) break
      await move(pose(0, reach), 150, 'ease-in')
      if (!reach && on() && !gone) {
        target.animate([{ scale: '1' }, { scale: '.93' }, { scale: '1' }], { duration: 320, easing: 'ease-out' })
        onpress(true)
        await nap(180)
      }
      await move(pose(0, 0.2), 190, 'ease-out')
    }
    onpress(false)
    for (let i = 0; i < 9 && on(); i++) await nap(100)
    await move(pose(1.6, 0.3), on() ? 900 : 380, 'ease-in')
    if (!gone) onend()
  }
</script>

<Portal>
  <div class="giant" bind:this={layer} aria-hidden="true">
    {#if look}
      <div class="figure" bind:this={figure} style:width="{BOX}px" style:height="{BOX}px"><MascotFigure item={look} loose onstage={ready} onerror={() => { onpress(false); onend() }} /></div>
    {/if}
  </div>
</Portal>

<style>
  .giant { position: fixed; inset: 0; z-index: 90; overflow: hidden; pointer-events: none; }
  .figure { position: absolute; left: 0; top: 0; visibility: hidden; transform-origin: 0 0; will-change: transform; filter: drop-shadow(0 6px 14px rgba(0, 0, 0, .35)); }
</style>
