// Рушій 2D-карти: складає готові плитки бекенда на canvas (його малює відеокарта) і лише тоді, коли щось змінилось.
import type { MapRegion } from './types'

export interface Marker {
  key: string
  x: number
  z: number
  icon: string
  color: string
  label: string
  /** Картинка з гри замість значка. */
  img?: HTMLImageElement
  rough?: boolean
  /** Гравець: квадратна голова з ніком; номер у списку гравців. */
  player?: number
  /** Менший номер малюється поверх. */
  rank?: number
}

export interface Box { x0: number; z0: number; x1: number; z1: number }

type Img = { img: HTMLImageElement; ready: boolean; failed: boolean; used: number; bytes: number }

const CACHE_BYTES = 220 * 1024 * 1024
const PARALLEL = 6
export const MIN_SCALE = 1 / 64
export const MAX_SCALE = 24

/** Плитки з чергою: спершу ті, що ближче до центра; те, що зникло з екрана, не вантажиться. */
class Tiles {
  private items = new Map<string, Img>()
  private wanted: { url: string; bytes: number; dist: number }[] = []
  private active = 0
  private clock = 0
  loading = 0

  constructor(private changed: () => void) {}

  begin() { this.wanted = []; this.clock++ }

  get(url: string): HTMLImageElement | null {
    const it = this.items.get(url)
    if (!it) return null
    it.used = this.clock
    return it.ready ? it.img : null
  }

  want(url: string, bytes: number, dist: number) {
    if (!this.items.has(url)) this.wanted.push({ url, bytes, dist })
  }

  end() {
    this.wanted.sort((a, b) => a.dist - b.dist)
    this.loading = this.active + this.wanted.length
    while (this.active < PARALLEL && this.wanted.length) this.load(this.wanted.shift()!)
    let sum = 0
    for (const it of this.items.values()) sum += it.bytes
    if (sum <= CACHE_BYTES) return
    for (const [url, it] of [...this.items].sort((a, b) => a[1].used - b[1].used)) {
      if (sum <= CACHE_BYTES * 0.8 || it.used === this.clock) break
      this.items.delete(url)
      sum -= it.bytes
    }
  }

  private load(w: { url: string; bytes: number }) {
    const img = new Image()
    const it: Img = { img, ready: false, failed: false, used: this.clock, bytes: w.bytes }
    this.items.set(w.url, it)
    this.active++
    const done = (ok: boolean) => {
      it.ready = ok
      it.failed = !ok
      this.active--
      this.changed()
    }
    img.decoding = 'async'
    img.src = w.url
    img.decode().then(() => done(true), () => done(false))
  }

  clear() { this.items.clear(); this.wanted = [] }
}

export interface Scene {
  regions: Map<string, MapRegion>
  /** Адреса плитки регіону; null — шар вимкнено. */
  tileUrl: ((r: MapRegion, level: number) => string) | null
  /** Адреса плитки біомів за seed. */
  seedUrl: ((x: number, z: number, step: number) => string) | null
  chunkGrid: boolean
  regionGrid: boolean
  names: boolean
  slime: ((x: number, z: number) => boolean) | null
  markers: Marker[]
  selected: Set<string>
  unit: 'chunk' | 'region'
  highlight: Map<string, number> | null
  /** Перетягування: звідки й куди. */
  move: { from: [number, number]; to: [number, number] | null } | null
  box: Box | null
  /** Чи малювати на рамці ручки, за які її тягнуть. */
  handles?: boolean
  hover: [number, number] | null
  accent: string
  dark: boolean
}

export const SEED_TILE = 128
export const key = (x: number, z: number) => `${x},${z}`

