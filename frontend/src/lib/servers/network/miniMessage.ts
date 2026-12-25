import type { MotdSegment } from '../motd'

const NAMED: Record<string, string> = {
  black: '#000000', dark_blue: '#0000AA', dark_green: '#00AA00', dark_aqua: '#00AAAA', dark_red: '#AA0000',
  dark_purple: '#AA00AA', gold: '#FFAA00', gray: '#AAAAAA', grey: '#AAAAAA', dark_gray: '#555555', dark_grey: '#555555',
  blue: '#5555FF', green: '#55FF55', aqua: '#55FFFF', red: '#FF5555', light_purple: '#FF55FF', yellow: '#FFFF55', white: '#FFFFFF',
}
type Decor = 'bold' | 'italic' | 'underline' | 'strikethrough'
const DECOR: Record<string, Decor | 'none'> = {
  bold: 'bold', b: 'bold', italic: 'italic', i: 'italic', em: 'italic', underlined: 'underline', u: 'underline',
  strikethrough: 'strikethrough', st: 'strikethrough', obfuscated: 'none', obf: 'none',
}

const HEX = /^#[0-9a-f]{6}$/i
const colorOf = (s: string) => (HEX.test(s) ? s : NAMED[s.toLowerCase()] ?? '')
const rgb = (c: string) => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16))

function mix(stops: string[], at: number): string {
  if (stops.length === 1) return stops[0]
  const x = Math.min(0.99999, Math.max(0, at)) * (stops.length - 1)
  const [a, b] = [rgb(stops[Math.floor(x)]), rgb(stops[Math.floor(x) + 1])]
  return '#' + a.map((v, i) => Math.round(v + (b[i] - v) * (x % 1)).toString(16).padStart(2, '0')).join('')
}

interface Frame { name: string; color?: string; stops?: string[]; decor?: Decor; start: number }

// Рядки MOTD так, як їх покаже гра. Невідомі теги лишаються текстом — це підказує про помилку.
export function parseMiniMessage(raw: string): MotdSegment[][] {
  type Ch = { ch: string; color?: string } & Partial<Record<Decor, boolean>>
  const chars: Ch[] = []
  let stack: Frame[] = []
  const paint = (f: Frame) => {
    if (!f.stops) return
    const span = chars.slice(f.start)
    span.forEach((c, i) => { if (!c.color) c.color = mix(f.stops!, span.length > 1 ? i / (span.length - 1) : 0) })
  }
  const push = (text: string) => {
    for (const ch of text) {
      const c: Ch = { ch }
      for (const f of stack) {
        if (f.color) c.color = f.color
        if (f.stops) c.color = undefined
        if (f.decor) c[f.decor] = true
      }
      chars.push(c)
    }
  }
  const re = /\\<|<(\/?)([a-z_#!?][^<>]*)>/gi
  let last = 0
  for (let m = re.exec(raw); m; m = re.exec(raw)) {
    push(raw.slice(last, m.index))
    last = re.lastIndex
    if (m[0] === '\\<') { push('<'); continue }
    const [head, ...args] = m[2].split(':')
    const name = head.toLowerCase()
    if (m[1]) {
      let i = stack.length - 1
      while (i >= 0 && stack[i].name !== name) i--
      if (i >= 0) { stack.slice(i).reverse().forEach(paint); stack = stack.slice(0, i) }
      else push(m[0])
      continue
    }
    const start = chars.length
    if (name === 'newline' || name === 'br') push('\n')
    else if (name === 'reset') { [...stack].reverse().forEach(paint); stack = [] }
    else if (DECOR[name]) stack.push({ name, decor: DECOR[name] === 'none' ? undefined : DECOR[name] as Decor, start })
    else if (name === 'gradient') {
      const stops = args.map(colorOf).filter(Boolean)
      stack.push({ name, stops: stops.length > 1 ? stops : ['#FFFFFF', '#000000'], start })
    } else if (name === 'rainbow') stack.push({ name, stops: ['#ff0000', '#ffff00', '#00ff00', '#00ffff', '#0000ff', '#ff00ff'], start })
    else if ((name === 'color' || name === 'colour' || name === 'c') && colorOf(args[0] ?? '')) stack.push({ name, color: colorOf(args[0]), start })
    else if (colorOf(name)) stack.push({ name, color: colorOf(name), start })
    else push(m[0])
  }
  push(raw.slice(last))
  ;[...stack].reverse().forEach(paint)

  const lines: MotdSegment[][] = [[]]
  for (const { ch, ...style } of chars) {
    if (ch === '\n') { lines.push([]); continue }
    const line = lines[lines.length - 1]
    const prev = line[line.length - 1]
    if (prev && prev.color === style.color && prev.bold === style.bold && prev.italic === style.italic
      && prev.underline === style.underline && prev.strikethrough === style.strikethrough) prev.text += ch
    else line.push({ text: ch, ...style })
  }
  return lines
}
