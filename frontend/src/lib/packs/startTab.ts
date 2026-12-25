// Розділ, з яким має відкритися сторінка збірки: під час зміни варіанта гравець лишається там, де був.
let next: { id: string; tab: string } | null = null

export function setStartTab(id: string, tab: string) { next = { id, tab } }

/** Розділ для цієї збірки; діє один раз. */
export function takeStartTab(id: string): string {
  const tab = next?.id === id ? next.tab : ''
  next = null
  return tab
}
