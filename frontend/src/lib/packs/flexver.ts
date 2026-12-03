// той самий алгоритм порівняння версій, яким Prism сортує списки версій (Minecraft, лоадери) та визначає рекомендовану версію.

export type SectionType = 0 | 1 | 2 | 3

interface Section {
  t: SectionType
  v: string
}

const isDigit = (c: string): boolean => c >= '0' && c <= '9'

function parse(s: string): Section[] {
  const out: Section[] = []
  let i = 0
  const len = s.length
  while (i < len) {
    let t: SectionType = 1
    const c = s[i]
    if (c === '+') break
    let v = ''
    if (c === '-' || c === ' ') {
      v += c
      i++
      if (i < len && !isDigit(s[i])) t = 3
    } else if (isDigit(c)) {
      t = 2
    }
    for (; i < len; i++) {
      const r = s[i]
      if (
        (isDigit(r) !== (t === 2)) ||
        (r === ' ' && t === 2) ||
        (r === '-' && t !== 3) ||
        r === '+'
      ) break
      v += r
    }
    if (v.length) {
      if (t === 2) v = v.replace(/^0+/, '')
      out.push({ t, v })
    }
  }
  return out
}

const NULL_SECTION: Section = { t: 0, v: '' }

function compareSections(a: Section, b: Section): number {
  if (a.t === 2 && b.t === 2) {
    if (a.v.length !== b.v.length) return a.v.length < b.v.length ? -1 : 1
    return a.v < b.v ? -1 : a.v > b.v ? 1 : 0
  }
  if (a.t === 0) return b.t === 3 ? 1 : -1
  if (b.t === 0) return a.t === 3 ? -1 : 1
  const minLen = Math.min(a.v.length, b.v.length)
  for (let k = 0; k < minLen; k++) {
    const ca = a.v.codePointAt(k)!
    const cb = b.v.codePointAt(k)!
    if (ca !== cb) return ca < cb ? -1 : 1
  }
  if (a.v.length !== b.v.length) return a.v.length < b.v.length ? -1 : 1
  return 0
}

// FlexVer-порівняння: -1 якщо a < b, 0 якщо рівні, 1 якщо a > b.
export function flexverCompare(a: string, b: string): number {
  const sa = parse(a)
  const sb = parse(b)
  const n = Math.max(sa.length, sb.length)
  for (let i = 0; i < n; i++) {
    const x = i < sa.length ? sa[i] : NULL_SECTION
    const y = i < sb.length ? sb[i] : NULL_SECTION
    const c = compareSections(x, y)
    if (c !== 0) return c
  }
  return 0
}

// Сортування версій за спаданням (найновіші перші) — те саме, що Prism VersionFilterModel (SortRole, DescendingOrder).
export function sortVersionsDesc<T>(
  versions: T[],
  versionOf: (v: T) => string = (v) => String(v)
): T[] {
  return versions.sort((a, b) => flexverCompare(versionOf(b), versionOf(a)))
}
