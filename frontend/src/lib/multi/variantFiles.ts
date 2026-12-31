import type { ExportTreeNodeData } from '../packs/ExportTreeNode.svelte'
import type { InheritMode, InheritRules, VariantFile, VariantPreview } from '../types'

export const CATEGORIES = ['mods', 'shaderpacks', 'resourcepacks', 'config', 'other'] as const

export function categoryOf(path: string): string {
  const top = path.split('/')[0]
  if (top === 'mods' || top === 'shaderpacks' || top === 'resourcepacks') return top
  if (top === 'config' || top === 'defaultconfigs' || (!path.includes('/') && path.startsWith('options'))) return 'config'
  return 'other'
}

/** Що насправді буде з файлом — те саме правило, що й на бекенді: категорія → найдовша тека чи файл → мод. */
export function modeOf(rules: InheritRules, f: VariantFile, category: string): InheritMode {
  let mode: InheritMode = rules.categories[category]?.mode ?? 'off'
  let best = -1
  for (const p of rules.paths ?? []) {
    if (inside(f.path, p.path) && p.path.length > best) { best = p.path.length; mode = p.mode }
  }
  const mod = f.modId ? rules.mods?.find((m) => m.modId === f.modId) : undefined
  return mod?.mode ?? mode
}

export const inside = (path: string, dir: string) => path === dir || path.startsWith(dir + '/')

/** Скільки файлів береться і скільки місця вони займуть на диску. */
export function takenOf(rules: InheritRules, preview: VariantPreview, category: string): { files: number; once: number; bytes: number; disk: number } {
  const out = { files: 0, once: 0, bytes: 0, disk: 0 }
  for (const f of preview.files) {
    if (categoryOf(f.path) !== category) continue
    const mode = modeOf(rules, f, category)
    if (mode === 'off') continue
    out.files++
    if (mode === 'once') out.once++
    out.bytes += f.size
    // Файли, що оновлюються разом, лежать на диску один раз; конфіги — завжди копії.
    if (!(mode === 'sync' && preview.sharedStorage && category !== 'config' && category !== 'other')) out.disk += f.size
  }
  return out
}

/** Дерево тек категорії. Сама тека mods, shaderpacks чи resourcepacks не показується — вона вже в назві рядка. */
export function buildTree(files: VariantFile[], category: string, query = ''): ExportTreeNodeData[] {
  const q = query.trim().toLowerCase()
  const hide = category !== 'config' && category !== 'other' ? 1 : 0
  const top: ExportTreeNodeData[] = []
  const dirs = new Map<string, ExportTreeNodeData>()
  for (const f of files) {
    if (categoryOf(f.path) !== category || (q && !f.path.toLowerCase().includes(q) && !f.name?.toLowerCase().includes(q))) continue
    const parts = f.path.split('/')
    let level = top
    for (let i = hide; i < parts.length; i++) {
      const path = parts.slice(0, i + 1).join('/')
      const leaf = i === parts.length - 1
      let node = leaf ? undefined : dirs.get(path)
      if (!node) {
        node = { path, type: leaf ? 'file' : 'directory', size: 0, defaultSelected: false, children: [], state: 'unchecked', collapsed: !q }
        if (!leaf) dirs.set(path, node)
        level.push(node)
      }
      node.size = (node.size ?? 0) + f.size
      level = node.children
    }
  }
  const sort = (list: ExportTreeNodeData[]) => {
    list.sort((a, b) => (a.type === b.type ? a.path.localeCompare(b.path) : a.type === 'directory' ? -1 : 1))
    for (const n of list) sort(n.children)
  }
  sort(top)
  return top
}

/** Нові правила після вибору режиму для теки чи файлу. */
export function withMode(rules: InheritRules, files: VariantFile[], category: string, path: string, mode: InheritMode): InheritRules {
  const under = files.filter((f) => inside(f.path, path))
  const ids = new Set(under.flatMap((f) => (f.modId ? [f.modId] : [])))
  const next: InheritRules = {
    ...rules,
    paths: (rules.paths ?? []).filter((p) => !inside(p.path, path)),
    mods: (rules.mods ?? []).filter((m) => !ids.has(m.modId)),
  }
  if (under.every((f) => modeOf(next, f, category) === mode)) return next
  const single = under.length === 1 && under[0].path === path ? under[0] : null
  // Мод пам'ятаємо за ID: після оновлення файл зветься інакше.
  if (single?.modId) next.mods!.push({ modId: single.modId, mode })
  else next.paths!.push({ path, mode })
  return next
}

export interface ModeNode {
  path: string
  name: string
  dir: boolean
  size: number
  /** null — усередині різне. */
  mode: InheritMode | null
  children: ModeNode[]
  /** Для модів: дані з самого jar. */
  mod?: { title: string; version: string; icon: boolean }
}

/** Дерево категорії з режимом кожної теки й файлу. */
export function modeTree(rules: InheritRules, files: VariantFile[], category: string, query = ''): ModeNode[] {
  const modes = new Map(files.map((f) => [f.path, modeOf(rules, f, category)]))
  const named = new Map(files.filter((f) => f.name).map((f) => [f.path, f]))
  const convert = (n: ExportTreeNodeData): ModeNode => {
    const children = n.children.map(convert)
    const dir = n.type === 'directory'
    const first = children[0]?.mode ?? null
    const f = named.get(n.path)
    return {
      mod: f && { title: f.name!, version: f.version ?? '', icon: !!f.hasIcon },
      path: n.path, name: n.path.slice(n.path.lastIndexOf('/') + 1), dir, size: n.size ?? 0, children,
      mode: dir ? (children.every((c) => c.mode === first) ? first : null) : modes.get(n.path) ?? 'off',
    }
  }
  const out = buildTree(files, category, query).map(convert)
  if (category === 'mods') out.sort((a, b) => Number(b.dir) - Number(a.dir) || (a.mod?.title ?? a.name).localeCompare(b.mod?.title ?? b.name))
  return out
}

export function defaultRules(): InheritRules {
  return {
    parent: '', storage: 'shared',
    categories: {
      mods: { mode: 'sync' }, shaderpacks: { mode: 'sync' }, resourcepacks: { mode: 'sync' },
      config: { mode: 'sync', edit: 'keep-mine' }, other: { mode: 'off' },
    },
    paths: [], mods: [],
    launch: { ram: false, java: false, jvmArgs: false, window: false, commands: false, account: false, autoJoin: false },
  }
}
