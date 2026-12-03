
// Секунди → мілісекунди.
export const toMs = (ts: number | undefined | null): number => {
  const n = Number(ts)
  if (!Number.isFinite(n) || n <= 0) return 0
  return n < 1e12 ? n * 1000 : n
}

const MAX_ENTRIES = 500
const timers = new Map<string, ReturnType<typeof setTimeout>>()

export function readActivity(key: string): Record<string, number> {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? '{}')
    if (!v || typeof v !== 'object') return {}
    const out: Record<string, number> = {}
    for (const [id, ts] of Object.entries(v)) {
      const ms = toMs(ts as number)
      if (ms > 0) out[id] = ms
    }
    return out
  } catch { return {} }
}

// Відкладений запис: активність змінюється часто, а localStorage — синхронний.
export function saveActivity(key: string, read: () => Record<string, number>, delay = 800) {
  clearTimeout(timers.get(key))
  timers.set(key, setTimeout(() => {
    timers.delete(key)
    try {
      const entries = Object.entries(read()).filter(([, v]) => v > 0).sort((a, b) => b[1] - a[1]).slice(0, MAX_ENTRIES)
      localStorage.setItem(key, JSON.stringify(Object.fromEntries(entries)))
    } catch { }
  }, delay))
}

// Підмішує нові значення в map, лишаючи більше з двох.
export function mergeActivity(into: Record<string, number>, from: Record<string, number>): boolean {
  let changed = false
  for (const [id, ts] of Object.entries(from)) {
    const ms = toMs(ts)
    if (ms > (into[id] ?? 0)) { into[id] = ms; changed = true }
  }
  return changed
}
