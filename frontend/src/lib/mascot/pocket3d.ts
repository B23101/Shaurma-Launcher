import * as THREE from 'three'
import { loadImage } from '../wardrobe/wardrobe3d'

/** Збірка в кишені: іконка або символ зі шрифту іконок і колір збірки. */
export interface Stash { slot: number; icon: string; glyph: string; color: string }

const SIDE = 0.2, THICK = 0.04, PX = 128
const POUCH = { w: 0.22, h: 0.2, d: 0.055, y: 0.5 } // накладна кишеня: розмір і висота середини
const LEG = 0.125, LAYER = 0.02 // від середини ноги до її грані й товщина другого шару скіна
const SEAM = 0.03 // наскільки кишеня заходить у ногу: щілини не видно з жодного боку

/** Картка збірки: темна плитка кольору збірки з її іконкою посередині. */
async function face(s: Stash): Promise<THREE.Texture> {
  const c = document.createElement('canvas')
  c.width = c.height = PX
  const g = c.getContext('2d')!
  g.fillStyle = '#1b1b20'
  g.fillRect(0, 0, PX, PX)
  g.globalAlpha = 0.35
  g.fillStyle = s.color
  g.fillRect(0, 0, PX, PX)
  g.globalAlpha = 1
  const img = s.icon ? await loadImage(s.icon).catch(() => null) : null
  if (img?.naturalWidth) {
    const k = Math.min(PX / img.naturalWidth, PX / img.naturalHeight) * 0.94, w = img.naturalWidth * k, h = img.naturalHeight * k
    g.imageSmoothingEnabled = img.naturalWidth > 32
    g.drawImage(img, (PX - w) / 2, (PX - h) / 2, w, h)
  } else if (s.glyph) {
    g.fillStyle = s.color
    g.font = `${PX * 0.66}px "tabler-icons"`
    g.textAlign = 'center'; g.textBaseline = 'middle'
    g.fillText(s.glyph, PX / 2, PX / 2)
  }
  g.strokeStyle = s.color
  g.lineWidth = 8
  g.strokeRect(0, 0, PX, PX)
  const tex = new THREE.CanvasTexture(c)
  tex.colorSpace = THREE.SRGBColorSpace
  return tex
}

/** Шматки скіна для кишені: звичайний шар ноги, а поверх нього — другий. */
function patches(right: boolean, back: boolean): [number, number][] {
  const x = back ? 12 : right ? 0 : 8 // задня або зовнішня грань ноги
  return right ? [[x, 22], [x, 38]] : [[x + 16, 54], [x, 54]]
}
/** Чи намальовано на другому шарі хоч щось: тоді штани товщі. */
function thick(skin: CanvasImageSource, scale: number, at: [number, number]): boolean {
  const c = document.createElement('canvas')
  c.width = c.height = 4
  const g = c.getContext('2d', { willReadFrequently: true })!
  g.drawImage(skin, at[0] * scale, at[1] * scale, 4 * scale, 4 * scale, 0, 0, 4, 4)
  try { return g.getImageData(0, 0, 4, 4).data.some((v, i) => i % 4 === 3 && v > 40) } catch { return true }
}

/** Тканина кишені: шматок тих самих штанів, трохи темніший, зі світлим рубчиком згори й строчкою по краях. */
function cloth(skin: CanvasImageSource, scale: number, right: boolean, back: boolean): THREE.Texture {
  const W = 8, c = document.createElement('canvas')
  c.width = c.height = W * 4
  const g = c.getContext('2d')!
  g.imageSmoothingEnabled = false
  for (const [sx, sy] of patches(right, back)) g.drawImage(skin, sx * scale, sy * scale, 4 * scale, 4 * scale, 0, 0, c.width, c.height)
  g.fillStyle = 'rgba(0,0,0,.2)'
  g.fillRect(0, 0, c.width, c.height)
  g.fillStyle = 'rgba(255,255,255,.22)'
  g.fillRect(0, 0, c.width, 4)
  g.fillStyle = 'rgba(0,0,0,.4)'
  g.fillRect(0, 4, c.width, 2)
  g.fillRect(0, 0, 2, c.height); g.fillRect(c.width - 2, 0, 2, c.height); g.fillRect(0, c.height - 2, c.width, 2)
  const tex = new THREE.CanvasTexture(c)
  tex.colorSpace = THREE.SRGBColorSpace
  tex.magFilter = THREE.NearestFilter
  return tex
}

/**
 * Накладна кишеня на нозі, а в ній збірка: стоїть майже рівно й визирає верхом. Дві кишені по боках, дві ззаду.
 * Координати — від підошов фігури, обличчям до −z; leg — нога, до якої кишеня пришита. scale — у скільки разів скін більший за 64 пікселі.
 */
export async function stash(s: Stash, skin: CanvasImageSource, scale: number): Promise<{ mesh: THREE.Group; leg: 'Right Leg' | 'Left Leg' }> {
  const right = s.slot % 2 === 0, back = s.slot > 1
  const surface = LEG + (thick(skin, scale, patches(right, back)[1]) ? LAYER : 0)
  const map = await face(s)
  const matte = (o: THREE.MeshStandardMaterialParameters) => new THREE.MeshStandardMaterial({ roughness: 1, ...o })
  const edge = matte({ color: new THREE.Color(s.color).multiplyScalar(0.5) }), card = matte({ map })
  const pack = new THREE.Mesh(new THREE.BoxGeometry(SIDE, SIDE, THICK), [edge, edge, edge, edge, card, card])
  pack.position.set(0, POUCH.y + 0.135, surface + THICK / 2 + (back ? 0.002 : 0.012))
  // Збоку верх відхилений від ноги: так збірку видно й тоді, коли він стоїть обличчям до нас.
  pack.rotation.set(back ? 0.07 : 0.14, 0, right ? 0.07 : -0.07)
  const pouch = new THREE.Mesh(new THREE.BoxGeometry(POUCH.w, POUCH.h, POUCH.d + SEAM), matte({ map: cloth(skin, scale, right, back) }))
  pouch.position.set(0, POUCH.y, surface + (POUCH.d - SEAM) / 2)
  const mesh = new THREE.Group()
  mesh.add(pack, pouch)
  mesh.position.x = right ? 0.125 : -0.125
  mesh.rotation.y = back ? 0 : right ? Math.PI / 2 : -Math.PI / 2
  return { mesh, leg: right ? 'Right Leg' : 'Left Leg' }
}
