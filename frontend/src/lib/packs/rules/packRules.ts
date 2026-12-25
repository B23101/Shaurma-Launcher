// Правила налаштувань збірки (бекенд: internal/packrules). Значення режимів — ідентифікатори рушія, не перекладати.
export type RuleMode = 'force' | 'once' | 'default' | 'remove'

export interface ValueRule { file?: string; key: string; value?: string; mode: RuleMode; note?: string }
export interface FileRule { file: string; content: string; mode: RuleMode; note?: string }
export interface FolderRule { path: string; clean: 'keep' | 'mirror'; pattern?: string; note?: string }
export interface PackRules { values?: ValueRule[]; files?: FileRule[]; folders?: FolderRule[] }

export interface PackRulesView { rules: PackRules; options: string[]; configs: string[]; folders: string[] }

/** Правило, що діє при кожному запуску і яке гравець може вимкнути. */
export interface LockedRule { id: string; file: string; key?: string; value?: string; mode: RuleMode; off: boolean }

export const MODES: RuleMode[] = ['default', 'once', 'force', 'remove']
export const MODE_ICON: Record<RuleMode, string> = {
  default: 'ti-hand-click', once: 'ti-bolt', force: 'ti-lock', remove: 'ti-eraser',
}

export function countRules(r: PackRules | null | undefined): number {
  return (r?.values?.length ?? 0) + (r?.files?.length ?? 0) + (r?.folders?.length ?? 0)
}

// Відомі параметри options.txt: кнопки й списки замість сирого тексту.
export type OptKind = { type: 'select'; values: string[] } | { type: 'bool' } | { type: 'num'; min: number; max: number; step?: number } | { type: 'text' }

export const LANGS = ['uk_ua', 'en_us', 'pl_pl', 'de_de', 'ru_ru', 'es_es', 'fr_fr', 'pt_br', 'cs_cz', 'be_by']

export const KNOWN_OPTIONS: Record<string, OptKind> = {
  lang: { type: 'select', values: LANGS },
  guiScale: { type: 'num', min: 0, max: 6 },
  renderDistance: { type: 'num', min: 2, max: 32 },
  simulationDistance: { type: 'num', min: 5, max: 32 },
  maxFps: { type: 'num', min: 10, max: 260, step: 10 },
  fov: { type: 'num', min: -1, max: 1, step: 0.05 },
  gamma: { type: 'num', min: 0, max: 1, step: 0.05 },
  graphicsMode: { type: 'select', values: ['0', '1', '2'] },
  renderClouds: { type: 'select', values: ['"true"', '"fast"', '"false"'] },
  particles: { type: 'select', values: ['0', '1', '2'] },
  enableVsync: { type: 'bool' },
  fullscreen: { type: 'bool' },
  autoJump: { type: 'bool' },
  bobView: { type: 'bool' },
  entityShadows: { type: 'bool' },
  mouseSensitivity: { type: 'num', min: 0, max: 1, step: 0.05 },
  chatScale: { type: 'num', min: 0, max: 1, step: 0.05 },
  soundCategory_master: { type: 'num', min: 0, max: 1, step: 0.05 },
  soundCategory_music: { type: 'num', min: 0, max: 1, step: 0.05 },
  narrator: { type: 'select', values: ['0', '1', '2', '3'] },
  skipMultiplayerWarning: { type: 'bool' },
  onboardAccessibility: { type: 'bool' },
  tutorialStep: { type: 'select', values: ['none', 'movement', 'find_tree'] },
  resourcePacks: { type: 'text' },
}

export function kindOf(key: string): OptKind {
  if (KNOWN_OPTIONS[key]) return KNOWN_OPTIONS[key]
  if (key.startsWith('key_')) return { type: 'text' }
  if (key.startsWith('soundCategory_')) return { type: 'num', min: 0, max: 1, step: 0.05 }
  return { type: 'text' }
}
