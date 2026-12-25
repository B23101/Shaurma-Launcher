import { t, getLanguage } from '../i18n.svelte'

const UNITS = ['b', 'kb', 'mb', 'gb', 'tb']

/** Розмір файлу з перекладеними одиницями, напр. «1.5 МБ». */
export function formatBytes(n: number | null | undefined): string {
  let v = Number(n)
  if (!isFinite(v) || v < 0) v = 0
  let i = 0
  while (v >= 1024 && i < UNITS.length - 1) { v /= 1024; i++ }
  return `${i === 0 || v >= 100 ? Math.round(v) : v.toFixed(1)} ${t('unit.' + UNITS[i])}`
}

/** Як formatBytes, але порожньо, якщо розмір невідомий або нуль. */
export function formatBytesOrEmpty(n: number | null | undefined): string {
  return n && n > 0 ? formatBytes(n) : ''
}

/** Розмір у мегабайтах, у тому ж форматі, що formatBytes. */
export function formatMegabytes(mb: number): string {
  return formatBytes(mb * 1024 * 1024)
}

/** Коротке число для лічильників: 1234 → «1.2K», 2500000 → «2.5M». */
export function formatCount(n: number): string {
  if (n >= 1000000) return (n / 1000000).toFixed(1) + 'M'
  if (n >= 1000) return (n / 1000).toFixed(1) + 'K'
  return String(n || 0)
}

/** Дата з рядка ISO у локальному форматі; порожньо, якщо дата невідома або некоректна. */
export function formatDate(s?: string): string {
  if (!s) return ''
  const d = new Date(s)
  return isNaN(d.getTime()) ? '' : d.toLocaleDateString()
}

/** «3 години тому» мовою інтерфейсу; порожньо, якщо дата невідома. */
export function formatAgo(s?: string): string {
  const ms = s ? new Date(s).getTime() : NaN
  if (isNaN(ms)) return ''
  const seconds = Math.round((ms - Date.now()) / 1000)
  if (seconds > -60) return t('time.justNow')
  const units: [Intl.RelativeTimeFormatUnit, number][] = [['year', 31536000], ['month', 2592000], ['day', 86400], ['hour', 3600], ['minute', 60]]
  const [unit, scale] = units.find(([, sec]) => -seconds >= sec) ?? units[units.length - 1]
  let format: Intl.RelativeTimeFormat
  try { format = new Intl.RelativeTimeFormat(getLanguage(), { numeric: 'auto' }) }
  catch { format = new Intl.RelativeTimeFormat('en', { numeric: 'auto' }) }
  return format.format(Math.trunc(seconds / scale), unit)
}

/** День і час, напр. «23 груд., 14:05»; порожньо, якщо дата невідома. */
export function formatDateTime(s?: string): string {
  const d = s ? new Date(s) : null
  if (!d || isNaN(d.getTime())) return ''
  const options: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }
  if (d.getFullYear() !== new Date().getFullYear()) options.year = 'numeric'
  try { return d.toLocaleString(getLanguage(), options) } catch { return d.toLocaleString(undefined, options) }
}
