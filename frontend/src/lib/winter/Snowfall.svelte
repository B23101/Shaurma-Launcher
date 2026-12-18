<script lang="ts">
  // Один canvas на верхню половину вікна, 30 кадрів/с, заздалегідь намальований спрайт.
  // Зупиняється повністю, коли вікно неактивне чи згорнуте.
  import { windowActive } from '../ui/windowActive.svelte'
  import { MELT_LIMIT, spawn, step, visibility, wind, type Flake } from './physics'

  let canvas = $state<HTMLCanvasElement>()
  let reduced = $state(false)

  $effect(() => {
    const mql = window.matchMedia('(prefers-reduced-motion: reduce)')
    const sync = () => (reduced = mql.matches)
    sync()
    mql.addEventListener('change', sync)
    return () => mql.removeEventListener('change', sync)
  })

  const FRAME_MS = 1000 / 30

  // На світлій темі біле не видно — сніжинка отримує блакитну серцевину й край.
  function makeSprite(light: boolean): HTMLCanvasElement {
    const c = document.createElement('canvas')
    c.width = c.height = 32
    const g = c.getContext('2d')!
    const grad = g.createRadialGradient(16, 16, 0, 16, 16, 16)
    const stops: [number, string][] = light
      ? [[0, 'rgba(176,204,234,1)'], [0.55, 'rgba(128,165,207,.95)'], [1, 'rgba(128,165,207,0)']]
      : [[0, 'rgba(255,255,255,1)'], [0.5, 'rgba(255,255,255,.92)'], [1, 'rgba(255,255,255,0)']]
    for (const [at, color] of stops) grad.addColorStop(at, color)
    g.fillStyle = grad
    g.fillRect(0, 0, 32, 32)
    return c
  }

  let flakes: Flake[] = []
  let clock = 0

  $effect(() => {
    const el = canvas
    const run = windowActive.active && !reduced
    if (!el) return
    const ctx = el.getContext('2d')
    if (!ctx) return

    let width = 0, height = 0, ratio = 1
    function resize() {
      width = window.innerWidth
      height = window.innerHeight
      ratio = Math.min(window.devicePixelRatio || 1, 1.5)
      el!.width = Math.round(width * ratio)
      el!.height = Math.round(height * MELT_LIMIT * ratio)
      el!.style.height = `${height * MELT_LIMIT}px`
      const count = Math.round(Math.min(90, Math.max(28, width / 17)))
      while (flakes.length < count) flakes.push(spawn(width, height, true))
      flakes.length = count
    }

    let sprite = makeSprite(document.documentElement.dataset.theme === 'light')
    const themeWatch = new MutationObserver(() => {
      sprite = makeSprite(document.documentElement.dataset.theme === 'light')
    })
    themeWatch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })

    function draw(dt: number) {
      clock += dt
      const w = wind(clock)
      ctx!.setTransform(ratio, 0, 0, ratio, 0, 0)
      ctx!.clearRect(0, 0, width, height * MELT_LIMIT)
      for (let i = 0; i < flakes.length; i++) {
        const f = flakes[i]
        step(f, dt, clock, w)
        if (f.x < -10) f.x += width + 20
        else if (f.x > width + 10) f.x -= width + 20
        const seen = visibility(f, height)
        if (f.y >= height * f.melt) { flakes[i] = spawn(width, height, false); continue }
        const size = f.d * (0.65 + 0.35 * seen) * 1.35 // тануючи, меншає
        ctx!.globalAlpha = f.alpha * seen
        ctx!.drawImage(sprite, f.x - size / 2, f.y - size / 2, size, size)
      }
    }

    resize()
    draw(0)
    window.addEventListener('resize', resize)

    let raf = 0, last = 0
    function frame(now: number) {
      raf = requestAnimationFrame(frame)
      if (!last) last = now
      const elapsed = now - last
      if (elapsed < FRAME_MS - 2) return
      last = now
      draw(Math.min(elapsed / 1000, 0.1))
    }
    if (run) raf = requestAnimationFrame(frame)

    return () => {
      cancelAnimationFrame(raf)
      window.removeEventListener('resize', resize)
      themeWatch.disconnect()
    }
  })
</script>

<canvas bind:this={canvas} class="snowfall" aria-hidden="true"></canvas>

<style>
  .snowfall {
    position: fixed; left: 0; top: 0; width: 100%;
    pointer-events: none; z-index: 900;
  }
</style>
