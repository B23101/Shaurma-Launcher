import { App, on } from '../wails'
import type { ServerRoster } from '../types'

// Склад гравців сервера (онлайн/оператори/бани) з коротким кешем — для панелі «Гравці» і підказок у консолі.
const cache = new Map<string, { at: number; p: Promise<ServerRoster> }>()
const TTL = 4000

export function loadRoster(serverId: string, force = false): Promise<ServerRoster> {
  const hit = cache.get(serverId)
  if (!force && hit && Date.now() - hit.at < TTL) return hit.p
  const p = App.GetServerRoster(serverId).then((r) => r ?? { players: [], running: false })
    .catch(() => ({ players: [], running: false } as ServerRoster))
  cache.set(serverId, { at: Date.now(), p })
  return p
}

function drop(e: any) { if (e?.serverId) cache.delete(e.serverId) }
on('server:player', drop)
on('server:roster', drop)

// Команди консолі, для яких підказуємо гравців, і хто підходить.
export const rosterCommands: Record<string, (p: { online: boolean; op: boolean; banned: boolean }) => boolean> = {
  op: (p) => !p.op && !p.banned,
  deop: (p) => p.op,
  ban: (p) => !p.banned,
  pardon: (p) => p.banned,
  kick: (p) => p.online,
  tp: (p) => p.online,
  msg: (p) => p.online,
  tell: (p) => p.online,
  gamemode: (p) => p.online,
  give: (p) => p.online,
  kill: (p) => p.online,
  'whitelist add': (p) => !p.banned,
  'whitelist remove': () => true,
}
