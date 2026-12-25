import type { ServerView } from '../types'
import { CORE_META, MOD_CORES, PLUGIN_CORES } from './constants'

// Мінімальний опис сервера для браузера.
export interface BrowserServer {
  id: string
  name: string
  mcVersion: string
  core: string
  coreLabel?: string
  launcherIconData?: string
  icon?: string
  iconData?: string
  color?: string
}

// Що саме шукаємо: вкладка браузера → тип контенту сервера.
export type ServerContentKind = 'mods' | 'plugins'

// Вкладка браузера → чи має вона серверний аналог.
export function kindForTab(tab: string): ServerContentKind | null {
  if (tab === 'mod') return 'mods'
  if (tab === 'plugin') return 'plugins'
  return null
}

const PLUGIN_LOADER_IDS = new Set(['paper', 'purpur', 'velocity', 'bukkit', 'spigot', 'folia', 'sponge', 'waterfall', 'bungeecord'])
const MOD_LOADER_IDS = new Set(['fabric', 'forge', 'neoforge', 'quilt', 'liteloader', 'rift'])

// Ефективна вкладка проєкту для серверів: 'plugin' | 'mod' | інше як є.
export function effectiveServerTab(projectType: string, loaders: string[] | undefined | null): string {
  if (projectType !== 'mod' && projectType !== 'plugin') return projectType
  const ls = (loaders ?? []).map(l => (l ?? '').toLowerCase())
  const hasPlugin = ls.some(l => PLUGIN_LOADER_IDS.has(l))
  const hasMod = ls.some(l => MOD_LOADER_IDS.has(l))
  if (hasPlugin && !hasMod) return 'plugin'
  if (hasMod && !hasPlugin) return 'mod'
  return projectType
}

// Чи підтримує ядро цей вид контенту.
export function coreSupports(core: string, kind: ServerContentKind): boolean {
  const c = (core ?? '').toLowerCase()
  return kind === 'mods' ? MOD_CORES.has(c) : PLUGIN_CORES.has(c)
}

// Лоадер для пошуку контенту цього виду на цьому ядрі (те саме, що робить бекенд у serverBrowserTarget).
export function loaderForServer(core: string, kind: ServerContentKind): string {
  const c = (core ?? '').toLowerCase()
  if (!coreSupports(c, kind)) return ''
  return c
}

// Purpur і Paper запускають плагіни Paper, Spigot і Bukkit (те саме правило — api.LoaderFamily на бекенді).
const LOADER_FAMILY: Record<string, string[]> = {
  purpur: ['purpur', 'paper', 'spigot', 'bukkit'],
  paper: ['paper', 'spigot', 'bukkit'],
}
export function loaderFamily(loader: string): string[] {
  const l = (loader ?? '').toLowerCase()
  return LOADER_FAMILY[l] ?? (l ? [l] : [])
}

// Проєкт може мати збірки і для модових ядер, і для плагінових (Simple Voice Chat): підходять обидва види серверів.
export function serversForProject(list: BrowserServer[], projectType: string, loaders: string[] | undefined | null): BrowserServer[] {
  const ls = (loaders ?? []).map(l => (l ?? '').toLowerCase())
  if (!kindForTab(projectType)) return []
  const mod = ls.some(l => MOD_LOADER_IDS.has(l))
  const plugin = ls.some(l => PLUGIN_LOADER_IDS.has(l))
  if (!mod || !plugin) return serversForTab(list, effectiveServerTab(projectType, loaders))
  return list.filter(s => coreSupports(s.core, 'mods') || coreSupports(s.core, 'plugins'))
}

// Фільтр списку серверів для вкладки.
export function serversForTab(list: BrowserServer[], tab: string): BrowserServer[] {
  const kind = kindForTab(tab)
  if (!kind) return []
  return list.filter(s => coreSupports(s.core, kind))
}

// Той самий принцип пріоритету, що у збірки (PackPicker: PNG → пресет → дефолт), плюс два серверні fallback'и.
export type ServerVisualInput = Pick<BrowserServer, 'core' | 'color'> &
  Partial<Pick<BrowserServer, 'launcherIconData' | 'icon' | 'iconData'>>

export function serverVisual(s: ServerVisualInput): { src?: string; ti: string; color: string } {
  const meta = CORE_META[(s.core ?? '').toLowerCase()]
  const color = s.color || meta?.color || 'var(--orange)'
  if (s.launcherIconData) return { src: s.launcherIconData, ti: '', color }
  if (s.icon) return { src: undefined, ti: s.icon, color }
  if (s.iconData) return { src: s.iconData, ti: '', color }
  if (meta?.icon) return { src: meta.icon, ti: meta.ti, color }
  return { src: undefined, ti: 'ti-server-2', color }
}

// Підпис ядра для відображення («Fabric», «Paper»…).
export function coreName(s: Pick<BrowserServer, 'core' | 'coreLabel'>): string {
  return s.coreLabel || CORE_META[(s.core ?? '').toLowerCase()]?.label || s.core
}

// Конвертація ServerView (бекенд) → BrowserServer (браузер).
export function toBrowserServer(s: ServerView | any): BrowserServer {
  return {
    id: s.id,
    name: s.name,
    mcVersion: s.mcVersion,
    core: s.core ?? '',
    coreLabel: s.coreLabel,
    launcherIconData: s.launcherIconData,
    icon: s.icon,
    iconData: s.iconData,
    color: s.color,
  }
}

