import type { BackupInfo, CloudKind } from '../types'

export type { BackupInfo, CloudKind }

export interface WorldInfoDat {
  levelName?: string
  version?: string
  dataVersion?: number
  lastPlayed?: number
  gameType: number
  hardcore: boolean
  cheats: boolean
  difficulty?: string
  modded: boolean
  seed?: string
  generator?: string
  spawnX: number
  spawnZ: number
}

export interface MapRegion { x: number; z: number; bits: string; n: number; size: number; v: string }
export interface MapStructure { id: string; x: number; z: number; rough?: boolean }
export interface MapPlayer { name: string; uuid: string; file: string; dim: string; x: number; y: number; z: number }

export interface SeedState {
  supported: boolean
  newer: boolean
  generator?: string
  large: boolean
  changes: string[]
  structures: string[]
}

export interface WorldMapView {
  base: string
  info: WorldInfoDat
  dims: { id: string; regions: number }[]
  dim: string
  regions: MapRegion[]
  players: MapPlayer[]
  busy: boolean
  seed: SeedState
}

export interface ChunkInfo {
  x: number
  z: number
  exists: boolean
  broken: boolean
  status?: string
  full: boolean
  inhabited: number
  saved: number
  size: number
  blockEntities: number
  entities: number
  structures: MapStructure[]
  biome?: string
}

export type EditUnit = 'chunk' | 'region'
/** dim — вимір цілком: координати не потрібні. */
export type EditScope = EditUnit | 'dim'

export interface ChunkEdit {
  kind: CloudKind
  id: string
  world: string
  dim: string
  op: 'delete' | 'clear' | 'swap' | 'biome'
  biome?: string
  unit: EditScope
  items: [number, number][]
  to: [number, number]
  backup: boolean
}

export interface EditResult { undoId: string; chunks: number; blocks: number; files: number }

export interface UndoPoint {
  id: string
  at: string
  op: string
  args?: Record<string, string>
  chunks: number
  blocks: number
  played: boolean
}

export interface BlockInfo {
  id: string
  title: string
  mod?: string
  modId?: string
  state: 'ok' | 'unsure' | 'missing'
  color?: string
}
export interface WorldBlock extends BlockInfo { count: number; dims: Record<string, number> }
export interface WorldBlocksView { blocks: WorldBlock[]; total: number; chunks: number; broken: number; canReplace: boolean }
export interface FoundChunk { x: number; z: number; n: number }

export interface WorldField {
  key: string
  group: 'main' | 'rules' | 'spawn' | 'weather' | 'player' | 'place' | 'respawn'
  type: 'bool' | 'int' | 'float' | 'text' | 'enum'
  value: string
  options?: string[]
  min?: number
  max?: number
}

/** Місце: "0".."35" — інвентар, head/chest/legs/feet/offhand — одягнене, "e0".. — скриня Краю. */
export interface InventoryItem { slot: string; id: string; count: number; custom?: string; damage?: number; enchants?: Record<string, number>; inside?: number }
export interface WorldInventoryView {
  rev: string
  items: InventoryItem[]
  ender: number
  other: number
  about: Record<string, { title: string; mod?: string; missing?: boolean }>
  icons: Record<string, string>
  enchants: Record<string, string>
}

export interface DatFile { path: string; kind: 'level' | 'player' | 'data'; size: number }
export interface NbtNodeData { name: string; type: string; value?: string; count?: number; elem?: string }

export interface DeletedWorld { name: string; title?: string; icon?: string; count: number; sizeMB: number; last: string; copyId: string }

export interface WorldSource {
  kind: CloudKind
  id: string
  owner: string
  mc: string
  loader?: string
  world: string
  icon?: string
  info: WorldInfoDat
  busy: boolean
}

export interface WorldSide { name: string; mc: string; loader?: string }
export interface WorldCheck {
  from: WorldSide
  to: WorldSide
  version: '' | 'older' | 'newer' | 'unknown'
  loader: boolean
  missing: { id: string; name: string; blocks: boolean }[]
  extra: number
  shared: number
  name: string
}

export interface CloudItem {
  id: string
  kind: 'build' | 'server' | 'world'
  name: string
  meta?: Record<string, string>
  head: string
  at: string
  deviceName?: string
  size: number
  stored?: number
  localId?: string
  locals: number
  ownerId?: string
  /** ПК, який зараз відправляє копію. */
  busy?: string
}
export interface CloudOverview { account: string; limit: number; used: number; ours: number; items: CloudItem[] }

export interface WorldBiome { id: string; title: string; mod?: string }

export interface SeedQuery { seed: string; ver: number; large: boolean; dim: string; sets: string[]; x0: number; z0: number; x1: number; z1: number }
