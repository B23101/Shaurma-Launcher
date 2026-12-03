// Шрифти з налаштувань.
import type { SettingDef } from '../types'
import { BUNDLED_FONTS } from './theme.svelte'

// Вбудовані шрифти (assets/ttf) домішуються у списки шрифтів схеми: «Шрифт інтерфейсу» і всі шрифти консолі (спільний + perType).
export function withBundledFonts(schema: SettingDef[]): SettingDef[] {
  const fontKeys = new Set(['font', 'consoleFontFamily', 'consoleInfoFont', 'consoleWarnFont', 'consoleErrorFont'])
  return schema.map((d) => {
    if (!fontKeys.has(d.key)) return d
    const opts = [...(d.options ?? [])]
    for (const bf of BUNDLED_FONTS) {
      if (!opts.some((o) => o.value === bf.value)) opts.push({ value: bf.value, label: bf.label })
    }
    return { ...d, options: opts }
  })
}
