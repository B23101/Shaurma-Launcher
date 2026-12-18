import { Window } from '../wails'
import { pad, saveBigPicturePref } from './controllerState.svelte'
import { setUIZoomBoost } from './zoom'
import { playPadSound } from './controllerSound'

// Режим для контролера («Big Picture»): повноекранне вікно, крупніший інтерфейс, верхня навігація й полиця збірок.
const BOOST = 1.2
let enteredFullscreen = false

const sleep = (ms: number) => new Promise<void>(r => window.setTimeout(r, ms))
const reduced = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

export async function applyBigPicture(on: boolean, persist = true, animate = true) {
  if (pad.bigPicture === on && document.documentElement.dataset.bp === (on ? 'on' : 'off')) return
  const fx = animate && !reduced()
  if (fx) {
    pad.transition = on ? 'enter' : 'exit'
    playPadSound('mode')
    await sleep(380)
  }
  pad.bigPicture = on
  document.documentElement.dataset.bp = on ? 'on' : 'off'
  if (persist) saveBigPicturePref(on)
  setUIZoomBoost(on ? BOOST : 1)
  try {
    if (on) {
      if (!(await Window.IsFullscreen().catch(() => false))) {
        await Window.Fullscreen()
        enteredFullscreen = true
      }
    } else if (enteredFullscreen) {
      enteredFullscreen = false
      await Window.UnFullscreen()
    }
  } catch { }
  if (fx) {
    await sleep(1100)
    pad.transition = ''
  }
}
