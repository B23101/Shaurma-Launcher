import type { ModEntry } from '../types'

/** Стійкий ключ мода: ID не змінюється після оновлення; без нього — назва файлу без розширень. */
export function modKey(m: ModEntry): string {
  const file = m.fileName.toLowerCase().replace(/\.disabled$/, '').replace(/\.jar$/, '')
  const id = (m.id || '').toLowerCase().replace(/\.disabled$/, '').replace(/\.jar$/, '')
  return id || file
}
