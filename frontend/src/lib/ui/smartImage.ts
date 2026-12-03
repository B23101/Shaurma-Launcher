// smartImage.ts — Svelte action для <img>, що стискує зображення під фактичний розмір показу.

export function smartImage(node: HTMLImageElement): { destroy(): void } {
  if (node.dataset.smartIgnore !== undefined) {
    return { destroy() {} }
  }

  let cancelled = false
  let ownBlobUrl: string | null = null
  const releaseOwnBlob = () => {
    if (ownBlobUrl) {
      URL.revokeObjectURL(ownBlobUrl)
      ownBlobUrl = null
    }
  }

  const compress = () => {
    if (cancelled) return
    const src = node.currentSrc || node.src
    if (!src || src.startsWith('data:') || src.toLowerCase().endsWith('.gif')) return

    const nw = node.naturalWidth
    const nh = node.naturalHeight
    if (!nw || !nh) return
    if (Math.max(nw, nh) < 96) return

    const cw = node.clientWidth
    const ch = node.clientHeight
    if (!cw || !ch) return
    if (nw < cw * 1.6 && nh < ch * 1.6) return

    const dpr = Math.min(window.devicePixelRatio || 1, 2)
    const tw = Math.max(1, Math.round(cw * dpr))
    const th = Math.max(1, Math.round(ch * dpr))
    const w = Math.min(nw, tw)
    const h = Math.min(nh, th)
    if (w >= nw && h >= nh) return

    try {
      const canvas = document.createElement('canvas')
      canvas.width = w
      canvas.height = h
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, w, h)
      ctx.imageSmoothingEnabled = true
      ctx.imageSmoothingQuality = 'high'
      ctx.drawImage(node, 0, 0, w, h)

      const replace = (blob: Blob | null) => {
        if (!blob || cancelled) return
        const url = URL.createObjectURL(blob)
        if (node.isConnected) {
          const prev = ownBlobUrl
          ownBlobUrl = url
          node.src = url
          if (prev) URL.revokeObjectURL(prev)
        } else {
          URL.revokeObjectURL(url)
        }
      }

      const done = (blob: Blob | null) => {
        replace(blob)
        canvas.width = 0
        canvas.height = 0
      }
      if (canvas.toBlob) {
        canvas.toBlob(done, 'image/webp', 0.85)
      } else {
        canvas.toBlob(done, 'image/jpeg', 0.85)
      }
    } catch {
    }
  }

  const onLoad = () => compress()
  node.addEventListener('load', onLoad)
  if (node.complete && node.naturalWidth > 0) {
    setTimeout(compress, 0)
  }

  return {
    destroy() {
      cancelled = true
      node.removeEventListener('load', onLoad)
      releaseOwnBlob()
    },
  }
}
