<script lang="ts">
  import type { MascotItem } from './types'
  import type { MascotStage } from './mascot3d.svelte'
  import { mascotFile } from './mascots.svelte'

  // Один талісман: картинка або сцена 3D. three.js вантажиться лише тоді, коли він справді потрібен.
  let { item, turn = undefined, loose = false, skin = undefined, cape = undefined, onstage = undefined, onerror = undefined }: {
    item: MascotItem
    /** Дозволяє крутити фігуру мишею. */
    turn?: (yaw: number) => void
    /** Фігуру хапають і кидають: довкола потрібен запас полотна. */
    loose?: boolean
    /** Ще не збережені текстури персонажа. */
    skin?: string
    cape?: string
    onstage?: (stage: MascotStage | null) => void
    onerror?: (message: string) => void
  } = $props()

  let host = $state<HTMLDivElement | null>(null)
  let stage: MascotStage | null = null
  let ready = $state(false)

  const look = $derived({
    url: item.kind === 'model' ? mascotFile(item.file) : undefined,
    skin: skin ?? mascotFile(item.file), cape: cape ?? mascotFile(item.cape), slim: item.slim,
    anim: item.anim, pose: item.pose ? { ...item.pose } : undefined, yaw: item.yaw, speed: item.speed, still: item.still,
  })

  // Сцена живе, доки це персонаж чи модель: зміна пози, розміру чи скіна її не перебудовує.
  const solid = $derived(item.kind !== 'image')
  $effect(() => {
    const el = host
    if (!el || !solid) return
    let gone = false
    void import('./mascot3d.svelte').then((m) => {
      if (gone) return
      stage = m.createMascotStage(el, { turn, loose })
      ready = true
    }).catch((e) => onerror?.(String(e)))
    return () => { gone = true; onstage?.(null); stage?.dispose(); stage = null; ready = false }
  })
  $effect(() => {
    const l = look
    if (!ready || !stage) return
    const s = stage
    s.show(l).then(() => { if (s === stage) onstage?.(s) }).catch((e) => onerror?.(String(e?.message ?? e)))
  })
</script>

{#if item.kind === 'image'}
  <img src={mascotFile(item.file)} alt="" draggable="false" />
{:else}
  <div bind:this={host}></div>
{/if}

<style>
  img { display: block; width: 100%; height: 100%; object-fit: contain; object-position: bottom; user-select: none; }
  div { width: 100%; height: 100%; touch-action: none; }
</style>
