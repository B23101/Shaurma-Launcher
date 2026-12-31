import { windowActive } from './windowActive.svelte'

/** high — ПК не встигає малювати лаунчер: прикраси вимикаються, доки навантаження не спаде. */
export const machineLoad = $state({ high: false })

const SAMPLE_EVERY = 4000
const FRAMES = 20
const SLOW_MS = 36 // повільніше за монітор із 30 кадрами на секунду
const HOLD_MIN = 60_000
const HOLD_MAX = 10 * 60_000

/** Рішення за серією вимірів: дві повільні поспіль вмикають полегшений вигляд, назад — після спокійної паузи. */
export function loadJudge() {
  let slowRow = 0, lastSlow = -Infinity, offAt = -Infinity, hold = HOLD_MIN, high = false
  return (gap: number, now: number): boolean => {
    if (gap > SLOW_MS) {
      slowRow++
      lastSlow = now
      if (!high && slowRow >= 2) {
        // Щойно повернули прикраси, а гальма знову: наступного разу чекаємо довше.
        hold = now - offAt < 3 * HOLD_MIN ? Math.min(hold * 2, HOLD_MAX) : HOLD_MIN
        high = true
      }
    } else {
      slowRow = 0
      if (high && now - lastSlow >= hold) { high = false; offAt = now }
    }
    return high
  }
}

const SAMPLE_LIMIT = 2000

// Проміжок, у який вкладаються три чверті кадрів, мс: медіана не помічає, що гальмує кожен третій. 0 — система не малює сторінку взагалі, виміряти нема чого.
function sample(): Promise<number> {
  return new Promise((resolve) => {
    const gaps: number[] = []
    let last = 0
    const limit = setTimeout(() => {
      const seen = gaps.length
      gaps.length = FRAMES
      resolve(last ? SAMPLE_LIMIT / (seen + 1) : 0)
    }, SAMPLE_LIMIT)
    const step = (now: number) => {
      if (gaps.length >= FRAMES) return
      if (last) gaps.push(now - last)
      last = now
      if (gaps.length < FRAMES) requestAnimationFrame(step)
      else { clearTimeout(limit); resolve(gaps.sort((a, b) => a - b)[FRAMES * 3 >> 2]) }
    }
    requestAnimationFrame(step)
  })
}

/** Час від часу міряє кілька кадрів, поки вікно активне. */
export function watchMachineLoad() {
  const judge = loadJudge()
  const run = async () => {
    if (windowActive.active && !document.hidden) {
      const gap = await sample()
      // Вікно могли згорнути посеред виміру: такі кадри нічого не кажуть про навантаження.
      if (gap > 0 && windowActive.active && !document.hidden) {
        const high = judge(gap, performance.now())
        if (high !== machineLoad.high) {
          machineLoad.high = high
          document.documentElement.dataset.load = high ? 'high' : 'normal'
        }
      }
    }
    setTimeout(run, SAMPLE_EVERY)
  }
  setTimeout(run, SAMPLE_EVERY)
}
