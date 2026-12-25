import { App, on } from '../wails'
import type { MascotView } from './types'

/** Бібліотека талісманів: одна на весь лаунчер. */
export const mascots = $state<{ view: MascotView | null }>({ view: null })

let asked = false
export function loadMascots() {
  if (asked) return
  asked = true
  App.GetMascots().then((v) => (mascots.view = v)).catch(() => { asked = false })
  on('mascot:changed', (v: MascotView) => { if (v?.settings) mascots.view = v })
}

export const mascotFile = (name?: string) => (name && mascots.view ? mascots.view.base + name : undefined)
