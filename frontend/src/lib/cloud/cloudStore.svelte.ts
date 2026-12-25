// Спільний стан хмари: акаунт Google, значки на плитках і те, яке вікно хмари відкрите.

import { App, on } from '../wails'
import { toast } from '../ui/toast.svelte'
import { t } from '../i18n.svelte'
import { formatBytes } from '../ui/format'
import { activityState, initActivity, type ActivityItem } from '../layout/activityStore.svelte'
import type { CloudBadge, CloudKind, CloudProgress, CloudPushDone, CloudStatusView } from '../types'

export interface CloudTarget {
  kind: CloudKind
  /** Збірка чи сервер цього ПК; порожньо — копія є лише в хмарі. */
  id: string
  name: string
  review?: boolean
  /** Копія, яку відкрито зі списку хмари. */
  item?: { account: string; cloudId: string }
}

export const cloud = $state<{
  status: CloudStatusView | null
  connecting: boolean
  badges: Record<string, CloudBadge>
  target: CloudTarget | null
  /** Прохання відкрити сторінку «Хмара». */
  library: boolean
  /** Прохання відкрити щойно створену з копії збірку чи сервер. */
  created: { kind: CloudKind; id: string } | null
  /** Що саме зараз береться з хмари: ID копії -> відсоток (−1 — ще невідомо). */
  installs: Record<string, number>
  /** Прибране з хмари: зникає зі списків одразу, не чекаючи відповіді Диска. */
  gone: string[]
}>({ status: null, connecting: false, badges: {}, target: null, library: false, created: null, installs: {}, gone: [] })

/** review — одразу показати, що зміниться, якщо забрати новішу копію. */
export const openCloud = (kind: CloudKind, id: string, name: string, review = false) => { cloud.target = { kind, id, name, review } }
/** Копія, якої немає на цьому ПК: історія та порівняння версій. */
export const openCloudItem = (account: string, i: { id: string; kind: string; name: string }) => {
  cloud.target = { kind: i.kind === 'server' ? 'server' : 'pack', id: '', name: i.name, item: { account, cloudId: i.id } }
}
export const openCloudLibrary = () => { cloud.library = true }

export async function refreshCloudStatus() {
  try { cloud.status = await App.CloudStatus() } catch { cloud.status = null }
}

export async function refreshCloudBadges() {
  try { cloud.badges = (await App.CloudBadges()) ?? {} } catch { cloud.badges = {} }
}

export const hasCloudAccount = () => (cloud.status?.accounts?.length ?? 0) > 0

/** Вхід у Google через браузер. Повертає true, якщо акаунт підключено. */
export async function connectGoogle(): Promise<boolean> {
  if (cloud.connecting) return false
  cloud.connecting = true
  try {
    const account = await App.CloudConnect()
    await refreshCloudStatus()
    toast(t('cloud.connected', { email: account.email }), 'success')
    return true
  } catch (e: any) {
    const message = String(e?.message ?? e)
    if (!/canceled|cancelled|скасовано/i.test(message)) toast(message, 'error', 6000)
    return false
  } finally {
    cloud.connecting = false
  }
}

export function cancelConnect() { void App.CloudCancelConnect() }

/** Синхронізація, яка саме зараз тримає збірку чи сервер: запускати не можна. */
export function cloudJob(id: string): ActivityItem | undefined {
  return activityState.items.find((a) => a.target === id && a.kind.startsWith('cloud-') && (a.state === 'running' || a.state === 'waiting'))
}

export const cloudJobIcon = (job: ActivityItem) => (job.kind === 'cloud-down' ? 'ti-cloud-download' : 'ti-cloud-upload')

export function cloudJobText(job: ActivityItem): string {
  if (job.state === 'waiting') return t('cloud.job.waiting')
  const label = t(job.kind === 'cloud-down' ? 'cloud.job.down' : 'cloud.job.up')
  return job.percent >= 0 ? `${label} ${job.percent}%` : label
}

/** Скасувати за ID завдання: «cloud:pack/назва». */
export function cancelCloudJob(job: ActivityItem) {
  const key = job.id.slice('cloud:'.length)
  const slash = key.indexOf('/')
  void App.CloudCancel(key.slice(0, slash) as CloudKind, key.slice(slash + 1))
}

/** Відправити зміни одним кліком. Ще не відправлена збірка відкриває вікно вибору. */
export async function syncCloud(kind: CloudKind, id: string, name: string) {
  if (cloudJob(id)) return
  if (!hasCloudAccount()) await refreshCloudStatus()
  if (!hasCloudAccount()) return openCloud(kind, id, name)
  try {
    if (!(await App.CloudSync(kind, id))) openCloud(kind, id, name)
  } catch (e: any) { toast(String(e?.message ?? e), 'error', 8000) }
}

