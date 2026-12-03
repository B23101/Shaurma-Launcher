
import ukDict from './langs/uk.json'
import enDict from './langs/en.json'
import { tp } from './settings/nav'

export type Lang = string

export const baseLanguage: Lang = 'en'

export const defaultLanguage: Lang = 'uk'

export const languages: Lang[] = ['uk', 'en']

export const languageNames: Record<string, string> = {
  uk: 'Українська',
  en: 'English'
}

const builtinDictionaries: Record<string, Record<string, string>> = {
  uk: ukDict,
  en: enDict
}


export interface CustomLanguage {
  code: string
  name: string
  dict: Record<string, string>
}

const CUSTOM_LANGS_KEY = 'shaurma-custom-langs'

function loadCustomLanguages(): Record<string, CustomLanguage> {
  try {
    const raw = localStorage.getItem(CUSTOM_LANGS_KEY)
    if (!raw) return {}
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') return parsed
  } catch { }
  return {}
}

function saveCustomLanguages(langs: Record<string, CustomLanguage>) {
  try {
    localStorage.setItem(CUSTOM_LANGS_KEY, JSON.stringify(langs))
  } catch { }
}

let customLanguages = $state<Record<string, CustomLanguage>>(loadCustomLanguages())

// Усі імпортовані мови (код → {code, name, dict}).
export function getCustomLanguages(): Record<string, CustomLanguage> {
  return customLanguages
}

// Список кодів усіх доступних мов: вбудовані + імпортовані.
export function getAllLanguageCodes(): string[] {
  return [...languages, ...Object.keys(customLanguages)]
}

// Людська назва мови за кодом (вбудована або імпортована).
export function languageNameFor(code: string): string {
  if (code in languageNames) return languageNames[code]
  const cl = customLanguages[code]
  return cl ? cl.name : code
}

// Зареєструвати імпортовану мову.
export function registerCustomLanguage(name: string, dict: unknown): string {
  if (!dict || typeof dict !== 'object' || Array.isArray(dict)) return ''
  const d = dict as Record<string, unknown>
  const clean: Record<string, string> = {}
  for (const [k, v] of Object.entries(d)) {
    if (typeof v === 'string') clean[k] = v
  }
  if (Object.keys(clean).length < 5) return ''

  const base = 'custom-' + (name || 'lang').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'custom-lang'
  let code = base
  let i = 2
  while (code in builtinDictionaries || code in customLanguages) {
    code = base + '-' + i++
  }

  customLanguages = { ...customLanguages, [code]: { code, name: name || code, dict: clean } }
  saveCustomLanguages(customLanguages)
  return code
}

// Шаблон файлу мови для редагування: усі ключі базової (англійської) мови, а значення — з обраної мови (де переклад є), решта — англійською.
export function languageTemplateJson(code: string): string {
  const base = builtinDictionaries[baseLanguage]
  const own = builtinDictionaries[code] ?? customLanguages[code]?.dict ?? {}
  const out: Record<string, string> = {}
  for (const k of Object.keys(base)) out[k] = typeof own[k] === 'string' ? own[k] : base[k]
  return JSON.stringify(out, null, 2)
}

// Видалити імпортовану мову за кодом.
export function removeCustomLanguage(code: string) {
  if (!(code in customLanguages)) return
  const next = { ...customLanguages }
  delete next[code]
  customLanguages = next
  saveCustomLanguages(customLanguages)
  if (currentLang === code) setLanguage(defaultLanguage)
}

let currentLang = $state<Lang>(defaultLanguage)

// Викликати при завантаженні налаштувань: setLanguage(settings.language).
export function setLanguage(lang: string) {
  if (lang === 'auto') {
    const nav = (navigator.language || '').toLowerCase()
    lang = nav.startsWith('uk') ? 'uk' : 'en'
  }
  currentLang = lang
  for (const fn of langHooks.values()) {
    try { fn() } catch { }
  }
}

const langHooks = new Map<string, () => void>()
export function onLanguageChange(id: string, fn: () => void) {
  langHooks.set(id, fn)
}

export const P2P_REJECT_KEYS = [
  'hostOffline', 'hostOfflineAnon', 'notAllowed', 'onlyFriends', 'onlyList', 'onlyAccounts',
  'accountRequired', 'tunnelDisabled', 'rateLimited', 'lobbyUnreachable', 'networkDown', 'noSlot',
  'hostNoResponse', 'gameNotRunning', 'ticketRejected', 'checkUnavailable', 'badAddress', 'internal',
  'p2pDisabled', 'gateDenied',
] as const

// Переклади повідомлень про відмову поточною мовою (для бекенду).
export function p2pRejectTexts(): Record<string, string> {
  const out: Record<string, string> = {}
  for (const k of P2P_REJECT_KEYS) out[k] = tp('p2p.rej.' + k)
  return out
}

// Поточна мова (read-only; змінюється лише через setLanguage).
export function getLanguage(): Lang {
  return currentLang
}

// Словник поточної мови: вбудований або імпортований (порожній, якщо нічого).
function dictFor(code: string): Record<string, string> {
  if (code in builtinDictionaries) return builtinDictionaries[code]
  const cl = customLanguages[code]
  if (cl) return cl.dict
  return {}
}

// Переклад за ключем.
export function t(key: string, params?: Record<string, string | number>): string {
  let s = dictFor(currentLang)[key]
  if (s === undefined) s = builtinDictionaries[baseLanguage][key]
  if (s === undefined) s = key
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      s = s.split(`{${k}}`).join(String(v))
    }
  }
  return s
}
