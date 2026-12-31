import * as THREE from 'three'
import { GLTFLoader, type GLTF } from 'three/addons/loaders/GLTFLoader.js'
import { acquireRenderer, capeToAtlas, collectCapeMeshes, loadImage, releaseRenderer } from '../wardrobe/wardrobe3d'
import { windowActive } from '../ui/windowActive.svelte'
import { frameTimer } from '../ui/frames'
import { windowVisibility } from '../ui/visible.svelte'
import classicModelUrl from '../../assets/models/skin-model-launcher.glb'
import slimModelUrl from '../../assets/models/skin-model-launcher-slim.glb'
import steveUrl from '../../assets/skins/steve.png'
import { poseAt, samples, type Pose } from './poses'
import { thickLayer } from './layer3d'
import { stash, type Stash } from './pocket3d'
import type { Limbs } from './ragdoll'
import type { Stance } from './tumble'

/** Що показувати. url — модель glTF; без нього малюється персонаж зі скіном. */
export interface MascotLook {
  url?: string
  skin?: string
  cape?: string
  slim?: boolean
  anim?: string
  pose?: Pose
  yaw?: number
  speed?: number
  still?: boolean
}

export interface MascotStage {
  show(look: MascotLook): Promise<void>
  /** Назви анімацій завантаженої моделі. */
  clips(): string[]
  snapshot(height: number): Promise<string>
  /** Тимчасовий рух замість вибраного; null — повернутися до свого. blend — секунд на перехід, rate — у скільки разів швидше. */
  act(motion: string | null, how?: { blend?: number; rate?: number }): void
  /** Згин суглобів у площині екрана, поки тілом керує фізика; null — знову рухається сам. */
  limp(limbs: Limbs | null, mirror: boolean): void
  /** Спалах червоним від удару. */
  hurt(): void
  /** Повертає персонажа обличчям убік (радіани); null — як вибрано. */
  face(yaw: number | null): void
  /** Що стирчить із кишень: предмети закріплені на ногах і рухаються разом із ними. */
  pockets(list: Stash[]): void
  /** Підганяє сцену під новий розмір блока одразу, не чекаючи наступного кадру. */
  resize(): void
  /** Де на екрані стоїть персонаж; null — ще не завантажений або це модель. */
  stance(mirror: boolean): Stance | null
  dispose(): void
}

const JOINTS: Record<string, string> = { h: 'Head', w: 'Waist', ra: 'Right Arm', la: 'Left Arm', rl: 'Right Leg', ll: 'Left Leg', c: 'Cape' }

// Сусідні частини тіла мають грані в одній площині. Щоб вони не мерехтіли, кожна має своє місце в порядку малювання.
const ORDER = ['Left Leg', 'Right Leg', 'Body', 'Left Arm', 'Right Arm', 'Head']

// Швидкі рухи малюються на кожен кадр екрана, спокійні — ощадливо.
const SWIFT = new Set(['run', 'crouch', 'jump', 'land', 'climb', 'hang', 'mantle', 'press', 'pressup', 'ouch'])

function loader(): GLTFLoader {
  const files = new THREE.LoadingManager()
  // Моделі персонажа посилаються на скін, якого поруч немає: замість нього одразу стандартний.
  files.setURLModifier((url) => (url.endsWith('/skin2.png') ? steveUrl : url))
  const l = new GLTFLoader(files)
  // Вбудовані текстури читаються через <img>: запит до blob: сторінці заборонений.
  l.register((parser) => {
    ;(parser as unknown as { textureLoader: THREE.Loader }).textureLoader = new THREE.TextureLoader(parser.options.manager)
    return { name: 'launcher-image-textures' }
  })
  return l
}

function skinTexture(img: HTMLImageElement | HTMLCanvasElement): THREE.Texture {
  const tex = new THREE.Texture(img)
  tex.magFilter = tex.minFilter = THREE.NearestFilter
  tex.colorSpace = THREE.SRGBColorSpace
  tex.flipY = false
  tex.needsUpdate = true
  return tex
}

