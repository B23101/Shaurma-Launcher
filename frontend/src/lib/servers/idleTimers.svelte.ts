import { App, on } from '../wails'
import type { IdleTimerView } from '../types'

// Відліки «вимкнеться без гравців»: serverId → дедлайн (unix ms). Одна підписка на весь лаунчер.
export const idleTimers = $state<Record<string, number>>({})
export const idleNow = $state({ ms: Date.now() })

let started = false
export function startIdleTimers() {
  if (started) return
  started = true
  const apply = (v: IdleTimerView) => {
    if (v.active && v.deadline) idleTimers[v.serverId] = v.deadline
    else delete idleTimers[v.serverId]
  }
  App.GetIdleTimers().then((l) => (l ?? []).forEach(apply)).catch(() => {})
  on('server:idle', (v: IdleTimerView) => v && apply(v))
  setInterval(() => { idleNow.ms = Date.now() }, 1000)
}
