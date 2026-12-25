import { App } from '../wails'
import type { UnknownFile } from '../types'

export type UnknownAnswer = 'cancel' | 'continue' | 'sandbox'

export interface UnknownAsk {
  mode: 'mods' | 'pack' | 'shared' // додають моди; ставлять збірку; збірка вже отримана від гравця
  files: UnknownFile[]
  complete: boolean
  from?: string
}

export const unknownFiles = $state<{ ask: UnknownAsk | null; resolve: ((a: UnknownAnswer) => void) | null }>({ ask: null, resolve: null })

let enabled = () => true
let disable = () => {}
/** App.svelte дає доступ до налаштування «попереджати про невідомі файли». */
export function bindUnknownSetting(get: () => boolean, off: () => void) { enabled = get; disable = off }

export function askUnknown(ask: UnknownAsk): Promise<UnknownAnswer> {
  if (!enabled() || ask.files.length === 0) return Promise.resolve('continue')
  return new Promise((resolve) => {
    unknownFiles.ask = ask
    unknownFiles.resolve = resolve
  })
}

export function answerUnknown(answer: UnknownAnswer, dontAsk = false) {
  const r = unknownFiles.resolve
  unknownFiles.ask = null
  unknownFiles.resolve = null
  if (dontAsk) disable()
  r?.(answer)
}

/** Перевірка перед додаванням модів. false — гравець передумав. */
export async function confirmMods(paths: string[]): Promise<boolean> {
  if (!enabled()) return true
  const r = await App.CheckModFiles(paths)
  return (await askUnknown({ mode: 'mods', files: r.unknown ?? [], complete: r.complete })) !== 'cancel'
}

/** Перевірка перед встановленням збірки з файлу. */
export async function confirmPack(path: string): Promise<UnknownAnswer> {
  if (!enabled()) return 'continue'
  const r = await App.CheckModpackFiles(path)
  return askUnknown({ mode: 'pack', files: r.unknown ?? [], complete: r.complete })
}