// Старий скін 64×32 не має окремих лівих руки й ноги: їх замінюють віддзеркалені праві.
function fullSkin(img: HTMLImageElement): HTMLImageElement | HTMLCanvasElement {
  if (img.naturalHeight === img.naturalWidth) return img
  const s = img.naturalWidth / 64
  const c = document.createElement('canvas')
  c.width = c.height = img.naturalWidth
  const g = c.getContext('2d')
  if (!g) return img
  g.imageSmoothingEnabled = false
  g.drawImage(img, 0, 0)
  const part = (sx: number, sy: number, w: number, h: number, dx: number, dy: number) => {
    g.save()
    g.translate((dx + w) * s, dy * s)
    g.scale(-1, 1)
    g.drawImage(img, sx * s, sy * s, w * s, h * s, 0, 0, w * s, h * s)
    g.restore()
  }
  for (const [x, y, dx, dy] of [[0, 16, 16, 48], [40, 16, 32, 48]]) {
    part(x + 4, y, 4, 4, dx + 4, dy); part(x + 8, y, 4, 4, dx + 8, dy)
    part(x + 8, y + 4, 4, 12, dx, dy + 4); part(x + 4, y + 4, 4, 12, dx + 4, dy + 4)
    part(x, y + 4, 4, 12, dx + 8, dy + 4); part(x + 12, y + 4, 4, 12, dx + 12, dy + 4)
  }
  return c
}

function free(root: THREE.Object3D) {
  root.traverse((o) => {
    const mesh = o as THREE.Mesh
    if (!mesh.isMesh) return
    mesh.geometry.dispose()
    for (const mat of Array.isArray(mesh.material) ? mesh.material : [mesh.material]) {
      for (const v of Object.values(mat)) if (v instanceof THREE.Texture) v.dispose()
      mat.dispose()
    }
  })
}

function shadowTexture(): THREE.Texture {
  const c = document.createElement('canvas')
  c.width = c.height = 128
  const g = c.getContext('2d')!
  const r = g.createRadialGradient(64, 64, 4, 64, 64, 62)
  r.addColorStop(0, 'rgba(0,0,0,.55)')
  r.addColorStop(1, 'rgba(0,0,0,0)')
  g.fillStyle = r
  g.fillRect(0, 0, 128, 128)
  return new THREE.CanvasTexture(c)
}

