// Варіанти, що створюються у фоні: що зробити, коли вони готові.

export interface VariantCreated { id: string; label: string; cancelled?: boolean; error?: string }

const waiting = new Map<string, () => void>()
const ready = new Set<string>()

/** Виконати після вдалого створення; варіант міг бути готовий ще до цього виклику. */
export function whenCreated(id: string, run: () => void) {
  if (ready.delete(id)) run()
  else waiting.set(id, run)
}

export function variantDone(d: VariantCreated) {
  const run = waiting.get(d.id)
  waiting.delete(d.id)
  if (d.error || d.cancelled) return
  if (run) run()
  else ready.add(d.id)
}
