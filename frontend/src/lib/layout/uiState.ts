import { App } from '../wails'
import type { UIState as BackendUIState } from '../types'

export interface PackUI {
  tab: string
  scroll: number
  scrolls?: Record<string, number>
}

export interface UIState {
  page: string
  instanceTab: string
  settingsTab: string
  openPackId: string | null
  lastPacks: string[]
  pages: Record<string, number>
  packs: Record<string, PackUI>
}

const defaults: UIState = {
  page: 'instances',
  instanceTab: '',
  settingsTab: 'general',
  openPackId: null,
  lastPacks: [],
  pages: {},
  packs: {},
}

let state: UIState = { ...defaults }
let initialized = false
let initPromise: Promise<void> | null = null

function fromBackend(s: BackendUIState | null | undefined): UIState {
  if (!s) return { ...defaults }
  const packs: Record<string, PackUI> = {}
  if (s.packs) {
    for (const [id, p] of Object.entries(s.packs)) {
      packs[id] = { tab: p.tab ?? '', scroll: p.scroll ?? 0, scrolls: p.scrolls }
    }
  }
  return {
    page: s.page ?? defaults.page,
    instanceTab: s.instanceTab || defaults.instanceTab,
    settingsTab: s.settingsTab ?? defaults.settingsTab,
    openPackId: s.openPackId ?? null,
    lastPacks: Array.isArray(s.lastPacks) ? s.lastPacks : [],
    pages: s.pages ?? {},
    packs,
  }
}

function toBackend(s: UIState): BackendUIState {
  const packs: Record<string, { tab?: string; scroll?: number; scrolls?: Record<string, number> }> = {}
  for (const [id, p] of Object.entries(s.packs)) {
    packs[id] = { tab: p.tab, scroll: p.scroll, scrolls: p.scrolls }
  }
  return {
    page: s.page,
    instanceTab: s.instanceTab,
    settingsTab: s.settingsTab,
    openPackId: s.openPackId ?? undefined,
    lastPacks: s.lastPacks,
    pages: s.pages,
    packs,
  }
}

// Підвантажує реальний стан з диска.
export function initUIState(): Promise<void> {
  if (initPromise) return initPromise
  initPromise = App.GetUIState()
    .then((s) => { state = fromBackend(s); initialized = true })
    .catch((e) => { console.error('initUIState:', e); initialized = true })
  return initPromise
}

let saveTimer: ReturnType<typeof setTimeout> | undefined
function persist() {
  if (!initialized) return
  clearTimeout(saveTimer)
  saveTimer = setTimeout(() => {
    App.SaveUIState(toBackend(state)).catch((e) => console.error('SaveUIState:', e))
  }, 250)
}

// Форсує негайний запис (без дебаунсу) — викликати перед закриттям вікна/застосунку, де відкладений setTimeout може не встигнути.
export function flushUIState(): void {
  if (!initialized) return
  clearTimeout(saveTimer)
  App.SaveUIState(toBackend(state)).catch((e) => console.error('SaveUIState:', e))
}

export function getUIState(): UIState {
  return state
}

export function updateUIState(patch: Partial<UIState>): void {
  state = { ...state, ...patch }
  persist()
}

export function getPackUI(id: string): PackUI | undefined {
  return state.packs[id]
}

export function setPackUI(id: string, ui: PackUI): void {
  if (!id) return
  state = { ...state, packs: { ...state.packs, [id]: ui } }
  persist()
}

// Найновіші збірки попереду (для fallback при зниклій збірці).
export function pushPackHistory(id: string): void {
  if (!id) return
  const last = state.lastPacks.filter((p) => p !== id)
  state = { ...state, lastPacks: [id, ...last].slice(0, 20) }
  persist()
}

export function removePackState(id: string): void {
  const packs = { ...state.packs }
  const lastPacks = state.lastPacks.filter((p) => p !== id)
  if (packs[id] || lastPacks.length !== state.lastPacks.length) {
    delete packs[id]
    state = { ...state, packs, lastPacks }
    persist()
  }
}

// Знаходить збірку для відкриття при старті: збережену, інакше найновішу з історії, інакше null (список збірок).
export function resolveOpenPackId(validIds: Set<string>): string | null {
  if (state.openPackId && validIds.has(state.openPackId)) return state.openPackId
  for (const id of state.lastPacks) if (validIds.has(id)) return id
  return null
}

// Скрол контенту (`.content` — єдиний скролящий контейнер).

function contentEl(): HTMLElement | null {
  return document.querySelector('.content') as HTMLElement | null
}

export function readContentScroll(): number {
  return contentEl()?.scrollTop ?? 0
}

// Встановлює скрол з повторними спробами: контент вкладок вантажиться асинхронно (конфіг збірки, сервери), і scrollTop схлопується.
export function restoreContentScroll(top: number): void {
  const el = contentEl()
  if (!el) return
  if (top <= 0) {
    el.scrollTop = 0
    return
  }
  let tries = 0
  const attempt = () => {
    const c = contentEl()
    if (!c) return
    c.scrollTop = top
    if (++tries < 15 && Math.abs(c.scrollTop - top) > 4) {
      setTimeout(attempt, 120)
    }
  }
  requestAnimationFrame(attempt)
}

// Тримає позицію скролу користувача, коли над видимою областю з'являється/ зникає/змінює висоту блок (прогрес запуску, качка, міграція).
export function anchorScroll(node: HTMLElement) {
  let last = node.offsetHeight
  const ro = new ResizeObserver(() => {
    const h = node.offsetHeight
    const delta = h - last
    last = h
    if (!delta) return
    const c = contentEl()
    if (!c || c.scrollTop <= 0) return
    const above = node.getBoundingClientRect().top < c.getBoundingClientRect().top
    if (above) c.scrollTop += delta
  })
  ro.observe(node)
  return { destroy() { ro.disconnect() } }
}
