import { App, on } from '../../wails'
import type { ServerInstallProgress } from '../../types'

export function useServerConsole(getId: () => string) {
  const state = $state({
    status: 'stopped',
    statusLoaded: false,
    installProgress: null as ServerInstallProgress | null,
  })

  $effect(() => {
    const serverId = getId()
    if (!serverId) return

    state.status = 'stopped'
    state.statusLoaded = false
    state.installProgress = null

    const offStatus = on('server:status', (data: any) => {
      if (data.serverId !== serverId) return
      state.status = data.status || 'stopped'
      state.statusLoaded = true
      if (state.status !== 'installing') state.installProgress = null
    })
    const offProgress = on('server:install-progress', (data: any) => {
      if (data.serverId !== serverId) return
      state.installProgress = { stage: data.stage || 'core', percent: data.percent ?? -1, message: data.message || '' }
    })

    let active = true
    App.GetServerStatus(serverId).then((s: any) => {
      if (!active || state.statusLoaded) return
      state.status = s?.status || 'stopped'
      state.statusLoaded = true
    }).catch(() => { if (active) state.statusLoaded = true })

    return () => { active = false; offStatus?.(); offProgress?.() }
  })

  return state
}
