
import { App, on } from '../wails'
import type { Settings } from '../types'
import interRegularUrl from '../../assets/ttf/Inter-Regular.ttf'
import interSemiBoldUrl from '../../assets/ttf/Inter-SemiBold.ttf'
import interExtraBoldUrl from '../../assets/ttf/Inter-ExtraBold.ttf'
import jetbrainsRegularUrl from '../../assets/ttf/JetBrainsMono-Regular.ttf'
import jetbrainsSemiBoldUrl from '../../assets/ttf/JetBrainsMono-SemiBold.ttf'

export interface AccentDef {
  name: string
  main: string
  deep: string
  rgb: string
  gradient?: boolean
}

export const ACCENTS: Record<string, AccentDef> = {
  orange: { name: 'accent.orange', main: '#ff901e', deep: '#ff8633', rgb: '255, 144, 30' },
  violet: { name: 'accent.violet', main: '#9774ff', deep: '#8f6fff', rgb: '151, 116, 255' },
  green:  { name: 'accent.green',  main: '#28ca90', deep: '#3bbf92', rgb: '40, 202, 144' },
  blue:   { name: 'accent.blue',   main: '#5296fa', deep: '#5d92f5', rgb: '82, 150, 250' },
  red:    { name: 'accent.red',    main: '#f75c66', deep: '#ee6068', rgb: '247, 92, 102' },
  sunset: { name: 'accent.sunset', main: '#db8845', deep: '#d373a3', rgb: '219, 136, 69', gradient: true },
  ocean:  { name: 'accent.ocean',  main: '#45a9ce', deep: '#9284db', rgb: '69, 169, 206', gradient: true },
  aurora: { name: 'accent.aurora', main: '#a677db', deep: '#50bcb7', rgb: '166, 119, 219', gradient: true },
}

export const DEFAULT_ACCENT = 'orange'
export const DEFAULT_THEME = 'dark'
export const DEFAULT_FONT = 'inter'

let currentAccent: [string, string?, string?, string?] = [DEFAULT_ACCENT]

export function applyAccent(accent: string, customHex?: string, customMode?: string, customHex2?: string) {
  currentAccent = [accent, customHex, customMode, customHex2]
  let a = ACCENTS[accent]
  if (accent === 'custom' && customHex && /^#[0-9a-fA-F]{6}$/.test(customHex)) {
    const { r, g, b } = hexToRgb(customHex)
    const useGradient = customMode === 'gradient' && customHex2 && /^#[0-9a-fA-F]{6}$/.test(customHex2)
    a = {
      name: 'accent.custom',
      main: customHex,
      deep: useGradient ? (customHex2 as string) : darkenHex(customHex, 0.82),
      rgb: `${r}, ${g}, ${b}`
    }
  }
  a = a ?? ACCENTS[DEFAULT_ACCENT]
  const root = document.documentElement
  if (accent !== 'custom' && root.getAttribute('data-theme') === 'light') {
    const readable = (hex: string) => {
      let color = hex
      while (contrast(color, '#ffffff') < 4.5) color = darkenHex(color, .94)
      return color
    }
    const main = readable(a.main), deep = readable(a.deep)
    const { r, g, b } = hexToRgb(main)
    a = { ...a, main, deep, rgb: `${r}, ${g}, ${b}` }
  }
  root.style.setProperty('--orange', a.main)
  root.style.setProperty('--orange-2', a.deep)
  root.style.setProperty('--orange-rgb', a.rgb)
  root.style.setProperty('--accent-grad', `linear-gradient(135deg, ${a.main}, ${a.deep})`)
  root.style.setProperty('--accent-ink', accentInk(a.main, a.deep))
}

const DARK_INK = '#1c0e00'

function luminance(hex: string): number {
  const { r, g, b } = hexToRgb(hex)
  const ch = (v: number) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4 }
  return 0.2126 * ch(r) + 0.7152 * ch(g) + 0.0722 * ch(b)
}

