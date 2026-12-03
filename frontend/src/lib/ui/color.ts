// Кольори.

// Ручне введення hex: приймаємо і без '#', і скорочений #abc.
export function normHex(raw: string): string | null {
  let v = raw.trim().replace(/^#/, '')
  if (/^[0-9a-fA-F]{3}$/.test(v)) v = v.split('').map((c) => c + c).join('')
  return /^[0-9a-fA-F]{6}$/.test(v) ? '#' + v.toLowerCase() : null
}