/** Отримати з хмари у фоні; сторінку можна закрити. */
export async function applyCloud(target: CloudTarget, snapshot: string, restore: boolean, paths: string[], merge: string[]) {
  const { kind, id, name } = target
  try {
    const result = await App.CloudApply(kind, id, snapshot, restore, paths, merge)
    const undo = result.undoId
    toast(t(restore ? 'cloud.restored' : result.merge ? 'cloud.merged' : 'cloud.updated', { name }), 'success', undo ? 15000 : 4000, undo ? {
      label: t('wb.undo'),
      onClick: () => {
        App.CloudUndo(kind, id, undo)
          .then(() => toast(t('wb.undone'), 'success'))
          .catch((e) => toast(String(e?.message ?? e), 'error', 8000))
      },
    } : undefined)
  } catch (e: any) {
    const message = String(e?.message ?? e)
    if (!/canceled|cancelled|скасовано/i.test(message)) toast(message, 'error', 8000)
  }
}

/**
 * Створити збірку чи сервер із копії. alone — окрема повна збірка з варіанта, без прив'язки до хмари. Триває у фоні: сторінку можна закрити.
 * stay — чи лишається гравець на місці; тоді нове відкриває кнопка в повідомленні.
 */
export async function installCloud(account: string, item: { id: string; kind: string; name: string }, snapshot = '', stay: () => boolean = () => true, alone = false): Promise<void> {
  if (item.id in cloud.installs) return
  cloud.installs[item.id] = -1
  const kind: CloudKind = item.kind === 'server' ? 'server' : 'pack'
  try {
    const id = alone ? await App.CloudExtract(account, item.id) : await App.CloudInstall(account, item.id, snapshot)
    const open = () => { cloud.created = { kind, id } }
    const text = t(kind === 'server' ? 'cloud.installedServer' : 'cloud.installedPack', { name: item.name })
    if (stay()) toast(text, 'success', 10000, { label: t('multi.open'), onClick: open })
    else { toast(text, 'success', 6000); open() }
  } catch (e: any) {
    const message = String(e?.message ?? e)
    if (!/canceled|cancelled|скасовано/i.test(message)) toast(message, 'error', 10000)
  } finally { delete cloud.installs[item.id] }
}

// Один підсумок на всю чергу; про те, що потребує рішення, — окремо.
let sent: string[] = []
let sentBytes = 0
let same = 0
function onPushDone(d: CloudPushDone) {
  if (d.status === 'sent') { sent.push(d.name); sentBytes += d.newBytes }
  else if (d.status === 'same') same++
  else if (d.status === 'error') toast(t('cloud.failed', { name: d.name, error: d.error ?? '' }), 'error', 10000)
  else if (d.status === 'newer') {
    toast(t('cloud.newerToast', { name: d.name, device: d.deviceName || t('cloud.otherDevice') }), 'warn', 15000, {
      label: t('cloud.review'), onClick: () => openCloud(d.kind, d.id, d.name, true),
    })
  }
  if (d.left > 0) return
  if (sent.length) toast(t(sentBytes > 0 ? 'cloud.sent' : 'cloud.sentSame', { name: sent.join(', '), size: formatBytes(sentBytes) }), 'success', 6000)
  else if (same) toast(t('cloud.allSame'), 'success')
  sent = []
  sentBytes = same = 0
}

/** Підписки, що живуть весь час роботи застосунку. */
export function watchCloud(): () => void {
  initActivity()
  void refreshCloudStatus()
  void refreshCloudBadges()
  const offPush = on('cloud:push-done', onPushDone)
  const offChanged = on('cloud:changed', () => void refreshCloudBadges())
  const offWorld = on('cloud:world-failed', (e: { world: string; error: string }) => {
    toast(t('cloud.worldFailed', { world: e.world, error: e.error }), 'warn', 7000)
  })
  const offBackup = on('world:backup-failed', (e: { world: string; error: string }) => {
    toast(t('wb.failed', { world: e.world, error: e.error }), 'warn', 7000)
  })
  const offLost = on('cloud:files-lost', (e: { name: string; files: string[] }) => {
    const shown = e.files.slice(0, 5).join(', ') + (e.files.length > 5 ? ` +${e.files.length - 5}` : '')
    toast(t('cloud.filesLost', { name: e.name, files: shown }), 'warn', 20000)
  })
  const offInstall = on('cloud:progress', (p: CloudProgress) => {
    if (p.kind === 'install' && p.id in cloud.installs && p.total > 0) cloud.installs[p.id] = Math.min(100, Math.round((p.done / p.total) * 100))
  })
  return () => { offLost(); offInstall(); offChanged(); offWorld(); offBackup(); offPush() }
}
