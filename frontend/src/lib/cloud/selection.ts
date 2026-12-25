// Вибір того, що відправляти: ті самі правила успадкування, що й в експорті, плюс групи для гравця.

import { t } from '../i18n.svelte'
import type { ExportTreeNodeData } from '../packs/ExportTreeNode.svelte'
import type { ExportCandidate } from '../types'

export type GroupId = 'look' | 'settings' | 'mods' | 'configs' | 'packs' | 'game' | 'worlds' | 'other'
export type CheckState = ExportTreeNodeData['state']

export const GROUP_ICONS: Record<GroupId, string> = {
  look: 'ti-palette', settings: 'ti-adjustments', mods: 'ti-puzzle', configs: 'ti-settings',
  packs: 'ti-photo', game: 'ti-device-gamepad-2', worlds: 'ti-world', other: 'ti-folder',
}

/** Підпис файлу: службові записи копії мають людські назви. */
export const fileLabel = (path: string) => (path.startsWith('@') ? t('cloud.item.' + path.slice(1).replace('.json', '')) : path)

/** Чи має сенс порівнювати файл рядками. */
export const isTextFile = (path: string) => !/\.(jar|zip|png|jpe?g|webp|gif|ogg|mp3|wav|dat|dat_old|nbt|mca|bin|db|gz|zst|class|dll|so)(\.disabled)?$/i.test(path)
  && path !== '@icon' && path !== '@banner'

export const FILE_GROUPS: GroupId[] = ['mods', 'configs', 'packs', 'game', 'worlds', 'other']

export function groupOf(path: string): GroupId {
  if (path === '@settings.json' || path === '@game.json') return 'settings'
  if (path.startsWith('@')) return 'look'
  const top = path.split('/')[0].toLowerCase()
  if (top === 'mods' || top === 'plugins' || top === 'coremods') return 'mods'
  if (['config', 'defaultconfigs', 'kubejs', 'scripts', 'serverconfig', 'server.properties', 'bukkit.yml', 'spigot.yml', 'paper.yml'].includes(top)) return 'configs'
  if (top === 'resourcepacks' || top === 'shaderpacks' || top === 'texturepacks') return 'packs'
  if (top === 'options.txt' || top === 'optionsof.txt' || top === 'optionsshaders.txt' || top === 'servers.dat') return 'game'
  if (top === 'saves' || /^world(_nether|_the_end)?$/.test(top)) return 'worlds'
  return 'other'
}

export function makeNodes(entries: ExportCandidate[]): ExportTreeNodeData[] {
  return entries.map((entry) => ({ ...entry, children: [], state: 'unchecked', hasUnloadedChildren: entry.type === 'directory' }))
}

function ancestors(paths: string[]): Set<string> {
  const out = new Set<string>()
  for (const path of paths) {
    for (let slash = path.indexOf('/'); slash !== -1; slash = path.indexOf('/', slash + 1)) out.add(path.slice(0, slash))
  }
  return out
}

export function combine(states: CheckState[]): CheckState {
  if (states.length && states.every((s) => s === 'checked')) return 'checked'
  if (states.every((s) => s === 'unchecked')) return 'unchecked'
  return 'indeterminate'
}

export interface Totals { files: number; bytes: number; uncounted: boolean }

/** Проставляє стани вузлів і рахує вибране. */
export function syncChecks(tree: ExportTreeNodeData[], included: string[], excluded: string[]): Totals {
  const inc = new Set(included)
  const exc = new Set(excluded)
  const withIncludes = ancestors(included)
  const withExcludes = ancestors(excluded)
  const totals: Totals = { files: 0, bytes: 0, uncounted: false }
  const walk = (nodes: ExportTreeNodeData[], inherited: boolean) => {
    for (const n of nodes) {
      const own = exc.has(n.path) ? false : inc.has(n.path) ? true : inherited
      walk(n.children, own)
      const mixed = n.hasUnloadedChildren && (own ? withExcludes.has(n.path) : withIncludes.has(n.path))
      n.state = mixed ? 'indeterminate'
        : n.type === 'file' || n.children.length === 0 ? (own ? 'checked' : 'unchecked')
        : combine(n.children.map((c) => c.state))
      if (n.hasUnloadedChildren && n.state !== 'unchecked') totals.uncounted = true
      if (n.type === 'file' && own) { totals.files++; totals.bytes += n.size ?? 0 }
    }
  }
  walk(tree, false)
  return totals
}

/** Ставить одне правило на кожен вузол і прибирає правила нащадків. */
export function setNodes(nodes: ExportTreeNodeData[], on: boolean, included: string[], excluded: string[]) {
  const outside = (path: string) => !nodes.some((n) => path === n.path || path.startsWith(n.path + '/'))
  const paths = nodes.map((n) => n.path)
  return {
    included: [...included.filter(outside), ...(on ? paths : [])],
    excluded: [...excluded.filter(outside), ...(on ? [] : paths)],
  }
}
