/** Текст помилки з будь-якого значення, яке кинув виклик: рядок, Error або вкладений об'єкт від бекенду. */
export function errorText(e: unknown): string {
  const found = findMessage(e, 0)
  if (found || (e !== null && typeof e === 'object')) return found
  return String(e ?? '')
}

function findMessage(err: unknown, depth: number): string {
  if (err == null || depth > 6) return ''
  if (typeof err === 'string') return err
  if (Array.isArray(err)) {
    for (const x of err) {
      const s = findMessage(x, depth + 1)
      if (s) return s
    }
    return ''
  }
  if (typeof err === 'object') {
    const obj = err as Record<string, unknown>
    for (const k of ['message', 'error', 'msg', 'reason', 'detail']) {
      const s = findMessage(obj[k], depth + 1)
      if (s) return s
    }
    for (const k of Object.keys(obj)) {
      const s = findMessage(obj[k], depth + 1)
      if (s) return s
    }
  }
  return ''
}