const glyphs = new Map<string, string>()
function glyph(icon: string): string {
  let g = glyphs.get(icon)
  if (g === undefined) {
    const el = document.createElement('i')
    el.className = 'ti ' + icon
    el.style.cssText = 'position:absolute;visibility:hidden'
    document.body.append(el)
    g = getComputedStyle(el, '::before').content.replace(/^["']|["']$/g, '')
    el.remove()
    glyphs.set(icon, g)
  }
  return g
}

export class MapView {
  cx = 0
  cz = 0
  scale = 1
  width = 0
  height = 0
  scene: Scene
  onframe: (() => void) | null = null
  private ctx: CanvasRenderingContext2D
  private tiles = new Tiles(() => this.draw())
  private raf = 0
  private dpr = 1
  private anim = 0
  private placed: { m: Marker; x: number; y: number; r: number }[] = []

  constructor(private canvas: HTMLCanvasElement, scene: Scene) {
    this.scene = scene
    this.ctx = canvas.getContext('2d', { alpha: false })!
  }

  get loading() { return this.tiles.loading }

  resize(w: number, h: number) {
    this.dpr = Math.min(window.devicePixelRatio || 1, 2)
    this.width = w
    this.height = h
    this.canvas.width = Math.round(w * this.dpr)
    this.canvas.height = Math.round(h * this.dpr)
    this.paint()
  }

  destroy() {
    cancelAnimationFrame(this.raf)
    cancelAnimationFrame(this.anim)
    this.raf = this.anim = 0
    this.onframe = null
    this.tiles.clear()
  }

  toWorld(px: number, py: number): [number, number] {
    return [this.cx + (px - this.width / 2) / this.scale, this.cz + (py - this.height / 2) / this.scale]
  }

  toScreen(x: number, z: number): [number, number] {
    return [(x - this.cx) * this.scale + this.width / 2, (z - this.cz) * this.scale + this.height / 2]
  }

  bounds(): Box {
    const [x0, z0] = this.toWorld(0, 0)
    const [x1, z1] = this.toWorld(this.width, this.height)
    return { x0, z0, x1, z1 }
  }

  pan(dx: number, dy: number) {
    cancelAnimationFrame(this.anim)
    this.cx -= dx / this.scale
    this.cz -= dy / this.scale
    this.draw()
  }

  zoomAt(px: number, py: number, factor: number) {
    cancelAnimationFrame(this.anim)
    const [x, z] = this.toWorld(px, py)
    this.scale = Math.min(MAX_SCALE, Math.max(MIN_SCALE, this.scale * factor))
    this.cx = x - (px - this.width / 2) / this.scale
    this.cz = z - (py - this.height / 2) / this.scale
    this.draw()
  }

  /** Плавний перехід до точки. */
  flyTo(x: number, z: number, scale = this.scale) {
    cancelAnimationFrame(this.anim)
    scale = Math.min(MAX_SCALE, Math.max(MIN_SCALE, scale))
    const from = { x: this.cx, z: this.cz, s: Math.log(this.scale) }
    const to = Math.log(scale)
    const start = performance.now()
    const calm = matchMedia('(prefers-reduced-motion: reduce)').matches
    const step = (now: number) => {
      const k = calm ? 1 : Math.min(1, (now - start) / 420)
      const e = 1 - Math.pow(1 - k, 3)
      this.cx = from.x + (x - from.x) * e
      this.cz = from.z + (z - from.z) * e
      this.scale = Math.exp(from.s + (to - from.s) * e)
      this.draw()
      if (k < 1) this.anim = requestAnimationFrame(step)
    }
    this.anim = requestAnimationFrame(step)
  }

  fit(b: Box, pad = 60) {
    const s = Math.min((this.width - pad) / Math.max(1, b.x1 - b.x0), (this.height - pad) / Math.max(1, b.z1 - b.z0))
    this.flyTo((b.x0 + b.x1) / 2, (b.z0 + b.z1) / 2, Math.min(4, s))
  }

  markerAt(px: number, py: number): Marker | null {
    for (let i = this.placed.length - 1; i >= 0; i--) {
      const p = this.placed[i]
      if (Math.hypot(px - p.x, py - p.y) <= p.r + 2) return p.m
    }
    return null
  }

  draw() {
    if (this.raf) return
    this.raf = requestAnimationFrame(() => { this.raf = 0; this.paint() })
  }

  private paint() {
    const { ctx, scene, scale, width: W, height: H } = this
    if (!W || !H) return
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0)
    ctx.fillStyle = scene.dark ? '#101114' : '#dfe3e8'
    ctx.fillRect(0, 0, W, H)
    const b = this.bounds()
    this.tiles.begin()
    if (scene.seedUrl) this.paintSeed(b)
    if (scene.tileUrl) this.paintRegions(b)
    this.tiles.end()
    if (scene.slime && scale * 16 >= 5) {
      ctx.fillStyle = 'rgba(74, 222, 128, .38)'
      this.eachChunk(b, (x, z, px, py, s) => { if (scene.slime!(x, z)) ctx.fillRect(px, py, s, s) })
    }
    if (scene.highlight) {
      ctx.fillStyle = 'rgba(217, 70, 239, .55)'
      const s = Math.max(16 * scale, 3)
      for (const k of scene.highlight.keys()) {
        const [x, z] = k.split(',')
        const [px, py] = this.toScreen(+x * 16, +z * 16)
        if (px > -s && py > -s && px < W && py < H) ctx.fillRect(px, py, s, s)
      }
    }
    this.paintGrid(b)
    this.paintSelection()
    this.paintMarkers()
    this.onframe?.()
  }

  private eachChunk(b: Box, fn: (x: number, z: number, px: number, py: number, s: number) => void) {
    const s = 16 * this.scale
    for (let z = Math.floor(b.z0 / 16); z <= Math.floor(b.z1 / 16); z++) {
      for (let x = Math.floor(b.x0 / 16); x <= Math.floor(b.x1 / 16); x++) {
        const [px, py] = this.toScreen(x * 16, z * 16)
        fn(x, z, px, py, s)
      }
    }
  }

  /** Малює картинку по цілих пікселях екрана: між плитками немає щілин. */
  private blit(img: HTMLImageElement, x: number, z: number, size: number) {
    const [px, py] = this.toScreen(x, z)
    const [qx, qy] = this.toScreen(x + size, z + size)
    const r = (v: number) => Math.round(v * this.dpr) / this.dpr
    this.ctx.drawImage(img, r(px), r(py), r(qx) - r(px), r(qy) - r(py))
  }

  private paintRegions(b: Box) {
    const { scene, ctx } = this
    const side = 512 * this.scale * this.dpr
    const level = side > 200 ? 0 : side > 48 ? 2 : 4
    ctx.imageSmoothingEnabled = side < 512
    const x0 = Math.floor(b.x0 / 512), x1 = Math.floor(b.x1 / 512), z0 = Math.floor(b.z0 / 512), z1 = Math.floor(b.z1 / 512)
    const visible: MapRegion[] = []
    if ((x1 - x0 + 1) * (z1 - z0 + 1) < scene.regions.size) {
      for (let z = z0; z <= z1; z++) for (let x = x0; x <= x1; x++) {
        const r = scene.regions.get(key(x, z))
        if (r) visible.push(r)
      }
    } else for (const r of scene.regions.values()) if (r.x >= x0 && r.x <= x1 && r.z >= z0 && r.z <= z1) visible.push(r)
    for (const r of visible) {
      const url = scene.tileUrl!(r, level)
      let img = this.tiles.get(url)
      if (!img) {
        this.tiles.want(url, [1048576, 0, 65536, 0, 4096][level], Math.hypot(r.x * 512 + 256 - this.cx, r.z * 512 + 256 - this.cz))
        for (const other of [2, 0, 4]) if (other !== level && (img = this.tiles.get(scene.tileUrl!(r, other)))) break
      }
      if (img) this.blit(img, r.x * 512, r.z * 512, 512)
      else {
        const [px, py] = this.toScreen(r.x * 512, r.z * 512)
        ctx.fillStyle = scene.dark ? 'rgba(255,255,255,.045)' : 'rgba(0,0,0,.05)'
        ctx.fillRect(px, py, 512 * this.scale, 512 * this.scale)
      }
    }
  }

  private paintSeed(b: Box) {
    const { scene, ctx } = this
    // Біоми в грі зберігаються клітинками 4×4 блоки: дрібніше малювати нічого.
    const step = Math.min(1024, Math.max(4, 2 ** Math.ceil(Math.log2(1 / (this.scale * this.dpr)))))
    const draw = (step: number, ask: boolean) => {
      const size = SEED_TILE * step
      for (let z = Math.floor(b.z0 / size); z <= Math.floor(b.z1 / size); z++) {
        for (let x = Math.floor(b.x0 / size); x <= Math.floor(b.x1 / size); x++) {
          const url = scene.seedUrl!(x, z, step)
          const img = this.tiles.get(url)
          if (img) this.blit(img, x * size, z * size, size)
          else if (ask) this.tiles.want(url, 65536, Math.hypot((x + 0.5) * size - this.cx, (z + 0.5) * size - this.cz))
        }
      }
    }
    ctx.imageSmoothingEnabled = false
    // Поки вантажиться потрібний масштаб, видно вже наявний грубший.
    if (step * 4 <= 1024) draw(step * 4, false)
    if (step * 2 <= 1024) draw(step * 2, false)
    draw(step, true)
  }

  private lines(b: Box, size: number) {
    const { ctx } = this
    ctx.beginPath()
    for (let x = Math.floor(b.x0 / size) * size; x <= b.x1; x += size) {
      const px = Math.round(this.toScreen(x, 0)[0]) + 0.5
      ctx.moveTo(px, 0); ctx.lineTo(px, this.height)
    }
    for (let z = Math.floor(b.z0 / size) * size; z <= b.z1; z += size) {
      const py = Math.round(this.toScreen(0, z)[1]) + 0.5
      ctx.moveTo(0, py); ctx.lineTo(this.width, py)
    }
    ctx.stroke()
  }

  private paintGrid(b: Box) {
    const { ctx, scene, scale } = this
    const side = 512 * scale
    ctx.lineWidth = 1
    if (scene.chunkGrid && 16 * scale >= 9) {
      ctx.strokeStyle = scene.dark || scene.tileUrl ? 'rgba(255,255,255,.17)' : 'rgba(0,0,0,.17)'
      this.lines(b, 16)
    }
    if (scene.regionGrid && side >= 22) {
      ctx.strokeStyle = 'rgba(0,0,0,.55)'
      ctx.lineWidth = 3
      this.lines(b, 512)
      ctx.strokeStyle = 'rgba(255,255,255,.55)'
      ctx.lineWidth = 1
      this.lines(b, 512)
    }
    if (scene.names && side >= 96) {
      ctx.font = '600 11px "JetBrains Mono", Consolas, monospace'
      ctx.textBaseline = 'top'
      ctx.textAlign = 'left'
      for (let z = Math.floor(b.z0 / 512); z <= Math.floor(b.z1 / 512); z++) {
        for (let x = Math.floor(b.x0 / 512); x <= Math.floor(b.x1 / 512); x++) {
          if (!scene.regions.has(key(x, z))) continue
          const text = side >= 130 ? `r.${x}.${z}.mca` : `${x}, ${z}`
          const [px, py] = this.toScreen(x * 512, z * 512)
          const w = ctx.measureText(text).width
          ctx.fillStyle = 'rgba(0,0,0,.62)'
          ctx.beginPath(); ctx.roundRect(px + 5, py + 5, w + 10, 18, 6); ctx.fill()
          ctx.fillStyle = '#fff'
          ctx.fillText(text, px + 10, py + 8.5)
        }
      }
    }
  }

  private cell(x: number, z: number): [number, number, number] {
    const u = this.scene.unit === 'chunk' ? 16 : 512
    const [px, py] = this.toScreen(x * u, z * u)
    return [px, py, u * this.scale]
  }

  private paintSelection() {
    const { ctx, scene } = this
    const frame = (x: number, z: number, fill: string, stroke: string, width = 2) => {
      const [px, py, s] = this.cell(x, z)
      if (px + s < 0 || py + s < 0 || px > this.width || py > this.height) return
      ctx.fillStyle = fill
      ctx.fillRect(px, py, s, s)
      ctx.strokeStyle = stroke
      ctx.lineWidth = width
      if (s > 6) ctx.strokeRect(px + width / 2, py + width / 2, s - width, s - width)
    }
    if (scene.hover && !scene.move) frame(...scene.hover, 'rgba(255,255,255,.10)', 'rgba(255,255,255,.75)', 1.5)
    for (const k of scene.selected) {
      const [x, z] = k.split(',')
      frame(+x, +z, 'rgba(255,144,30,.28)', scene.accent)
    }
    if (scene.move) {
      const { from, to } = scene.move
      frame(...from, 'rgba(255,144,30,.34)', scene.accent, 2.5)
      if (to && (to[0] !== from[0] || to[1] !== from[1])) {
        frame(...to, 'rgba(59,130,246,.34)', '#60a5fa', 2.5)
        const [ax, ay, s] = this.cell(...from)
        const [bx, by] = this.cell(...to)
        this.arrow(ax + s / 2, ay + s / 2, bx + s / 2, by + s / 2)
      }
    }
    if (scene.box) {
      const [ax, ay] = this.toScreen(scene.box.x0, scene.box.z0)
      const [bx, by] = this.toScreen(scene.box.x1, scene.box.z1)
      ctx.strokeStyle = scene.accent
      ctx.lineWidth = 1.5
      if (scene.handles) {
        // Готова ділянка видна без відтінку, темнішає все довкола неї.
        ctx.fillStyle = 'rgba(10,11,14,.45)'
        ctx.beginPath()
        ctx.rect(-4, -4, ctx.canvas.width + 8, ctx.canvas.height + 8)
        ctx.rect(ax, ay, bx - ax, by - ay)
        ctx.fill('evenodd')
      } else {
        ctx.fillStyle = 'rgba(255,144,30,.16)'
        ctx.setLineDash([6, 4])
        ctx.fillRect(Math.min(ax, bx), Math.min(ay, by), Math.abs(bx - ax), Math.abs(by - ay))
      }
      ctx.strokeRect(Math.min(ax, bx), Math.min(ay, by), Math.abs(bx - ax), Math.abs(by - ay))
      ctx.setLineDash([])
      if (scene.handles) this.handles(ax, ay, bx, by)
    }
  }

  // Квадратики на кутах і стрілки посередині сторін.
  private handles(ax: number, ay: number, bx: number, by: number) {
    const { ctx } = this
    const mx = (ax + bx) / 2, my = (ay + by) / 2
    ctx.fillStyle = '#fff'
    ctx.strokeStyle = this.scene?.accent ?? '#ff901e'
    ctx.lineWidth = 2
    for (const [x, y] of [[ax, ay], [bx, ay], [ax, by], [bx, by]]) {
      ctx.beginPath()
      ctx.roundRect(x - 6, y - 6, 12, 12, 3)
      ctx.fill(); ctx.stroke()
    }
    const sides: [number, number, number][] = []
    if (bx - ax > 60) sides.push([mx, ay, -Math.PI / 2], [mx, by, Math.PI / 2])
    if (by - ay > 60) sides.push([ax, my, Math.PI], [bx, my, 0])
    for (const [x, y, a] of sides) {
      ctx.save()
      ctx.translate(x, y); ctx.rotate(a)
      ctx.beginPath(); ctx.arc(0, 0, 9, 0, 7); ctx.fill(); ctx.stroke()
      ctx.beginPath(); ctx.moveTo(-2.5, -3.5); ctx.lineTo(1.5, 0); ctx.lineTo(-2.5, 3.5)
      ctx.lineCap = ctx.lineJoin = 'round'; ctx.stroke()
      ctx.restore()
    }
  }

  private arrow(x0: number, y0: number, x1: number, y1: number) {
    const { ctx } = this
    const a = Math.atan2(y1 - y0, x1 - x0)
    for (const [color, w] of [['rgba(0,0,0,.6)', 6], ['#fff', 2.5]] as const) {
      ctx.strokeStyle = color
      ctx.lineWidth = w
      ctx.lineCap = 'round'
      ctx.beginPath()
      ctx.moveTo(x0, y0); ctx.lineTo(x1, y1)
      for (const [x, y, d] of [[x1, y1, a], [x0, y0, a + Math.PI]] as const) {
        ctx.moveTo(x, y); ctx.lineTo(x - 11 * Math.cos(d - 0.5), y - 11 * Math.sin(d - 0.5))
        ctx.moveTo(x, y); ctx.lineTo(x - 11 * Math.cos(d + 0.5), y - 11 * Math.sin(d + 0.5))
      }
      ctx.stroke()
    }
  }

  private paintPlayer(m: Marker, x: number, y: number, r: number) {
    const { ctx } = this
    const s = r * 1.7
    ctx.fillStyle = '#fff'
    ctx.fillRect(x - s / 2 - 2, y - s / 2 - 2, s + 4, s + 4)
    ctx.fillStyle = m.color
    ctx.fillRect(x - s / 2, y - s / 2, s, s)
    if (m.img) {
      ctx.imageSmoothingEnabled = false
      ctx.drawImage(m.img, x - s / 2, y - s / 2, s, s)
    }
    ctx.font = '600 12px system-ui, sans-serif'
    const w = ctx.measureText(m.label).width + 10
    ctx.fillStyle = 'rgba(18, 19, 23, .88)'
    ctx.fillRect(x - w / 2, y + s / 2 + 5, w, 18)
    ctx.fillStyle = '#fff'
    ctx.fillText(m.label, x, y + s / 2 + 14)
  }

  private paintMarkers() {
    const { ctx, scene } = this
    this.placed = []
    const r = this.scale < 0.06 ? 10 : 17
    const cells = new Set<string>()
    const sorted = [...scene.markers].sort((a, b) => (a.rank ?? 5) - (b.rank ?? 5))
    for (const m of sorted) {
      const [x, y] = this.toScreen(m.x, m.z)
      if (x < -r || y < -r || x > this.width + r || y > this.height + r) continue
      // Мітки, що злились би в пляму, показуються одною; наближення їх розділяє.
      const c = `${Math.round(x / (r * 1.5))},${Math.round(y / (r * 1.5))}`
      if ((m.rank ?? 5) >= 3 && cells.has(c)) continue
      cells.add(c)
      this.placed.push({ m, x, y, r })
    }
    this.placed.reverse()
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    for (const { m, x, y } of this.placed) {
      if (m.player !== undefined) { this.paintPlayer(m, x, y, r); continue }
      ctx.beginPath()
      ctx.arc(x, y, r, 0, Math.PI * 2)
      ctx.fillStyle = m.img ? 'rgba(92, 102, 118, .95)' : m.color
      ctx.fill()
      ctx.lineWidth = 2
      ctx.strokeStyle = m.img ? m.color : m.rough ? 'rgba(255,255,255,.55)' : '#fff'
      if (m.rough) ctx.setLineDash([3, 3])
      ctx.stroke()
      ctx.setLineDash([])
      if (m.img) {
        const s = r * 1.66
        // Мініатюра велика — зменшується зі згладжуванням; піксельний значок гри має лишитись чітким.
        ctx.imageSmoothingEnabled = m.img.width > 64
        ctx.imageSmoothingQuality = 'high'
        ctx.drawImage(m.img, x - s / 2, y - s / 2, s, s)
      } else if (r > 10) {
        ctx.fillStyle = '#fff'
        ctx.font = '17px "tabler-icons"'
        ctx.fillText(glyph(m.icon), x, y + 0.5)
      }
    }
  }
}

/** Чанк слизнів — та сама формула, що й у грі. */
export function slimeTest(seed: string): (x: number, z: number) => boolean {
  const s = BigInt(seed)
  const cache = new Map<string, boolean>()
  const M = (1n << 48n) - 1n
  const i32 = (v: number) => BigInt(v | 0)
  return (x, z) => {
    const k = key(x, z)
    let v = cache.get(k)
    if (v === undefined) {
      const mixed = (s + i32(Math.imul(Math.imul(x, x), 4987142)) + i32(Math.imul(x, 5947611)) + i32(Math.imul(z, z)) * 4392871n + i32(Math.imul(z, 389711))) ^ 987234911n
      let r = (BigInt.asIntN(64, mixed) ^ 0x5DEECE66Dn) & M
      let bits: number
      do {
        r = (r * 0x5DEECE66Dn + 11n) & M
        bits = Number(r >> 17n)
        v = bits % 10 === 0
      } while (bits - (bits % 10) + 9 > 0x7fffffff)
      if (cache.size > 200_000) cache.clear()
      cache.set(k, v)
    }
    return v
  }
}
