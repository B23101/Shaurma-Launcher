import { machineLoad } from './load.svelte'

/**
 * Кадри для фонових анімацій: сторінка прокидається лише тоді, коли є що малювати, а не на кожне оновлення монітора.
 * На завантаженому ПК частота вдвічі менша.
 */
export function frameTimer(fps = 30) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let raf = 0
  return {
    /** full — кожен кадр монітора: коли гравець сам щось рухає. */
    next(cb: FrameRequestCallback, full = false) {
      this.cancel()
      if (full) { raf = requestAnimationFrame(cb); return }
      const rate = machineLoad.high ? fps / 2 : fps
      timer = setTimeout(() => { raf = requestAnimationFrame(cb) }, 1000 / rate - 6)
    },
    cancel() {
      clearTimeout(timer)
      cancelAnimationFrame(raf)
      timer = undefined
      raf = 0
    },
  }
}
