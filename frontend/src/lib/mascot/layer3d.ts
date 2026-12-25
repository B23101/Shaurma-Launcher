import * as THREE from 'three'

const DEPTH = 0.05 // товщина кубиків
const MAX_SKIN = 128 // детальніші скіни лишаються плоскими: кубиків було б забагато

/**
 * Об'ємний другий шар скіна: кожен непрозорий піксель стає кубиком. flat — плоска коробка шару, skin — розгортка скіна,
 * lift — наскільки шар виступає понад свою плоску модель, одиниць.
 * Повертає null, якщо скін надто детальний.
 */
export function thickLayer(flat: THREE.BufferGeometry, skin: HTMLImageElement | HTMLCanvasElement, lift: number): { geometry: THREE.BufferGeometry; seeThrough: boolean } | null {
  const size = 'naturalWidth' in skin ? skin.naturalWidth : skin.width
  if (!size || size > MAX_SKIN) return null
  const c = document.createElement('canvas')
  c.width = c.height = size
  const g = c.getContext('2d', { willReadFrequently: true })
  if (!g) return null
  g.drawImage(skin, 0, 0)
  const pixels = g.getImageData(0, 0, size, size).data
  const alpha = (u: number, v: number) => pixels[(v * size + u) * 4 + 3]

  const P = flat.getAttribute('position'), T = flat.getAttribute('uv'), N = flat.getAttribute('normal')
  if (!P || !T || !N || P.count % 4) return null
  flat.computeBoundingBox()
  const mid = flat.boundingBox!.getCenter(new THREE.Vector3())
  const pos: number[] = [], uv: number[] = [], nor: number[] = [], index: number[] = []
  let seeThrough = false

  const quad = (a: THREE.Vector3, b: THREE.Vector3, d: THREE.Vector3, e: THREE.Vector3, n: THREE.Vector3, u: number, v: number) => {
    const i = pos.length / 3
    // Порядок вершин такий, щоб грань дивилася назовні.
    const out = b.clone().sub(a).cross(d.clone().sub(a)).dot(n) > 0
    for (const p of [a, b, d, e]) { pos.push(p.x, p.y, p.z); uv.push(u, v); nor.push(n.x, n.y, n.z) }
    index.push(...(out ? [i, i + 1, i + 2, i, i + 2, i + 3] : [i, i + 2, i + 1, i, i + 3, i + 2]))
  }

  for (let f = 0; f < P.count; f += 4) {
    const corner = [0, 1, 2, 3].map((k) => {
      const p = new THREE.Vector3().fromBufferAttribute(P, f + k)
      for (const ax of ['x', 'y', 'z'] as const) p[ax] += Math.sign(p[ax] - mid[ax]) * lift
      return { p, u: Math.round(T.getX(f + k) * size), v: Math.round(T.getY(f + k) * size) }
    })
    const u0 = Math.min(...corner.map((q) => q.u)), u1 = Math.max(...corner.map((q) => q.u))
    const v0 = Math.min(...corner.map((q) => q.v)), v1 = Math.max(...corner.map((q) => q.v))
    const at = (u: number, v: number) => corner.find((q) => q.u === u && q.v === v)?.p
    const o = at(u0, v0), pu = at(u1, v0), pv = at(u0, v1)
    if (!o || !pu || !pv || u1 === u0 || v1 === v0) return null
    const du = pu.clone().sub(o).divideScalar(u1 - u0), dv = pv.clone().sub(o).divideScalar(v1 - v0)
    const n = new THREE.Vector3().fromBufferAttribute(N, f), inward = n.clone().multiplyScalar(-DEPTH)
    const nu = du.clone().normalize(), nv = dv.clone().normalize()
    const solid = (u: number, v: number) => u >= u0 && u < u1 && v >= v0 && v < v1 && alpha(u, v) > 25
    for (let v = v0; v < v1; v++) for (let u = u0; u < u1; u++) {
      if (!solid(u, v)) continue
      if (alpha(u, v) < 230) seeThrough = true
      const cu = (u + 0.5) / size, cv = (v + 0.5) / size
      const a = o.clone().addScaledVector(du, u - u0).addScaledVector(dv, v - v0)
      const b = a.clone().add(du), e = a.clone().add(dv), d = b.clone().add(dv)
      quad(a, b, d, e, n, cu, cv)
      // Внутрішні кути. На ребрі коробки кубик скошений: кубики сусідніх граней сходяться, а не накладаються.
      const inner = (p: THREE.Vector3, iu: number, iv: number) => {
        const q = p.clone().add(inward)
        if (iu === u0) q.addScaledVector(nu, DEPTH); else if (iu === u1) q.addScaledVector(nu, -DEPTH)
        if (iv === v0) q.addScaledVector(nv, DEPTH); else if (iv === v1) q.addScaledVector(nv, -DEPTH)
        return q
      }
      const a2 = inner(a, u, v), b2 = inner(b, u + 1, v), d2 = inner(d, u + 1, v + 1), e2 = inner(e, u, v + 1)
      if (!solid(u - 1, v)) quad(a, e, e2, a2, nu.clone().negate(), cu, cv)
      if (!solid(u + 1, v)) quad(b, d, d2, b2, nu, cu, cv)
      if (!solid(u, v - 1)) quad(a, b, b2, a2, nv.clone().negate(), cu, cv)
      if (!solid(u, v + 1)) quad(e, d, d2, e2, nv, cu, cv)
    }
  }
  const geometry = new THREE.BufferGeometry()
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
  geometry.setAttribute('uv', new THREE.Float32BufferAttribute(uv, 2))
  geometry.setAttribute('normal', new THREE.Float32BufferAttribute(nor, 3))
  geometry.setIndex(index)
  return { geometry, seeThrough }
}
