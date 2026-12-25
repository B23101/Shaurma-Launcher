// Пам'ять про списки: повторне відкриття показує останній відомий вміст, а перше — заготовки в потрібній кількості.

const lists = new Map<string, unknown[]>()
const KEEP = 12
const COUNTS = 'listCounts'
const KEEP_COUNTS = 200

export function rememberList<T>(key: string, list: T[]) {
  lists.delete(key)
  lists.set(key, list)
  if (lists.size > KEEP) lists.delete(lists.keys().next().value!)
  rememberCount(key, list.length)
}

export const recallList = <T>(key: string): T[] | undefined => lists.get(key) as T[] | undefined

let counts: Record<string, number> | null = null
function load(): Record<string, number> {
  if (!counts) {
    try { counts = JSON.parse(localStorage.getItem(COUNTS) ?? '') ?? {} } catch { counts = {} }
  }
  return counts!
}

/** Скільки рядків було у списку минулого разу. */
export function rememberCount(key: string, n: number) {
  const c = load()
  if (c[key] === n) return
  delete c[key]
  c[key] = n
  const keys = Object.keys(c)
  for (const k of keys.slice(0, Math.max(0, keys.length - KEEP_COUNTS))) delete c[k]
  try { localStorage.setItem(COUNTS, JSON.stringify(c)) } catch { /* сховище недоступне — кількість лишається в пам'яті */ }
}

export const recallCount = (key: string, fallback = 5): number => load()[key] ?? fallback
