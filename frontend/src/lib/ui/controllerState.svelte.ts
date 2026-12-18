// Спільний стан керування геймпадом: його читають підказки, довідка, екранна клавіатура та режим для контролера.

export type PadKind = 'xbox' | 'ps' | 'switch' | 'generic'
export type PadCtx = 'default' | 'range' | 'text' | 'select'

export const pad = $state({
  connected: false,
  // true, поки гравець керує саме геймпадом (мишу/клавіатуру не чіпав).
  active: false,
  kind: 'xbox' as PadKind,
  ctx: 'default' as PadCtx,
  modal: false,
  hasTabs: false,
  canMenu: false,
  helpOpen: false,
  oskTarget: null as HTMLInputElement | HTMLTextAreaElement | null,
  // Повноекранний режим для контролера («Big Picture»).
  bigPicture: false,
  // Підпис для X, якщо на елементі є своя дія (інакше «Дії» / меню).
  xLabel: '',
  // Анімація входу/виходу з режиму: 'enter' | 'exit' | ''.
  transition: '' as '' | 'enter' | 'exit',
  // Анімація повноекранного запуску збірки.
  launchFx: null as null | { id: string; name: string; color: string; iconSrc: string; icon: string; rect: { x: number; y: number; w: number; h: number } },
})

const BP_KEY = 'shaurma.controllerUi'

export function loadBigPicturePref(): boolean {
  try { return localStorage.getItem(BP_KEY) === 'on' } catch { return false }
}

export function saveBigPicturePref(on: boolean) {
  try { localStorage.setItem(BP_KEY, on ? 'on' : 'off') } catch { }
}

// Чи питали вже про режим для контролера (одноразова пропозиція при першому геймпаді).
const OFFER_KEY = 'shaurma.controllerUiOffered'
export function bigPictureOffered(): boolean {
  try { return localStorage.getItem(OFFER_KEY) === '1' } catch { return true }
}
export function markBigPictureOffered() {
  try { localStorage.setItem(OFFER_KEY, '1') } catch { }
}

export function detectKind(id: string): PadKind {
  const s = id.toLowerCase()
  if (/054c|dualshock|dualsense|playstation|wireless controller/.test(s)) return 'ps'
  if (/057e|nintendo|switch|joy-con/.test(s)) return 'switch'
  if (/xbox|xinput|045e|microsoft/.test(s)) return 'xbox'
  return 'generic'
}