function contrast(a: string, b: string): number {
  const la = luminance(a), lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

function accentInk(main: string, deep: string): string {
  const white = Math.min(contrast('#ffffff', main), contrast('#ffffff', deep))
  const dark = Math.min(contrast(DARK_INK, main), contrast(DARK_INK, deep))
  return dark > white ? DARK_INK : '#ffffff'
}

function hexToRgb(hex: string): { r: number; g: number; b: number } {
  const n = parseInt(hex.slice(1), 16)
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 }
}

function darkenHex(hex: string, factor: number): string {
  const { r, g, b } = hexToRgb(hex)
  const f = (v: number) => Math.max(0, Math.round(v * factor)).toString(16).padStart(2, '0')
  return `#${f(r)}${f(g)}${f(b)}`
}

let systemThemeMql: MediaQueryList | null = null
let systemThemeHandler: (() => void) | null = null

// 'system' слідує за темою ОС і оновлюється наживо при її зміні.
function stopSystemThemeWatch() {
  if (systemThemeMql && systemThemeHandler) systemThemeMql.removeEventListener('change', systemThemeHandler)
  systemThemeMql = null
  systemThemeHandler = null
}

// Три базові кольори (фон/картки/текст) давали лише «одну коробку»: бічна панель, панелі, поля вводу й рамки виводились з них.
export type ThemeDepth = 'flat' | 'normal' | 'deep'
export interface ThemeExtra {
  sidebar?: string
  panel?: string
  input?: string
  border?: string
  muted?: string
  radius?: number
  depth?: ThemeDepth
}
export const THEME_EXTRA_COLOR_KEYS = ['sidebar', 'panel', 'input', 'border', 'muted'] as const
export const RADIUS_MIN = 40
export const RADIUS_MAX = 200

const HEX6 = /^#[0-9a-fA-F]{6}$/

// Безпечний розбір themeCustomExtra: невалідні ключі просто відкидаються.
export function parseThemeExtra(raw: unknown): ThemeExtra {
  let o: any = raw
  if (typeof raw === 'string') {
    if (!raw.trim()) return {}
    try { o = JSON.parse(raw) } catch { return {} }
  }
  if (!o || typeof o !== 'object') return {}
  const out: ThemeExtra = {}
  for (const k of THEME_EXTRA_COLOR_KEYS) {
    if (typeof o[k] === 'string' && HEX6.test(o[k])) out[k] = o[k].toLowerCase()
  }
  const r = Number(o.radius)
  if (Number.isFinite(r) && r >= RADIUS_MIN && r <= RADIUS_MAX) out.radius = Math.round(r)
  if (o.depth === 'flat' || o.depth === 'normal' || o.depth === 'deep') out.depth = o.depth
  return out
}

// Серіалізація для settings.json: лише задані ключі, порожнє = «всі авто».
export function stringifyThemeExtra(x: ThemeExtra): string {
  const clean = parseThemeExtra(x)
  return Object.keys(clean).length ? JSON.stringify(clean) : ''
}

export function mixHex(a: string, b: string, t: number): string {
  const A = hexToRgb(a), B = hexToRgb(b)
  const f = (x: number, y: number) => Math.round(x + (y - x) * t).toString(16).padStart(2, '0')
  return `#${f(A.r, B.r)}${f(A.g, B.g)}${f(A.b, B.b)}`
}

// Чи вважати власну тему «світлою» (за яскравістю фону) — для коректних тіней і акцентів.
export function isLightPalette(bg: string): boolean {
  return HEX6.test(bg) && luminance(bg) > 0.4
}

const CUSTOM_VARS = [
  '--bg-app', '--bg-window', '--bg-card', '--bg-panel', '--bg-input', '--bg-input-hi',
  '--text', '--text-mute', '--text-dim', '--border', '--border-hi', '--hover', '--hover-strong',
  '--r-sm', '--r-md', '--r-lg', '--r-xl',
  '--lift', '--elev-1', '--elev-2', '--elev-3', '--elev-4',
]

