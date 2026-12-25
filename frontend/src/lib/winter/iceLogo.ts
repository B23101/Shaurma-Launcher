// Зимова пасхалка на логотипі: кожен клік наморожує шаурму, останній закуває її в лід,
// пускає іній по краях вікна й розбиває брилу на уламки. Один canvas, живе лише під час ефекту.

interface Bit { x: number; y: number; vx: number; vy: number; a: number; va: number; r: number; life: number; shard: boolean }

const FREEZE = 2.2 // с до розколу
const END = 3.4
const HOLD = 2.5 // скільки тримається намерзле без нових кліків

export function createIceLogo() {
  let canvas: HTMLCanvasElement | null = null
  let raf = 0
  let target: HTMLElement
  let level = 0
  let idle = 0
  let frozen = -1 // час від заморозки, -1 = не заморожено
  let broken = false
  let bits: Bit[] = []
  let frost: number[][] = []

  function burst(x: number, y: number, n: number, speed: number, shard: boolean) {
    for (let i = 0; i < n; i++) {
      const dir = Math.random() * Math.PI * 2
      const sp = speed * (0.4 + Math.random())
      bits.push({ x, y, vx: Math.cos(dir) * sp, vy: Math.sin(dir) * sp - speed * 0.5,
        a: Math.random() * 6, va: (Math.random() - 0.5) * 9, r: shard ? 5 + Math.random() * 9 : 3 + Math.random() * 4, life: 1, shard })
    }
  }

  // Гілки інею ростуть від країв усередину; відрізки відсортовані за відстанню від краю.
  function grow(w: number, h: number) {
    const out: number[][] = []
    const branch = (x: number, y: number, dir: number, len: number, depth: number, dist: number) => {
      const nx = x + Math.cos(dir) * len
      const ny = y + Math.sin(dir) * len
      out.push([x, y, nx, ny, dist + len, depth])
      if (depth <= 0) return
      branch(nx, ny, dir + (Math.random() - 0.5) * 0.4, len * 0.8, depth - 1, dist + len)
      for (const side of [-1, 1]) branch(nx, ny, dir + side * 1.05, len * 0.5, depth - 2, dist + len)
    }
    for (let x = 0; x <= w; x += 90) {
      branch(x, 0, Math.PI / 2 + Math.random() - 0.5, 14 + Math.random() * 14, 4, 0)
      branch(x, h, -Math.PI / 2 + Math.random() - 0.5, 14 + Math.random() * 14, 4, 0)
    }
    for (let y = 45; y < h; y += 90) {
      branch(0, y, Math.random() - 0.5, 14 + Math.random() * 14, 4, 0)
      branch(w, y, Math.PI + Math.random() - 0.5, 14 + Math.random() * 14, 4, 0)
    }
    return out.sort((a, b) => a[4] - b[4])
  }

  function cube(c: CanvasRenderingContext2D, r: DOMRect, k: number, shake: number) {
    const s = r.width * (0.9 + 0.5 * k)
    const x = r.left + r.width / 2 - s / 2 + (Math.random() - 0.5) * shake
    const y = r.top + r.height / 2 - s / 2 + (Math.random() - 0.5) * shake
    const g = c.createLinearGradient(x, y, x + s, y + s)
    g.addColorStop(0, '#f2fcff'); g.addColorStop(0.45, '#8fd4ff'); g.addColorStop(1, '#3f8fd6')
    c.beginPath(); c.roundRect(x, y, s, s, s * 0.2)
    c.globalAlpha = 0.12 + 0.45 * k; c.fillStyle = g; c.fill()
    c.globalAlpha = k; c.strokeStyle = '#e8f9ff'; c.lineWidth = 1.5; c.stroke()
    // відблиск
    c.beginPath(); c.moveTo(x + s * 0.18, y + s * 0.42); c.lineTo(x + s * 0.18, y + s * 0.18); c.lineTo(x + s * 0.42, y + s * 0.18); c.stroke()
    // бурульки
    c.fillStyle = '#cfefff'
    for (const [at, len] of [[0.22, 0.28], [0.5, 0.42], [0.76, 0.22]]) {
      c.beginPath(); c.moveTo(x + s * (at - 0.08), y + s); c.lineTo(x + s * (at + 0.08), y + s); c.lineTo(x + s * at, y + s * (1 + len * k)); c.fill()
    }
    c.globalAlpha = 1
  }

  function flake(c: CanvasRenderingContext2D, b: Bit) {
    c.save(); c.translate(b.x, b.y); c.rotate(b.a); c.globalAlpha = Math.max(0, b.life)
    c.beginPath()
    if (b.shard) {
      c.moveTo(0, -b.r); c.lineTo(b.r * 0.7, b.r * 0.5); c.lineTo(-b.r * 0.5, b.r * 0.3); c.closePath()
      c.fillStyle = 'rgba(160,218,255,.75)'; c.fill()
    } else {
      for (let i = 0; i < 3; i++) { const q = (i * Math.PI) / 3; c.moveTo(-Math.cos(q) * b.r, -Math.sin(q) * b.r); c.lineTo(Math.cos(q) * b.r, Math.sin(q) * b.r) }
    }
    c.strokeStyle = '#eaf9ff'; c.lineWidth = 1.2; c.stroke(); c.restore()
  }

  function stop() {
    cancelAnimationFrame(raf)
    canvas?.remove()
    canvas = null
    bits = []
    level = 0
    frozen = -1
    target?.style.removeProperty('filter')
  }

  function start() {
    if (canvas) return
    canvas = document.createElement('canvas')
    canvas.setAttribute('aria-hidden', 'true')
    canvas.style.cssText = 'position:fixed;inset:0;width:100%;height:100%;pointer-events:none;z-index:2000000'
    document.body.appendChild(canvas)
    const c = canvas.getContext('2d')!
    let last = performance.now()
    const frame = (now: number) => {
      const dt = Math.min(0.05, (now - last) / 1000)
      last = now
      if (!canvas || !target.isConnected) return stop()
      const w = innerWidth
      const h = innerHeight
      const d = devicePixelRatio || 1
      if (canvas.width !== Math.round(w * d) || canvas.height !== Math.round(h * d)) { canvas.width = Math.round(w * d); canvas.height = Math.round(h * d) }
      c.setTransform(d, 0, 0, d, 0, 0)
      c.clearRect(0, 0, w, h)
      const r = target.getBoundingClientRect()

      if (frozen >= 0) {
        frozen += dt
        const fade = Math.min(1, Math.max(0, (END - frozen) / 1))
        const reach = Math.min(1, frozen / 1.4) * 170
        const g = c.createRadialGradient(w / 2, h / 2, Math.min(w, h) * 0.3, w / 2, h / 2, Math.hypot(w, h) / 2)
        g.addColorStop(0, 'rgba(170,220,255,0)'); g.addColorStop(1, `rgba(170,220,255,${0.32 * fade})`)
        c.fillStyle = g; c.fillRect(0, 0, w, h)
        c.strokeStyle = `rgba(230,248,255,${0.7 * fade})`; c.lineWidth = 1
        c.beginPath()
        for (const [x1, y1, x2, y2, dist] of frost) { if (dist > reach) break; c.moveTo(x1, y1); c.lineTo(x2, y2) }
        c.stroke()
        if (frozen < FREEZE) cube(c, r, 1, frozen > FREEZE - 0.6 ? 5 : 0)
        else if (!broken) {
          broken = true
          level = 0
          target.style.removeProperty('filter')
          burst(r.left + r.width / 2, r.top + r.height / 2, 34, 260, true)
          burst(r.left + r.width / 2, r.top + r.height / 2, 40, 210, false)
        }
        if (frozen > END) frozen = -1
      } else if (level > 0) {
        idle += dt
        if (idle > HOLD) { level = Math.max(0, level - dt * 1.5); target.style.filter = level ? `saturate(${1 - level * 0.6}) brightness(${1 + level * 0.2})` : '' }
        if (level > 0) cube(c, r, level, 0)
      }

      bits = bits.filter((b) => b.life > 0)
      for (const b of bits) {
        b.vy += (b.shard ? 620 : 150) * dt
        b.x += b.vx * dt; b.y += b.vy * dt; b.a += b.va * dt; b.life -= dt * 0.85
        flake(c, b)
      }
      if (!bits.length && !level && frozen < 0) return stop()
      raf = requestAnimationFrame(frame)
    }
    raf = requestAnimationFrame(frame)
  }

  return {
    /** count — номер кліку в серії, total — на якому клацанні заморозка. */
    click(el: HTMLElement, count: number, total: number) {
      if (frozen >= 0 || matchMedia('(prefers-reduced-motion: reduce)').matches) return
      target = el
      idle = 0
      level = Math.min(1, count / total)
      el.style.filter = `saturate(${1 - level * 0.6}) brightness(${1 + level * 0.2})`
      const r = el.getBoundingClientRect()
      burst(r.left + r.width / 2, r.top + r.height / 2, 7, 110, false)
      if (count >= total) { frozen = 0; broken = false; frost = grow(innerWidth, innerHeight) }
      start()
    },
    destroy: stop,
  }
}
