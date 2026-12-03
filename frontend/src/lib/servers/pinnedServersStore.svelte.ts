// Закріплені сервери на сторінці «Мої збірки»: список, пінг, порядок, відкріплення.
import { t } from '../i18n.svelte'
import { App } from '../wails'
import { toast } from '../ui/toast.svelte'
import { windowVisibility } from '../ui/visible.svelte'
import type { PinnedServerView, ServerPing } from '../types'

export const pinnedServers = $state({
  list: [] as PinnedServerView[],
  pings: {} as Record<string, ServerPing | null>,
  pinging: false,
})

// Закріплені сервери з усіх збірок (App.ListPinnedServers) для секції над картками на «Моїх збірках».
export async function loadPinnedServers() {
  try { pinnedServers.list = (await App.ListPinnedServers()) ?? [] } catch (e) { console.error(e) }
}

// Закріплені сервери: пінг / копіювання / відкріплення.
export async function pingAllPinned() {
  if (!windowVisibility.visible) return
  const addrs = pinnedServers.list.map(s => s.address)
  if (!addrs.length || pinnedServers.pinging) return
  pinnedServers.pinging = true
  for (const a of addrs) pinnedServers.pings = { ...pinnedServers.pings, [a]: null }
  try {
    const result = await App.PingServers(addrs)
    pinnedServers.pings = { ...pinnedServers.pings, ...result }
  } catch {
    const fb: Record<string, ServerPing> = {}
    for (const a of addrs) fb[a] = { online: false, error: t('pack.game.pingError') }
    pinnedServers.pings = { ...pinnedServers.pings, ...fb }
  }
  pinnedServers.pinging = false
}

export async function pingOnePinned(address: string) {
  if (!windowVisibility.visible) return
  pinnedServers.pings = { ...pinnedServers.pings, [address]: null }
  try { pinnedServers.pings = { ...pinnedServers.pings, [address]: await App.PingServer(address) } }
  catch { pinnedServers.pings = { ...pinnedServers.pings, [address]: { online: false, error: t('pack.game.pingError') } } }
}

// Переставляння закріплених серверів drag&drop (той самий підхід, що для збірок через packLayout): новий порядок ключів.
export async function reorderPinnedServers(keys: string[]) {
  const byKey = new Map(pinnedServers.list.map(s => [s.packId + '|' + s.address, s]))
  const next: PinnedServerView[] = []
  for (const k of keys) {
    const s = byKey.get(k)
    if (s) next.push(s)
  }
  for (const s of pinnedServers.list) {
    if (!keys.includes(s.packId + '|' + s.address)) next.push(s)
  }
  pinnedServers.list = next
  try {
    await App.SavePinnedServerOrder(keys)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
    await loadPinnedServers()
  }
}

export async function unpinPinnedServer(packId: string, address: string) {
  try {
    await App.TogglePinPackServer(packId, address)
    await loadPinnedServers()
    pinnedServers.pings = {}
  } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
}