// Тіні для режимів depth: множник на «чорноту» (0 — без тіней, 1 — як у темі за замовчуванням).
function depthShadows(depth: ThemeDepth, light: boolean): Record<string, string> {
  if (depth === 'normal') return {}
  const k = depth === 'flat' ? 0 : 1.6
  const a = (v: number) => Math.min(.9, +(v * k * (light ? .45 : 1)).toFixed(3))
  return {
    '--lift': `0 0 0 1px var(--border)${k ? `, 0 1px 2px rgba(0,0,0,${a(.3)}), 0 12px 32px -12px rgba(0,0,0,${a(.5)})` : ''}`,
    '--elev-1': k ? `0 1px 2px rgba(0,0,0,${a(.3)})` : 'none',
    '--elev-2': k ? `0 6px 16px -6px rgba(0,0,0,${a(.5)})` : 'none',
    '--elev-3': k ? `0 18px 40px -14px rgba(0,0,0,${a(.6)})` : 'none',
    '--elev-4': k ? `0 40px 90px -30px rgba(0,0,0,${a(.7)})` : 'none',
  }
}

// Чисте обчислення CSS-змінних власної теми (без DOM): його використовують і applyTheme (на :root), і живе прев'ю в налаштуваннях.
export function customThemeVars(bg: string, card: string, text: string, extra?: string | ThemeExtra): { vars: Record<string, string>; light: boolean } {
  const x = parseThemeExtra(extra)
  const light = isLightPalette(bg)
  const v: Record<string, string> = {
    '--bg-app': bg,
    '--bg-window': x.sidebar ?? card,
    '--bg-card': card,
    '--bg-panel': x.panel ?? card,
    '--bg-input': x.input ?? card,
    '--text': text,
    '--hover': text + '14',
    '--hover-strong': text + '24',
  }
  if (x.input) v['--bg-input-hi'] = mixHex(x.input, text, .1)
  if (x.muted) {
    v['--text-mute'] = x.muted
    v['--text-dim'] = mixHex(x.muted, bg, .35)
  } else {
    v['--text-mute'] = text + 'b3'
    v['--text-dim'] = text + '80'
  }
  if (x.border) {
    v['--border'] = x.border
    v['--border-hi'] = mixHex(x.border, text, .2)
  } else {
    v['--border'] = text + '1c'
    v['--border-hi'] = text + '33'
  }
  if (x.radius && x.radius !== 100) {
    const s = x.radius / 100
    v['--r-sm'] = `${Math.round(8 * s)}px`
    v['--r-md'] = `${Math.round(10 * s)}px`
    v['--r-lg'] = `${Math.round(16 * s)}px`
    v['--r-xl'] = `${Math.round(24 * s)}px`
  }
  Object.assign(v, depthShadows(x.depth ?? 'normal', light))
  return { vars: v, light }
}

export function applyTheme(theme: string, custom?: { bg?: string; card?: string; text?: string; extra?: string | ThemeExtra }) {
  const root = document.documentElement
  stopSystemThemeWatch()
  let resolved = theme
  if (theme === 'system' && typeof window !== 'undefined' && window.matchMedia) {
    const mql = window.matchMedia('(prefers-color-scheme: light)')
    resolved = mql.matches ? 'light' : 'dark'
    systemThemeMql = mql
    systemThemeHandler = () => { root.setAttribute('data-theme', mql.matches ? 'light' : 'dark'); applyAccent(...currentAccent) }
    mql.addEventListener('change', systemThemeHandler)
  }
  const isCustom = theme === 'custom' && !!custom?.bg && !!custom?.card && !!custom?.text
  const computed = isCustom ? customThemeVars(custom!.bg!, custom!.card!, custom!.text!, custom!.extra) : null
  const t = computed
    ? (computed.light ? 'light' : 'dark')
    : resolved === 'light' ? 'light' : resolved === 'oled' ? 'oled' : 'dark'
  root.setAttribute('data-theme', t)
  applyAccent(...currentAccent)

  for (const k of CUSTOM_VARS) root.style.removeProperty(k)
  if (computed) for (const [k, val] of Object.entries(computed.vars)) root.style.setProperty(k, val)
}

// Вмикач/вимикач декоративних UI-анімацій (Налаштування → Вигляд).
export function applyAnimations(enabled: boolean) {
  document.documentElement.setAttribute('data-animations', enabled ? 'on' : 'off')
}

