import { on } from '../wails'

export const windowActive = $state({ active: true, freezeEnabled: true })

let nativeWindowActive: boolean | null = null
let inited = false
let unsubs: (() => void)[] = []
const frozenImgs = new WeakMap<HTMLImageElement, string>()
const frozenBgs = new WeakMap<HTMLElement, string>()
let pauseObserver: MutationObserver | null = null

function apply() {
  const active = typeof document === 'undefined' || (!document.hidden && (nativeWindowActive ?? document.hasFocus()))
  windowActive.active = active
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-window-active', active ? 'on' : 'off')
    document.documentElement.setAttribute('data-inactive-freeze', windowActive.freezeEnabled ? 'on' : 'off')
  }
  if (active || !windowActive.freezeEnabled) {
    restoreAnimatedContent()
  } else {
    freezeAnimatedContent()
  }
}

// setInactiveFreeze — чи заморожувати анімації неактивного вікна (налаштування).
export function setInactiveFreeze(enabled: boolean) {
  if (windowActive.freezeEnabled === enabled) return
  windowActive.freezeEnabled = enabled
  if (inited) apply()
}

// initWindowActive — єдина точка входу для підписки на активність вікна.
export function initWindowActive(eventName = 'window:active') {
  if (inited || typeof window === 'undefined') return
  inited = true
  if (eventName) {
    try {
      const unsub = on(eventName, (p: any) => {
        if (p && typeof p.active === 'boolean') {
          nativeWindowActive = p.active
          apply()
        }
      })
      unsubs.push(unsub)
    } catch {
    }
  }
  apply()
  const resume = (event: Event) => {
    if (!event.isTrusted || document.hidden) return
    if (nativeWindowActive !== true || !windowActive.active) {
      nativeWindowActive = true
      apply()
    }
  }
  window.addEventListener('focus', resume)
  window.addEventListener('pointerdown', resume, true)
  window.addEventListener('keydown', resume, true)
  window.addEventListener('blur', apply)
  document.addEventListener('visibilitychange', apply)
  unsubs.push(() => {
    window.removeEventListener('focus', resume)
    window.removeEventListener('pointerdown', resume, true)
    window.removeEventListener('keydown', resume, true)
    window.removeEventListener('blur', apply)
    document.removeEventListener('visibilitychange', apply)
  })
}

// Коли вікно неактивне, усі <img> з анімованим вмістом (data:image/gif, data:image/webp або .gif/.webp) заморожуються на поточному.

function isAnimatedImgSrc(src: string): boolean {
  if (!src) return false
  return src.startsWith('data:image/gif') || src.startsWith('data:image/webp') || /\.(gif|webp)(\?|$)/i.test(src)
}

function freezeImg(img: HTMLImageElement) {
  if (frozenImgs.has(img)) return
  if (img.dataset.animManaged === '1') return
  const src = img.currentSrc || img.src
  if (!isAnimatedImgSrc(src)) return
  if (!img.complete || !img.naturalWidth || !img.naturalHeight) {
    img.addEventListener('load', () => {
      if (!windowActive.active) freezeImg(img)
    }, { once: true })
    return
  }
  try {
    const c = document.createElement('canvas')
    c.width = img.naturalWidth
    c.height = img.naturalHeight
    const ctx = c.getContext('2d')
    if (!ctx) return
    ctx.drawImage(img, 0, 0)
    const frozen = c.toDataURL('image/png')
    if (!frozen.startsWith('data:image/png')) return
    frozenImgs.set(img, src)
    img.src = frozen
  } catch {
  }
}

// Заморозка інлайн background-image (банер збірки, фон сторінки), якщо це data:image/gif|webp (packAsset).
function freezeBgs() {
  if (typeof document === 'undefined') return
  const els = document.querySelectorAll<HTMLElement>('[style*="data:image/gif"], [style*="data:image/webp"]')
  for (const el of els) {
    if (frozenBgs.has(el)) continue
    const m = el.style.backgroundImage.match(/url\((['"]?)(data:image\/(?:gif|webp);[^'")]+)\1\)/i)
    if (!m) continue
    const url = m[2]
    const img = new Image()
    img.onload = () => {
      try {
        const c = document.createElement('canvas')
        c.width = img.naturalWidth
        c.height = img.naturalHeight
        const ctx = c.getContext('2d')
        if (!ctx) return
        ctx.drawImage(img, 0, 0)
        const frozen = c.toDataURL('image/png')
        if (!frozen.startsWith('data:image/png')) return
        frozenBgs.set(el, el.style.backgroundImage)
        el.style.backgroundImage = `url('${frozen}')`
      } catch { }
    }
    img.src = url
  }
}

function freezeAnimatedContent() {
  if (typeof document === 'undefined') return
  const imgs = document.querySelectorAll<HTMLImageElement>('img')
  for (const img of imgs) freezeImg(img)
  freezeBgs()
  if (!pauseObserver) {
    pauseObserver = new MutationObserver((muts) => {
      for (const m of muts) {
        for (const node of m.addedNodes) {
          if (node instanceof HTMLImageElement) freezeImg(node)
          else if (node.nodeType === Node.ELEMENT_NODE) {
            const imgs = (node as Element).querySelectorAll?.('img')
            if (imgs) for (const img of imgs) freezeImg(img)
          }
        }
      }
    })
    pauseObserver.observe(document.body, { childList: true, subtree: true })
  }
}

const BLANK_GIF =
  'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=='

function restartAnimatedImg(img: HTMLImageElement, orig: string) {
  img.src = BLANK_GIF
  requestAnimationFrame(() => {
    if (img.isConnected && windowActive.active) img.src = orig
  })
}

function restoreAnimatedContent() {
  if (typeof document === 'undefined') return
  if (pauseObserver) {
    pauseObserver.disconnect()
    pauseObserver = null
  }
  const imgs = document.querySelectorAll<HTMLImageElement>('img')
  for (const img of imgs) {
    const orig = frozenImgs.get(img)
    if (orig) {
      frozenImgs.delete(img)
      if (isAnimatedImgSrc(orig)) restartAnimatedImg(img, orig)
      else img.src = orig
    }
  }
  const els = document.querySelectorAll<HTMLElement>('[style]')
  for (const el of els) {
    const orig = frozenBgs.get(el)
    if (orig) {
      el.style.backgroundImage = orig
      frozenBgs.delete(el)
    }
  }
}

// Для тестів/dev: скинути стан і відписатись (повторний init).
export function resetWindowActive() {
  restoreAnimatedContent()
  for (const u of unsubs) {
    try { u() } catch { }
  }
  unsubs = []
  inited = false
  nativeWindowActive = null
  windowActive.active = true
}
