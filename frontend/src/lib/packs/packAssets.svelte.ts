import { App } from '../wails'

export const packAssets = $state<Record<string, string>>({})

const inflight = new Set<string>()

const CACHE_KEY = 'shaurma.packAssets.v1'
const CACHE_MAX_BYTES = 2 * 1024 * 1024

interface PersistEntry {
  dataUrl: string
  at: number
}

let persistCache: Record<string, PersistEntry> | null = null

function loadPersistCache(): Record<string, PersistEntry> {
  if (persistCache) return persistCache
  persistCache = {}
  try {
    const raw = localStorage.getItem(CACHE_KEY)
    if (!raw) return persistCache
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      for (const [k, v] of Object.entries(parsed)) {
        if (v && typeof (v as any).dataUrl === 'string') {
          persistCache[k] = { dataUrl: (v as any).dataUrl, at: (v as any).at || 0 }
        }
      }
    }
  } catch { }
  pruneStalePersist()
  return persistCache
}

// pruneStalePersist видаляє записи старші за 30 днів (за at) і переписує кеш, якщо щось прибрано.
function pruneStalePersist() {
  const now = Date.now()
  const cutoff = 30 * 24 * 3600 * 1000
  let removed = false
  for (const [k, v] of Object.entries(persistCache!)) {
    if (now - v.at > cutoff) {
      delete persistCache![k]
      removed = true
    }
  }
  if (removed) {
    try { localStorage.removeItem(CACHE_KEY) } catch { }
    try { localStorage.setItem(CACHE_KEY, JSON.stringify(persistCache)) } catch { }
  }
}

function persistNow() {
  try {
    localStorage.setItem(CACHE_KEY, JSON.stringify(persistCache))
  } catch {
    try {
      const entries = Object.entries(persistCache ?? {}).sort((a, b) => a[1].at - b[1].at)
      const drop = Math.ceil(entries.length / 2)
      for (const [k] of entries.slice(0, drop)) delete persistCache![k]
      localStorage.setItem(CACHE_KEY, JSON.stringify(persistCache))
    } catch { }
  }
}

// Чи варто персистити цей асет: лише іконки (невеликі за розміром), не фони.
function shouldPersist(url: string): boolean {
  return /\/icon\//.test(url) || url.startsWith('data:image/')
}

function bytesOf(dataUrl: string): number {
  return dataUrl.length
}

// Модульний кеш стартує підмішеним з localStorage: усі компоненти, що читають packAssets[url] під час першого рендеру, одразу.
function hydrateFromPersist() {
  const pc = loadPersistCache()
  for (const [k, v] of Object.entries(pc)) {
    packAssets[k] = v.dataUrl
  }
}
hydrateFromPersist()

// isGifAsset — чи це потенційно анімоване зображення: GIF або WebP (за MIME data URL або розширенням у URL).
export function isGifAsset(url: string | undefined | null): boolean {
  if (!url) return false
  return url.startsWith('data:image/gif') || url.startsWith('data:image/webp') || /[.?&_]?\.(gif|webp)($|\?)/i.test(url)
}

// Забуває закешовані локальні асети (іконки/фони кастомних збірок), щоб щойно збережена чи прибрана картинка з'явилась одразу, без.
export function forgetLocalAssets() {
  for (const k of Object.keys(packAssets)) if (k.startsWith('local-file://')) delete packAssets[k]
  for (const k of [...inflight]) if (k.startsWith('local-file://')) inflight.delete(k)
  const pc = loadPersistCache()
  let changed = false
  for (const k of Object.keys(pc)) if (k.startsWith('local-file://')) { delete pc[k]; changed = true }
  if (changed) persistNow()
}

export function packAsset(url: string | undefined | null, maxSide = 0): string | undefined {
  if (!url) return undefined
  if (url.startsWith('data:')) return url
  const side = maxSide > 0 ? Math.min(1920, Math.ceil(maxSide)) : 0
  const key = side ? `${url}#thumb=${side}` : url
  const hit = packAssets[key]
  if (hit !== undefined) return hit || undefined
  if (!inflight.has(key)) {
    inflight.add(key)
    ;(side ? App.GetPackAssetThumbnail(url, side) : App.GetPackAsset(url))
      .then((d) => {
        const dataUrl = d ?? ''
        packAssets[key] = dataUrl
        if (dataUrl && shouldPersist(url)) {
          const pc = loadPersistCache()
          pc[key] = { dataUrl, at: Date.now() }
          let total = Object.values(pc).reduce((n, e) => n + bytesOf(e.dataUrl), 0)
          while (total > CACHE_MAX_BYTES && Object.keys(pc).length > 1) {
            let oldest: string | null = null
            let oldestAt = Infinity
            for (const [k, e] of Object.entries(pc)) {
              if (e.at < oldestAt) { oldestAt = e.at; oldest = k }
            }
            if (!oldest) break
            total -= bytesOf(pc[oldest].dataUrl)
            delete pc[oldest]
          }
          persistNow()
        }
      })
      .catch(() => { packAssets[key] = '' })
      .finally(() => { inflight.delete(key) })
  }
  return undefined
}
