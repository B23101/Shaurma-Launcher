/** Чим зайнятися, поки ніхто не кличе: перейти чи перебігти кудись або трохи побути на місці. x — частка ширини сторінки. */
export type Whim = { kind: 'go'; x: number; run: boolean } | { kind: 'stay'; motion: string; seconds: number }

const stays: [string, number][] = [['look', 6], ['sit', 12], ['wave', 3], ['think', 6], ['dance', 5], ['crossed', 6], ['cheer', 3], ['stretch', 3.4], ['yawn', 3.2], ['sneeze', 1.8], ['squat', 5.5], ['spin', 1.8], ['spy', 6], ['shrug', 2.6], ['laugh', 3]]

export function whim(rnd: () => number = Math.random): Whim {
  const r = rnd()
  if (r < 0.6) return { kind: 'go', x: 0.04 + 0.92 * rnd(), run: r < 0.25 }
  const [motion, seconds] = stays[Math.min(stays.length - 1, Math.floor(rnd() * stays.length))]
  return { kind: 'stay', motion, seconds: seconds * (0.7 + 0.6 * rnd()) }
}

/** Куди відійти, щоб не затуляти місце at: у бік, де більше простору. */
export const aside = (at: number, width: number, step: number) => (at > width / 2 ? Math.max(step / 2, at - step) : Math.min(width - step / 2, at + step))
