// Лаунчер НЕ використовує нативні alert/confirm/prompt — все через інтерфейс: тости (повідомлення) та модалка підтвердження.

export type ToastKind = 'success' | 'error' | 'info' | 'warn'

export interface ToastItem {
  id: number
  kind: ToastKind
  message: string
  action?: { label: string; onClick: () => void }
  avatar?: string
}

export const toasts = $state<ToastItem[]>([])
let nextId = 1

export const toastAnchor = $state<{ pos: 'bottom' | 'top' }>({ pos: 'bottom' })

// Перемкнути позицію тостів.
export function setToastAnchor(v: 'bottom' | 'top') {
  toastAnchor.pos = v
}

// Показати toast-повідомлення.
export function toast(message: string, kind: ToastKind = 'info', duration = 3500, action?: { label: string; onClick: () => void }): number {
  const id = nextId++
  toasts.push({ id, kind, message, action })
  if (duration > 0) {
    setTimeout(() => dismissToast(id), duration)
  }
  return id
}

// Підставити аватар (data URL голови гравця), коли він завантажиться; тост уже на екрані.
export function setToastAvatar(id: number, avatar: string) {
  const item = toasts.find((t) => t.id === id)
  if (item) item.avatar = avatar
}

export function dismissToast(id: number) {
  const i = toasts.findIndex((t) => t.id === id)
  if (i >= 0) toasts.splice(i, 1)
}

// Confirm modal.

export interface ConfirmState {
  open: boolean
  title: string
  message: string
  confirmLabel: string
  cancelLabel: string
  danger: boolean
  resolve?: (v: boolean | null) => void
}

export const confirmState = $state<ConfirmState>({
  open: false, title: '', message: '', confirmLabel: '', cancelLabel: '', danger: false
})

// Показати модалку підтвердження і повернути Promise<boolean>.
export function confirmDialog(
  title: string,
  message: string,
  opts: { confirmLabel?: string; cancelLabel?: string; danger?: boolean } = {}
): Promise<boolean> {
  return confirmChoice(title, message, opts).then((v) => v === true)
}

/** Як confirmDialog, але закриття вікна (×, Escape) — null, а не друга кнопка. */
export function confirmChoice(
  title: string,
  message: string,
  opts: { confirmLabel?: string; cancelLabel?: string; danger?: boolean } = {}
): Promise<boolean | null> {
  // Нове питання замінює попереднє: те отримує відповідь «закрито», інакше його чекали б вічно.
  confirmState.resolve?.(null)
  return new Promise((resolve) => {
    confirmState.open = true
    confirmState.title = title
    confirmState.message = message
    confirmState.confirmLabel = opts.confirmLabel ?? 'OK'
    confirmState.cancelLabel = opts.cancelLabel ?? 'Cancel'
    confirmState.danger = opts.danger ?? true
    confirmState.resolve = resolve
  })
}

export function confirmAnswer(v: boolean | null) {
  const r = confirmState.resolve
  confirmState.open = false
  confirmState.resolve = undefined
  r?.(v)
}
