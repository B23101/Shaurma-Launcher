// Вкладка сервера, на яку треба повернутися зі сторінки мода.
let saved: { id: string; tab: string } | null = null

export function rememberTab(id: string, tab: string) { saved = { id, tab } }

export function takeTabReturn(id: string): string {
  const tab = saved?.id === id ? saved.tab : ''
  if (tab) saved = null
  return tab
}
