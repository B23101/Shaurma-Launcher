<script lang="ts" module>
  import { loadStoredThumb, storeThumb, thumbKey } from './thumbStore'

  let thumbRenderer: ((opts: { slim: boolean; textureUrl?: string; capeTextureUrl?: string }) => Promise<Blob>) | null = null

  const thumbCache = new Map<string, string>()
  const THUMB_CACHE_MAX = 300
  function rememberThumb(key: string, blob: Blob): string {
    const old = thumbCache.get(key)
    if (old) return old
    const url = URL.createObjectURL(blob)
    thumbCache.set(key, url)
    if (thumbCache.size > THUMB_CACHE_MAX) {
      const oldest = thumbCache.keys().next().value as string
      const oldUrl = thumbCache.get(oldest)
      thumbCache.delete(oldest)
      if (oldUrl) URL.revokeObjectURL(oldUrl)
    }
    return url
  }

  let thumbQueue: Promise<void> = Promise.resolve()
  function nextIdle(): Promise<void> {
    return new Promise((resolve) => {
      if (typeof window.requestIdleCallback === 'function') window.requestIdleCallback(() => resolve(), { timeout: 180 })
      else setTimeout(resolve, 16)
    })
  }
  function enqueueThumb<T>(fn: () => Promise<T>): Promise<T> {
    const run = thumbQueue.then(fn, fn)
    thumbQueue = run.then(() => {}, () => {})
    return run
  }

  let thumbModulePromise: Promise<void> | null = null
  function ensureThumbModule(): Promise<void> {
    if (!thumbModulePromise) {
      thumbModulePromise = import('./wardrobe3d').then((mod) => {
        thumbRenderer = mod.renderSkinThumbnail
      })
    }
    return thumbModulePromise
  }
</script>

<script lang="ts">


  let { slim, textureUrl, capeTextureUrl }: { slim: boolean; textureUrl?: string; capeTextureUrl?: string } = $props()

  let imgSrc = $state<string | null>(null)
  let host: HTMLSpanElement | undefined = $state()
  let visible = $state(false)

  $effect(() => {
    const el = host
    if (!el) return
    if (typeof IntersectionObserver === 'undefined') { visible = true; return }
    const io = new IntersectionObserver((entries) => {
      for (const e of entries) visible = e.isIntersecting
    }, { rootMargin: '240px 0px' })
    io.observe(el)
    return () => io.disconnect()
  })

  $effect(() => {
    const url = textureUrl
    const cape = capeTextureUrl
    const isVisible = visible
    if (url === undefined) {
      imgSrc = null
      return
    }
    const key = thumbKey(slim, url, cape ?? '')
    const cached = thumbCache.get(key)
    if (cached) {
      imgSrc = cached
      return
    }
    imgSrc = null
    if (!isVisible) return
    let alive = true
    loadStoredThumb(key)
      .then(async (stored) => {
        if (stored) {
          const u = rememberThumb(key, stored)
          if (alive) imgSrc = u
          return
        }
        if (!alive) return
        const blob = await enqueueThumb(async () => {
          await nextIdle()
          if (!alive) return null
          await ensureThumbModule()
          if (!alive || !thumbRenderer) return null
          return thumbRenderer({ slim, textureUrl: url || undefined, capeTextureUrl: cape || undefined })
        })
        if (!blob) return
        storeThumb(key, blob)
        const u = rememberThumb(key, blob)
        if (alive) imgSrc = u
      })
      .catch(() => {
        if (alive) imgSrc = null
      })
    return () => {
      alive = false
    }
  })
</script>

<span class="wr-mini-3d-host" bind:this={host}>
  {#if imgSrc}
    <img class="wr-mini-3d" src={imgSrc} alt="" draggable="false" />
  {/if}
</span>

<style>
  .wr-mini-3d-host { display:block; width:100%; height:100%; }
  .wr-mini-3d { width:100%; height:100%; object-fit:contain; display:block; user-select:none; -webkit-user-drag:none; }
</style>
