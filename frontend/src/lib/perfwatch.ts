import { App } from './wails'

// Діагностика: повідомляє бекенд про фриз головного потоку інтерфейсу. Нічого не показує гравцю, лише пишеться в лог.
const LONG_TASK_MS = 400
const LOOP_TICK_MS = 500
const LOOP_LAG_MS = 1500

export function startUIPerfWatch() {
  let lastReport = 0
  const report = (kind: 'longtask' | 'loop', ms: number) => {
    const now = Date.now()
    if (now - lastReport < 1000) return
    lastReport = now
    App.ReportUIStall(kind, Math.round(ms)).catch(() => {})
  }

  try {
    const observer = new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        if (entry.duration >= LONG_TASK_MS) report('longtask', entry.duration)
      }
    })
    observer.observe({ type: 'longtask', buffered: false })
  } catch { }

  let last = performance.now()
  document.addEventListener('visibilitychange', () => { last = performance.now() })
  setInterval(() => {
    const now = performance.now()
    const lag = now - last - LOOP_TICK_MS
    last = now
    if (document.visibilityState === 'visible' && lag >= LOOP_LAG_MS) report('loop', lag)
  }, LOOP_TICK_MS)
}
