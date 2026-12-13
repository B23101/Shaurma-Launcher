import type { BrowserVersionView } from '../types'

// Recommended version, as Modrinth picks it: newest release, else beta, else alpha, else the newest of any kind.
// The list is expected newest first (as the backend returns it).
export function pickRecommended(list: BrowserVersionView[]): BrowserVersionView | null {
  return list.find(v => v.versionType === 'release')
    ?? list.find(v => v.versionType === 'beta')
    ?? list.find(v => v.versionType === 'alpha')
    ?? list[0]
    ?? null
}
