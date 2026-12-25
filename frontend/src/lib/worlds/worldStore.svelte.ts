// Яка сторінка світу відкрита. Відкривається з вкладки «Світи», а повертається туди ж.
import type { CloudKind } from '../types'

export type WorldTab = 'map' | 'blocks' | 'settings' | 'data' | 'history'

export interface WorldRoute {
  kind: CloudKind
  id: string
  owner: string
  world: string
  title: string
  icon?: string
  tab: WorldTab
}

export const worldNav = $state<{
  route: WorldRoute | null
  /** Збірка чи сервер, у якому після повернення відкривається вкладка «Світи». */
  returnTo: string
  /** Блок, який треба показати на карті. */
  highlight: string
  /** Світ, який треба показати й підсвітити у «Світах» збірки чи сервера id. */
  focus: { id: string; world: string } | null
}>({ route: null, returnTo: '', highlight: '', focus: null })

export function openWorld(route: WorldRoute) {
  worldNav.highlight = ''
  worldNav.route = route
}

/** Вкладка «Світи», якщо на неї щойно повернулися зі сторінки світу. */
export function takeWorldReturn(id: string): boolean {
  if (worldNav.returnTo !== id) return false
  worldNav.returnTo = ''
  return true
}

export const errText = (e: any) => String(e?.message ?? e)
