<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  let {
    src,
    paused = false,
    class: cls = '',
    alt = '',
    title = '',
  }: {
    src: string
    paused?: boolean
    class?: string
    alt?: string
    title?: string
  } = $props()

  let imgEl = $state<HTMLImageElement | null>(null)
  let frozen = $state<string | null>(null)

  let restartKey = $state(0)
  let wasPaused = false

  // capture — малює поточний кадр <img> у canvas і зберігає його як статичний data URL.
  function capture() {
    if (frozen !== null || !imgEl || !imgEl.complete || !imgEl.naturalWidth) return
    if (!src.startsWith('data:image/gif') && !src.startsWith('data:image/webp')) return
    try {
      let w = imgEl.naturalWidth
      let h = imgEl.naturalHeight
      const maxSide = 256
      if (Math.max(w, h) > maxSide) {
        const s = maxSide / Math.max(w, h)
        w = Math.max(1, Math.round(w * s))
        h = Math.max(1, Math.round(h * s))
      }
      const c = document.createElement('canvas')
      c.width = w
      c.height = h
      const ctx = c.getContext('2d')
      if (ctx) {
        ctx.drawImage(imgEl, 0, 0, w, h)
        frozen = c.toDataURL('image/png')
        return
      }
    } catch {
    }
    frozen = ''
  }

  $effect.pre(() => {
    if (paused) {
      wasPaused = true
      capture()
    } else {
      if (wasPaused) restartKey++
      wasPaused = false
      frozen = null
    }
  })
</script>

{#key `${src}|${restartKey}`}
<img
  bind:this={imgEl}
  src={paused && frozen ? frozen : src}
  class={cls}
  alt={alt}
  use:launcherTip={title}
  loading="eager"
  draggable="false"
  data-anim-managed="1"
  onload={() => {
    if (paused) capture()
  }}
/>
{/key}