export function createMascotStage(host: HTMLElement, opts: { turn?: (yaw: number) => void; loose?: boolean } = {}): MascotStage {
  const renderer = acquireRenderer()
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.5))
  renderer.toneMapping = THREE.NoToneMapping // рендерер спільний з іншими сценами, кожна ставить своє
  const canvas = renderer.domElement
  // Навколо вільної фігури є запас полотна: розкинуті руки й ноги не обрізаються краєм блока.
  const spare = opts.loose ? 0.3 : 0
  canvas.style.cssText = `display:block;position:relative;max-width:none;left:${-spare * 100}%;top:${-spare * 100}%;width:${(1 + spare * 2) * 100}%;height:${(1 + spare * 2) * 100}%`
  host.appendChild(canvas)

  const scene = new THREE.Scene()
  scene.add(new THREE.AmbientLight(0xffffff, 1.2))
  const sun = new THREE.DirectionalLight(0xffffff, 1.7)
  sun.position.set(2.5, 4, 4)
  scene.add(sun)
  const camera = new THREE.PerspectiveCamera(24, 1, 0.1, 200)
  const turn = new THREE.Group() // напрям погляду
  scene.add(turn)
  const shade = new THREE.Mesh(new THREE.PlaneGeometry(1, 1), new THREE.MeshBasicMaterial({ map: shadowTexture(), transparent: true, depthWrite: false }))
  shade.rotation.x = -Math.PI / 2
  scene.add(shade)

  let look: MascotLook = {}
  let root: THREE.Object3D | null = null
  let body: THREE.Object3D | null = null
  let joints: Record<string, THREE.Object3D> = {}
  let mixer: THREE.AnimationMixer | null = null
  let gltf: GLTF | null = null
  let shown = ''
  let box = new THREE.Box3()
  let seq = 0
  let dead = false
  let t = 0
  let acting: string | null = null
  let since = 0, rate = 1 // коли почався тимчасовий рух і його темп
  let limbs: { bend: Limbs; mirror: boolean } | null = null
  let heading = 0, wanted: number | null = null // тимчасовий поворот і куди він прямує
  // Перехід між рухами: пози суглобів, з яких він почався.
  let past: { quats: Map<THREE.Object3D, THREE.Quaternion>; up: number; left: number; span: number } | null = null
  const euler = new THREE.Euler()

  // Де курсор відносно голови: персонаж трохи дивиться на нього.
  let gaze = [0, 0], eyes = [0, 0]
  const onMove = (e: PointerEvent) => {
    const r = canvas.getBoundingClientRect()
    gaze = [Math.max(-1, Math.min(1, (e.clientX - r.left - r.width / 2) / 600)), Math.max(-1, Math.min(1, (e.clientY - r.top - r.height * 0.2) / 500))]
    wake()
  }
  window.addEventListener('pointermove', onMove, { passive: true })

  // Кут погляду рахується від камери: спиною до неї голова повертається в той самий бік, що й курсор.
  function setPose(p: Pose, follow: boolean) {
    if (!body) return
    const v = (c: string) => (p[c] ?? 0) + (look.pose?.[c] ?? 0)
    for (const [k, name] of Object.entries(JOINTS)) {
      const n = joints[name]
      if (!n) continue
      const side = k === 'la' || k === 'll' ? -1 : 1
      let x = v(k + 'x'), y = v(k + 'y') * side
      if (k === 'h' && follow) { y += eyes[0] * 0.5 * Math.cos(look.yaw ?? 0); x -= eyes[1] * 0.25 }
      n.quaternion.setFromEuler(euler.set(x, y, v(k + 'z') * side, 'YXZ'))
    }
    body.rotation.set(v('rx'), v('ry'), v('rz'), 'YXZ')
    body.position.y = v('up')
  }
  // Поза цієї миті: однакова для кадру анімації й для показу після зміни вигляду.
  function pose() {
    aimLimbs()
    if (!past || !body) return
    const k = 1 - past.left / past.span, s = k * k * (3 - 2 * k)
    for (const [n, q] of past.quats) n.quaternion.copy(q.clone().slerp(n.quaternion, s))
    body.position.y = past.up + (body.position.y - past.up) * s
  }
  function change(span: number) {
    if (!body) return
    const nodes = [body, ...Object.values(joints)]
    past = { quats: new Map(nodes.map((n) => [n, n.quaternion.clone()])), up: body.position.y, left: span, span }
  }
  let skins: THREE.MeshStandardMaterial[] = []
  let pain = 0 // секунд почервоніння лишилося
  function blush() {
    const k = Math.min(pain / 0.25, 1)
    for (const m of skins) { m.color.setRGB(1, 1 - 0.65 * k, 1 - 0.65 * k); m.emissive.setRGB(0.3 * k, 0, 0) }
  }
  let pocketed: Stash[] = []
  let goods: { of: Stash; mesh: THREE.Object3D }[] = []
  let cloth: HTMLImageElement | HTMLCanvasElement | null = null // скін: з нього береться тканина кишень
  let fills = 0
  async function fillPockets(list: Stash[]) {
    pocketed = list
    const my = ++fills, skin = cloth
    if (!skin) return
    // Те, що вже лежить у кишені, не перекладається.
    const same = (g: { of: Stash }) => list.some((s) => s.slot === g.of.slot && s.icon === g.of.icon && s.glyph === g.of.glyph && s.color === g.of.color)
    for (const g of goods) if (!same(g)) { g.mesh.removeFromParent(); free(g.mesh) }
    goods = goods.filter(same)
    const fresh = await Promise.all(list.filter((s) => !goods.some((g) => g.of.slot === s.slot)).map(async (of) => ({ of, ...(await stash(of, skin, skin.width / 64)) })))
    if (dead || my !== fills || !body) { for (const f of fresh) free(f.mesh); return }
    // Кишеня пришивається до ноги, поки та стоїть рівно.
    body.updateMatrixWorld(true)
    for (const f of fresh) {
      const leg = joints[f.leg], was = leg?.quaternion.clone()
      if (!leg || !was) { free(f.mesh); continue }
      const at = body.position.clone(), turned = body.quaternion.clone()
      body.position.set(0, 0, 0); body.quaternion.identity(); leg.quaternion.identity()
      body.add(f.mesh)
      body.updateMatrixWorld(true)
      leg.attach(f.mesh)
      body.position.copy(at); body.quaternion.copy(turned); leg.quaternion.copy(was)
      goods.push({ of: f.of, mesh: f.mesh })
    }
    draw()
    wake()
  }
  const spin = new THREE.Vector3()
  function aimLimbs() {
    if (limbs && body) {
      setPose({}, false)
      body.rotation.set(0, 0, 0); body.position.y = 0
      // Суглоби гнуться навколо осі погляду камери, хоч куди б фігура була повернута.
      spin.set(0, 0, limbs.mirror ? 1 : -1).applyAxisAngle(turn.up, -turn.rotation.y)
      for (const [k, name] of Object.entries(JOINTS)) {
        if (k !== 'c') joints[name]?.quaternion.setFromAxisAngle(spin, k === 'w' ? 0 : limbs.bend[(k === 'h' ? 'head' : k) as keyof Limbs])
      }
      return
    }
    if (look.still && !acting) { setPose(poseAt(look.anim || 'life', stillAt()), false); return }
    const motion = acting ?? (look.anim || 'life')
    setPose(poseAt(motion, acting ? (t - since) * rate : t), !acting && motion !== 'sleep')
  }
  const facing = () => (gltf ? 0 : Math.PI) + (look.yaw ?? 0) + heading

  // Розмах руху міряється без повороту: кадр не залежить від того, куди дивиться фігура.
  function measure() {
    box = new THREE.Box3()
    if (!root) return
    for (const g of goods) g.mesh.visible = false // кадр підбирається за самою фігурою
    turn.rotation.y = 0
    const add = () => { scene.updateMatrixWorld(true); box.union(solid()) }
    if (gltf) {
      const clip = mixer && gltf.animations.find((c) => c.name === shown)
      if (clip && mixer) for (let i = 0; i < 6; i++) { mixer.setTime((clip.duration * i) / 6); add() }
      else add()
    } else if (look.still) { setPose(poseAt(look.anim || 'life', stillAt()), false); add() }
    else for (const at of samples(look.anim || 'life')) { setPose(poseAt(look.anim || 'life', at), false); add() }
    turn.rotation.y = facing()
    for (const g of goods) g.mesh.visible = true
    fit()
  }
  const stillAt = () => (look.anim === 'dance' || look.anim === 'cheer' || look.anim === 'run' || look.anim === 'walk' ? 0.28 : 0)

  function solid(): THREE.Box3 {
    const b = new THREE.Box3()
    turn.traverse((o) => { const m = o as THREE.Mesh; if (m.isMesh && m.visible) b.expandByObject(m, gltf !== null) })
    return b
  }

  function fit() {
    if (box.isEmpty()) return
    if (!gltf) box.min.y = Math.min(box.min.y, 0)
    const w = host.clientWidth || 1, h = host.clientHeight || 1
    renderer.setSize(w * (1 + spare * 2), h * (1 + spare * 2), false)
    camera.aspect = w / h
    if (spare) camera.setViewOffset(w, h, -w * spare, -h * spare, w * (1 + spare * 2), h * (1 + spare * 2))
    aim()
    draw()
  }

  // Ставить камеру так, щоб фігура влазила за будь-якого повороту: під час обертання відстань стала.
  function aim() {
    if (box.isEmpty()) return
    const size = box.getSize(new THREE.Vector3())
    const c = box.getCenter(new THREE.Vector3()).applyAxisAngle(turn.up, turn.rotation.y)
    const across = Math.hypot(size.x, size.z)
    const tan = Math.tan(THREE.MathUtils.degToRad(camera.fov / 2))
    const dist = Math.max(size.y / 2 / tan, across / 2 / (tan * camera.aspect)) * 1.04 + across / 2
    // Ноги стоять на нижньому краю кадру.
    const seen = (dist - across / 2) * tan
    camera.near = dist / 50; camera.far = dist * 10
    camera.position.set(c.x, box.min.y + seen * 0.97, c.z + dist)
    camera.lookAt(c.x, box.min.y + seen * 0.97, c.z)
    camera.updateProjectionMatrix()
    shade.position.set(c.x, (gltf ? box.min.y : 0) + size.y * 0.004, c.z)
    shade.scale.setScalar(gltf ? Math.max(Math.min(size.x, size.y), size.z) * 1.1 : 1.7)
  }

  function draw() {
    if (!dead && root) renderer.render(scene, camera)
  }

  const frames = frameTimer(30)
  let ticking = false, last = 0
  function tick(now: number) {
    ticking = false
    if (dead) return
    const dt = last ? Math.min((now - last) / 1000, 0.1) : 0
    last = now
    step(dt)
    draw()
    if (running()) { ticking = true; frames.next(tick, !!limbs || !!past || SWIFT.has(acting ?? '')) }
  }
  const running = () => !dead && !!root && (!look.still || !!acting || !!limbs || !!past || pain > 0 || heading !== (wanted ?? 0)) && windowActive.active && windowVisibility.visible && (!gltf || !!mixer)
  // Після паузи рух іде з того самого місця.
  function wake() {
    if (!ticking && running()) { last = 0; ticking = true; frames.next(tick, true) }
  }
  function step(dt: number) {
    t += dt * (look.speed || 1)
    if (gltf) { mixer?.update(dt * (look.speed || 1)); return }
    for (const i of [0, 1]) eyes[i] += (gaze[i] - eyes[i]) * Math.min(dt * 4, 1)
    if (pain > 0) { pain = Math.max(0, pain - dt); blush() }
    if (past && (past.left -= dt) <= 0) past = null
    const off = (wanted ?? 0) - heading
    if (off && !limbs) {
      heading = Math.abs(off) < 0.01 ? (wanted ?? 0) : heading + off * Math.min(dt * 9, 1)
      turn.rotation.y = facing()
      aim()
    }
    pose()
  }
  const stopWatch = $effect.root(() => { $effect(() => { if (windowActive.active && windowVisibility.visible) wake() }) })

  const resize = new ResizeObserver(() => fit())
  resize.observe(host)

  let grab: { x: number; yaw: number } | null = null
  if (opts.turn) {
    canvas.style.cursor = 'grab'
    canvas.onpointerdown = (e) => { grab = { x: e.clientX, yaw: look.yaw ?? 0 }; canvas.setPointerCapture(e.pointerId) }
    canvas.onpointermove = (e) => {
      if (!grab) return
      let yaw = grab.yaw + (e.clientX - grab.x) / 110
      yaw = Math.atan2(Math.sin(yaw), Math.cos(yaw))
      opts.turn!(yaw)
    }
    canvas.onpointerup = canvas.onpointercancel = () => { grab = null }
  }

  function clear() {
    mixer?.stopAllAction()
    mixer = null
    if (root) { turn.remove(root); free(root) }
    root = body = null
    goods = []
    gltf = null
    joints = {}
    skins = []
    pain = 0
    past = null
  }

  async function character(l: MascotLook, mine: number) {
    const [model, skin, cape] = await Promise.all([
      loader().loadAsync(l.slim ? slimModelUrl : classicModelUrl),
      loadImage(l.skin || steveUrl).catch(() => loadImage(steveUrl)),
      l.cape ? loadImage(l.cape).catch(() => null) : null,
    ])
    if (dead || mine !== seq) { free(model.scene); return }
    clear()
    const capes = new Set<THREE.Object3D>(collectCapeMeshes(model.scene))
    const full = cloth = fullSkin(skin)
    const tex = skinTexture(full), capeTex = cape ? skinTexture(capeToAtlas(cape)) : null
    model.scene.traverse((o) => {
      const mesh = o as THREE.Mesh
      if (!mesh.isMesh) return
      if (capes.has(mesh) && !capeTex) { mesh.visible = false; return }
      const old = (Array.isArray(mesh.material) ? mesh.material[0] : mesh.material) as THREE.MeshStandardMaterial
      const mat = old.clone()
      mat.map = capes.has(mesh) ? capeTex : tex
      mesh.material = mat
      skins.push(mat)
      const part = jointName(mesh.name), layer = part.endsWith(' Layer')
      const rank = ORDER.indexOf(part.replace(' Layer', '').replace('Hat', 'Head'))
      if (rank >= 0) { mat.polygonOffset = true; mat.polygonOffsetFactor = 0; mat.polygonOffsetUnits = -3 * rank }
      const thick = layer ? thickLayer(mesh.geometry, full, 0.012 + 0.003 * Math.max(rank, 0)) : null
      if (thick) {
        mesh.geometry.dispose()
        mesh.geometry = thick.geometry
        mat.transparent = thick.seeThrough
        mat.depthWrite = true
      }
    })
    // Суглоби — вузли з назвою частини, які самі нічого не малюють.
    model.scene.traverse((o) => {
      const name = jointName(o.name)
      if (!(o as THREE.Mesh).isMesh && Object.values(JOINTS).includes(name)) joints[name] ??= o
    })
    body = new THREE.Group()
    body.add(model.scene)
    root = body
    turn.add(root)
    void fillPockets(pocketed)
  }

  async function model(l: MascotLook, mine: number) {
    const g = await loader().loadAsync(l.url!)
    if (dead || mine !== seq) { free(g.scene); return }
    clear()
    gltf = g
    root = g.scene
    const size = new THREE.Box3().setFromObject(root).getSize(new THREE.Vector3())
    root.scale.multiplyScalar(2 / Math.max(size.y, size.x * 0.6, 1e-6))
    turn.add(root)
    if (g.animations.length) {
      mixer = new THREE.AnimationMixer(root)
    }
  }

  function play() {
    if (!gltf || !mixer) return
    const clip = gltf.animations.find((c) => c.name === look.anim) ?? gltf.animations.find((c) => /idle/i.test(c.name)) ?? gltf.animations[0]
    shown = clip.name
    mixer.stopAllAction()
    mixer.clipAction(clip).reset().play()
  }

  return {
    async show(l) {
      const reload = !root || l.url !== look.url || l.skin !== look.skin || l.cape !== look.cape || !!l.slim !== !!look.slim
      const reframe = reload || l.anim !== look.anim || !!l.still !== !!look.still || JSON.stringify(l.pose) !== JSON.stringify(look.pose)
      const mine = reload ? ++seq : seq
      look = l
      if (reload) {
        try { await (l.url ? model(l, mine) : character(l, mine)) } catch (e) { if (mine === seq) { clear(); draw() } throw e }
        if (dead || mine !== seq) return
      }
      if (!root) return
      if (reframe) { play(); measure() } else { turn.rotation.y = facing(); aim() }
      if (gltf) { if (mixer) mixer.setTime(look.still ? 0 : t) } else pose()
      draw()
      wake()
    },
    clips: () => gltf?.animations.map((c) => c.name) ?? [],
    act(motion, how = {}) {
      if (motion !== acting) change(how.blend ?? 0.3)
      if (motion !== acting || how.rate) since = t
      rate = how.rate ?? 1
      acting = motion
      if (gltf) shade.visible = motion !== 'held' && motion !== 'fall'
      if (!motion && look.still && !gltf) pose()
      draw()
      wake()
    },
    limp(bend, mirror) {
      if (!body || (!bend && !limbs)) return
      if (!bend || !limbs) change(bend ? 0.12 : 0.4)
      limbs = bend && { bend, mirror }
      shade.visible = !bend
      wake()
    },
    hurt() { pain = 0.55; blush(); wake() },
    face(yaw) {
      wanted = yaw === null ? null : yaw - (look.yaw ?? 0)
      wake()
    },
    resize: fit,
    pockets: (list) => void fillPockets(list),
    stance(mirror) {
      if (!body) return null
      const h = host.clientHeight || 1
      const unit = h / 2 / (camera.position.z * Math.tan(THREE.MathUtils.degToRad(camera.fov / 2)))
      return { unit, x: camera.position.x * unit * (mirror ? 1 : -1), up: h / 2 - camera.position.y * unit, yaw: (look.yaw ?? 0) + heading }
    },
    async snapshot(height) {
      const w = host.clientWidth || 1, h = host.clientHeight || 1
      const ratio = renderer.getPixelRatio()
      renderer.setPixelRatio(1)
      renderer.setSize(Math.round((height * w) / h), height, false)
      shade.visible = false
      renderer.render(scene, camera)
      const url = canvas.toDataURL('image/png')
      shade.visible = true
      renderer.setPixelRatio(ratio)
      fit()
      return url
    },
    dispose() {
      dead = true
      frames.cancel()
      stopWatch()
      resize.disconnect()
      window.removeEventListener('pointermove', onMove)
      canvas.onpointerdown = canvas.onpointermove = canvas.onpointerup = canvas.onpointercancel = null
      canvas.style.cssText = ''
      clear()
      free(shade)
      releaseRenderer(renderer)
    },
  }
}

// Завантажувач прибирає з назв вузлів пробіли й додає номери однаковим.
function jointName(name: string): string {
  return name.replace(/_/g, ' ').replace(/ \d+$/, '')
}
