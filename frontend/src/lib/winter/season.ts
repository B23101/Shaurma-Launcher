// Дати зимового оформлення («ММ-ДД», включно). Та сама логіка, що й у backend/internal/season.
export const DEFAULT_START = '12-10'
export const DEFAULT_END = '01-07'

const MD = /^(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/

export function winterActive(enabled: boolean, start: string, end: string, now: Date = new Date()): boolean {
  if (!enabled) return false
  const s = MD.test(start || '') ? start : DEFAULT_START
  const e = MD.test(end || '') ? end : DEFAULT_END
  const d = `${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
  return s <= e ? d >= s && d <= e : d >= s || d <= e
}

export const daysInMonth = (month: number) => new Date(2000, month, 0).getDate()
