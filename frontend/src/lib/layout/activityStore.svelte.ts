import { App, on } from '../wails'

export type ActivityState = 'running' | 'paused' | 'waiting' | 'error' | 'done'

export interface ActivityItem {
  id: string
  kind: string
  title: string
  detail?: string
  percent: number
  state: ActivityState
  target?: string
  startedAt: number
  updatedAt: number
}

export const activityState = $state<{ items: ActivityItem[] }>({ items: [] })

let started = false
export function initActivity(): void {
  if (started) return
  started = true
  let timer: ReturnType<typeof setTimeout> | undefined
  const show = (list: ActivityItem[] | null) => {
    activityState.items = list ?? []
    clearTimeout(timer)
    // Поки щось триває, список звіряється й без подій: операція не зависне на екрані після завершення.
    if (activityState.items.length) timer = setTimeout(reload, 5000)
  }
  const reload = () => { App.ListActivities().then(show).catch(() => {}) }
  on('activity:changed', show)
  reload()
}

const ICONS: Record<string, string> = {
  'download': 'ti-download',
  'share-in': 'ti-download',
  'share-out': 'ti-upload',
  'server-install': 'ti-server-bolt',
  'server-backup': 'ti-archive',
  'launch': 'ti-coffee',
  'pack-install': 'ti-package',
  'mods-migrate': 'ti-arrows-exchange',
  'migrate': 'ti-transfer-in',
  'data-migration': 'ti-folder-symlink',
  'duplicate': 'ti-copy',
  'variant': 'ti-versions',
  'export': 'ti-file-export',
  'repair': 'ti-first-aid-kit',
  'mod-sources': 'ti-folder-cog',
  'bundle-export': 'ti-file-export',
  'cloud-up': 'ti-cloud-upload',
  'cloud-down': 'ti-cloud-download',
}
export const activityIcon = (kind: string) => ICONS[kind] ?? 'ti-loader-2'