// Performance Mode (Налаштування → Вигляд) — окремо від animationsEnabled: той лише обнуляє тривалість переходів/keyframes, а.
export function applyPerformanceMode(enabled: boolean) {
  document.documentElement.setAttribute('data-performance-mode', enabled ? 'on' : 'off')
}

// data-platform на <html> — з App.GetPlatform() (runtime.GOOS), викликається один раз при старті.
export function applyPlatform(platform: string) {
  document.documentElement.setAttribute('data-platform', platform)
}

// Кожне вікно — окремий документ зі своїм <html>: inline-змінні кастомної теми (--bg-app/--text/...) і data-* атрибути, які головне.
export function applyAppearance(s: Settings) {
  const x = s as any
  applyAccent(s.accent, s.accentCustom, x.accentCustomMode, x.accentCustom2)
  applyTheme(s.theme, { bg: s.themeCustomBg, card: s.themeCustomCard, text: s.themeCustomText, extra: s.themeCustomExtra })
  applyAnimations(x.animationsEnabled !== false)
  applyPerformanceMode(!!x.performanceMode)
  applyFont(s.font, s.fontPath).catch(() => {})
}

// Синхронізує вигляд вікна з налаштуваннями лаунчера: застосовує зараз і підписується на "settings:saved".
export async function syncAppearance(): Promise<{ settings: Settings | null; off: () => void }> {
  let settings: Settings | null = null
  try {
    const [s, platform] = await Promise.all([
      App.GetSettings(),
      App.GetPlatform().catch(() => ''),
    ])
    settings = s
    applyPlatform(platform)
    applyAppearance(s)
  } catch { }
  const off = on('settings:saved', () => {
    App.GetSettings().then((s: Settings) => applyAppearance(s)).catch(() => {})
  })
  return { settings, off }
}

export const FONTS: Record<string, { ui: string; mono: string }> = {
  inter:     { ui: "'Inter','Segoe UI',sans-serif", mono: "'JetBrains Mono','Consolas',monospace" },
  system:    { ui: "'Segoe UI',system-ui,sans-serif", mono: "'Consolas','Courier New',monospace" },
  jetbrains: { ui: "'JetBrains Mono','Inter',monospace", mono: "'JetBrains Mono','Consolas',monospace" },
  segoe:     { ui: "'Segoe UI',system-ui,sans-serif", mono: "'Consolas','Courier New',monospace" },
  roboto:    { ui: "'Roboto','Segoe UI',system-ui,sans-serif", mono: "'Roboto Mono','Consolas',monospace" },
  consolas:  { ui: "'Consolas','Segoe UI',monospace", mono: "'Consolas','Courier New',monospace" },
  verdana:   { ui: "'Verdana','Segoe UI',sans-serif", mono: "'Consolas','Courier New',monospace" },
  georgia:   { ui: "'Georgia','Times New Roman',serif", mono: "'Consolas','Courier New',monospace" },
  custom:    { ui: "'ShaurmaCustom','Inter','Segoe UI',sans-serif", mono: "'JetBrains Mono','Consolas',monospace" },
}

export const BUNDLED_FONTS: { value: string; label: string }[] = [
]

// Реєструє @font-face для вбудованих шрифтів (assets/ttf) у поточному документі.
function registerBundledFaces() {
  const styleId = 'shaurma-bundled-fonts'
  let style = document.getElementById(styleId) as HTMLStyleElement | null
  if (!style) {
    style = document.createElement('style')
    style.id = styleId
    document.head.appendChild(style)
  }
  style.textContent =
    `@font-face{font-family:'Inter';src:url(${interRegularUrl}) format('truetype');font-weight:400;font-display:swap;}` +
    `@font-face{font-family:'Inter';src:url(${interSemiBoldUrl}) format('truetype');font-weight:600;font-display:swap;}` +
    `@font-face{font-family:'Inter';src:url(${interExtraBoldUrl}) format('truetype');font-weight:800;font-display:swap;}` +
    `@font-face{font-family:'JetBrains Mono';src:url(${jetbrainsRegularUrl}) format('truetype');font-weight:400;font-display:swap;}` +
    `@font-face{font-family:'JetBrains Mono';src:url(${jetbrainsSemiBoldUrl}) format('truetype');font-weight:700;font-display:swap;}`
}

