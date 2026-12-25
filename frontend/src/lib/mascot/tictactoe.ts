/** Дошка 3×3: порожня клітинка, хрестик або нулик. */
export type Mark = 'x' | 'o'
export type Cells = (Mark | '')[]

const LINES = [[0, 1, 2], [3, 4, 5], [6, 7, 8], [0, 3, 6], [1, 4, 7], [2, 5, 8], [0, 4, 8], [2, 4, 6]]

/** Клітинки виграшного ряду або null. */
export const winning = (c: Cells): number[] | null => LINES.find(([a, b, d]) => c[a] && c[a] === c[b] && c[a] === c[d]) ?? null

/** Куди піти: добиває свій ряд, закриває чужий, любить центр. Часом неуважний, тож хтось та виграє. */
export function choose(c: Cells, me: Mark, chance: () => number = Math.random): number {
  const open = c.flatMap((v, i) => (v ? [] : [i]))
  const closes = (who: Mark) => open.find((i) => winning(c.map((v, n) => (n === i ? who : v))))
  const win = closes(me)
  if (win !== undefined && chance() < 0.95) return win
  const block = closes(me === 'x' ? 'o' : 'x')
  if (block !== undefined && chance() < 0.7) return block
  if (!c[4] && chance() < 0.5) return 4
  return open[Math.floor(chance() * open.length)]
}
