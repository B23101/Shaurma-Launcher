import vanillaIcon from '../../assets/images/vanilla_icon.png'
import fabricIcon from '../../assets/images/fabric_icon.png'
import forgeIcon from '../../assets/images/forge_icon.png'
import neoforgeIcon from '../../assets/images/neoforge_icon.png'
import quiltIcon from '../../assets/images/quilt_icon.png'
import papermcIcon from '../../assets/images/papermc.svg'
import purpurIcon from '../../assets/images/purpur.png'
import velocityIcon from '../../assets/images/velocity.webp'

export type CoreMeta = { label: string; icon?: string; ti: string; color: string }

export const CORE_META: Record<string, CoreMeta> = {
  vanilla:  { label: 'Vanilla',  icon: vanillaIcon,  ti: '', color: '#8b8b8b' },
  paper:    { label: 'Paper',    icon: papermcIcon,  ti: '', color: '#10b981' },
  purpur:   { label: 'Purpur',   icon: purpurIcon,   ti: '', color: '#ef4444' },
  fabric:   { label: 'Fabric',   icon: fabricIcon,   ti: '', color: '#ff8a00' },
  forge:    { label: 'Forge',    icon: forgeIcon,    ti: '', color: '#d08b5b' },
  neoforge: { label: 'NeoForge', icon: neoforgeIcon, ti: '', color: '#ff6b35' },
  quilt:    { label: 'Quilt',    icon: quiltIcon,    ti: '', color: '#9d7cff' },
  velocity: { label: 'Velocity', icon: velocityIcon, ti: '', color: '#3b82f6' },
}

export const MOD_CORES = new Set(['fabric', 'forge', 'neoforge', 'quilt'])
export const PLUGIN_CORES = new Set(['paper', 'purpur', 'velocity'])

export const ONLINE_STATUSES = new Set(['running', 'starting', 'stopping'])

export const PROP_GROUP_ORDER = ['players', 'world', 'gameplay', 'status', 'network', 'performance', 'remote', 'management', 'resources', 'logging', 'other', 'legacy']
export const PROP_GROUP_ICON: Record<string, string> = {
  players: 'ti-users',
  world: 'ti-world',
  gameplay: 'ti-sword',
  status: 'ti-list-details',
  network: 'ti-network',
  performance: 'ti-gauge',
  remote: 'ti-terminal-2',
  management: 'ti-api',
  resources: 'ti-package',
  logging: 'ti-notes',
  other: 'ti-dots',
  legacy: 'ti-history',
}
export const PROP_UNGROUPED = 'other'
export const PROP_LEGACY = 'legacy'

export const PROP_HIDDEN = new Set<string>(['server-port'])

export const LEGACY_ENUM_NUMBERS: Record<string, string[]> = {
  gamemode: ['survival', 'creative', 'adventure', 'spectator'],
  difficulty: ['peaceful', 'easy', 'normal', 'hard'],
}

const VOICE_MOD_MARKERS = ['voicechat', 'simplevoicechat', 'plasmovoice', 'voice-chat', 'simvoicechat']
export function isVoiceMod(fileName: string): boolean {
  const n = fileName.toLowerCase()
  return VOICE_MOD_MARKERS.some(m => n.includes(m))
}
