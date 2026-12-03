// Текст рядків консолі гри й сервера.
import { escapeHtml } from '../ui/html'

// Підсвітка пошуку у видимому рядку (без ламання кольорового рівня).
export function highlightMatch(text: string, search: string): string {
  if (!search) return escapeHtml(text)
  const q = search.toLowerCase()
  const lower = text.toLowerCase()
  if (lower.length !== text.length) return escapeHtml(text)
  let out = ''
  let i = 0
  let idx = lower.indexOf(q)
  while (idx !== -1) {
    out += escapeHtml(text.slice(i, idx)) + '<mark>' + escapeHtml(text.slice(idx, idx + q.length)) + '</mark>'
    i = idx + q.length
    idx = lower.indexOf(q, i)
  }
  return out + escapeHtml(text.slice(i))
}

export function levelLabel(lvl: string): string {
  if (lvl === 'error') return 'ERR'
  if (lvl === 'warn') return 'WARN'
  if (lvl === 'system') return 'SYS'
  return 'INFO'
}
