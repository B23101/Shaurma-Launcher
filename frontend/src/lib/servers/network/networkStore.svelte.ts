import { App } from '../../wails'
import { toast } from '../../ui/toast.svelte'
import { serverVisual, toBrowserServer } from '../serverTargets'
import type { NetworkHost, NetworkIssue, NetworkMemberView, NetworkSettings, NetworkView, ServerView } from '../../types'

export type NetSection = 'servers' | 'routing' | 'players' | 'settings'

// Розділ живе поза сторінкою: пошук сервера відкриває потрібний, а повернення на вкладку не скидає вибір.
export const netUi = $state<{ section: NetSection }>({ section: 'servers' })

export interface NetNode { alias: string; name: string; member?: NetworkMemberView }

export class NetworkStore {
  view = $state<NetworkView | null>(null)
  busy = $state(false)
  power = $state(false)
  restarting = $state('')
  issues = $state<NetworkIssue[]>([])
  hidden = $state<NetworkIssue[]>([])
  repairing = $state(false)
  draft = $state<NetworkSettings | null>(null)
  dirty = $state(false)
  private servers = $state<Record<string, ServerView>>({})
  private diagSeq = 0

  constructor(readonly proxyId: string) {}

  members = $derived((this.view?.members ?? []).filter(m => m.inNetwork).sort((a, b) => a.order - b.order))
  candidates = $derived((this.view?.members ?? []).filter(m => !m.inNetwork && !m.otherNetwork))
  nodes = $derived<NetNode[]>([
    ...this.members.map(m => ({ alias: m.alias, name: m.name, member: m })),
    ...(this.view?.external ?? []).map(e => ({ alias: e.alias, name: e.alias })),
  ])
  runningCount = $derived(this.members.filter(m => m.status === 'running').length)

  node(alias: string): NetNode { return this.nodes.find(n => n.alias === alias) ?? { alias, name: alias } }

  visual(m?: { serverId: string; core: string }) {
    if (!m) return { src: undefined, ti: 'ti-world', color: 'var(--text-mute)' }
    const s = this.servers[m.serverId]
    return serverVisual(s ? toBrowserServer(s) : { core: m.core })
  }

  async load() {
    try {
      const v = await App.NetworkGetView(this.proxyId)
      this.view = v
      if (!this.dirty) this.draft = structuredClone(v.settings)
    } catch (e: any) { toast(String(e?.message ?? e), 'error') }
  }

  async loadServers() {
    try {
      const list = ((await App.ListServers()) ?? []) as ServerView[]
      this.servers = Object.fromEntries(list.map(s => [s.id, s]))
    } catch { }
  }

  async diagnose() {
    const seq = ++this.diagSeq
    try {
      const list = (await App.NetworkDiagnose(this.proxyId)) ?? []
      if (seq !== this.diagSeq) return
      const problems = list.filter(i => i.level === 'error' || i.level === 'warn')
      this.issues = problems.filter(i => !i.ignored)
      this.hidden = problems.filter(i => i.ignored)
    } catch { }
  }

  async ignore(key: string, on: boolean) {
    try { await App.NetworkIgnoreIssue(this.proxyId, key, on) } catch (e: any) { toast(String(e?.message ?? e), 'error') }
    await this.diagnose()
  }

  // Кожна зміна складу чи маршрутів зберігається одразу, а список перечитується навіть після помилки.
  async save(fn: () => Promise<unknown>): Promise<boolean> {
    if (this.busy) return false
    this.busy = true
    let ok = true
    try { await fn() } catch (e: any) { ok = false; toast(String(e?.message ?? e), 'error') }
    await this.load()
    this.busy = false
    void this.diagnose()
    return ok
  }

  saveMembers(list: NetworkMemberView[]) {
    return this.save(() => App.NetworkSave(this.proxyId, $state.snapshot(list) as NetworkMemberView[]))
  }

  patchMember(id: string, patch: Partial<NetworkMemberView>) {
    return this.saveMembers((this.view?.members ?? []).map(m => (m.serverId === id ? { ...m, ...patch } : m)))
  }

  moveMember(id: string, dir: -1 | 1) {
    const ids = this.members.map(m => m.serverId)
    const i = ids.indexOf(id)
    if (i < 0 || !ids[i + dir]) return
    ;[ids[i], ids[i + dir]] = [ids[i + dir], ids[i]]
    void this.saveMembers((this.view?.members ?? []).map(m => (m.inNetwork ? { ...m, order: ids.indexOf(m.serverId) + 1 } : m)))
  }

  saveRouting(patch: { try?: string[]; hosts?: NetworkHost[] }) {
    const v = this.view
    if (!v) return Promise.resolve(false)
    return this.save(() => App.NetworkSaveRouting(this.proxyId, $state.snapshot({ try: patch.try ?? v.try, hosts: patch.hosts ?? v.hosts })))
  }
}