export function registerBundledFonts() {
  registerBundledFaces()
}

// fontFamilyFromPath — CSS-безпечне ім'я сімейства зі шляху до файлу шрифту: "C:\\fonts\\Minecraft.ttf" → "Minecraft".
export function fontFamilyFromPath(path: string): string {
  const base = (path.split(/[\\/]/).pop() ?? 'CustomFont').replace(/\.[^.]+$/, '')
  const clean = base.replace(/[^a-zA-Z0-9-]/g, '-').replace(/-+/g, '-').replace(/^-|-$/g, '')
  return clean || 'CustomFont'
}

// Реєструє @font-face у поточному документі (вікно консолі або головний UI — кожне має свій документ).
async function registerFontFace(styleId: string, family: string, path: string): Promise<boolean> {
  try {
    const dataUrl = await App.LoadFontFile(path)
    if (!dataUrl) return false
    let style = document.getElementById(styleId) as HTMLStyleElement | null
    if (!style) {
      style = document.createElement('style')
      style.id = styleId
      document.head.appendChild(style)
    }
    style.textContent = `@font-face{font-family:'${family}';src:url(${dataUrl}) format('truetype');font-display:swap;}`
    return true
  } catch (e) {
    console.error('font load failed', e)
    return false
  }
}

// Застосувати шрифт інтерфейсу.
export async function applyFont(font: string, fontPath?: string) {
  const key = font || DEFAULT_FONT
  const root = document.documentElement
  let spec = FONTS[key]

  if (key.startsWith('file:')) {
    const path = key.slice(5)
    const family = fontFamilyFromPath(path)
    const ok = await registerFontFace('shaurma-custom-font', family, path)
    if (ok) {
      root.style.setProperty('--font-ui', `'${family}','Inter','Segoe UI',sans-serif`)
      root.style.setProperty('--font-mono', "'JetBrains Mono','Consolas',monospace")
      return
    }
    spec = FONTS[DEFAULT_FONT]
  } else if (key === 'custom' && fontPath) {
    await registerFontFace('shaurma-custom-font', 'ShaurmaCustom', fontPath)
  }

  spec = spec ?? FONTS[DEFAULT_FONT]
  root.style.setProperty('--font-ui', spec.ui)
  root.style.setProperty('--font-mono', spec.mono)
}


// Активні значення шрифтів консолі з урахуванням режиму perType — спільний хелпер для реєстрації faces і переглядача.
export function consoleFontValues(s: Settings): string[] {
  return s.consoleFontMode === 'perType'
    ? [s.consoleInfoFont, s.consoleWarnFont, s.consoleErrorFont]
    : [s.consoleFontFamily]
}

// CSS font-family для значення шрифту консолі (inline-стилі рядків і переглядача).
export function consoleFontStack(f: string): string {
  if (f === 'sans') return 'var(--font-sans)'
  if (f === 'custom') return 'var(--font-console-custom)'
  if (f.startsWith('file:')) return `'${fontFamilyFromPath(f.slice(5))}',var(--font-mono)`
  if (FONTS[f]) return FONTS[f].mono
  return 'var(--font-mono)'
}

// Зареєструвати @font-face для всіх обраних шрифтів консолі у поточному документі.
export async function loadConsoleFonts(values: string[], customPath?: string): Promise<void> {
  const root = document.documentElement
  const seen = new Set<string>()
  for (const v of values) {
    if (v.startsWith('file:')) {
      const path = v.slice(5)
      const family = fontFamilyFromPath(path)
      if (seen.has(family)) continue
      seen.add(family)
      await registerFontFace('shaurma-console-font-' + family, family, path)
    }
  }
  if (values.includes('custom') && customPath) {
    const ok = await registerFontFace('shaurma-console-font', 'ShaurmaConsoleCustom', customPath)
    if (ok) {
      root.style.setProperty('--font-console-custom', "'ShaurmaConsoleCustom','JetBrains Mono','Consolas',monospace")
      return
    }
  }
  root.style.setProperty('--font-console-custom', 'var(--font-mono)')
}


