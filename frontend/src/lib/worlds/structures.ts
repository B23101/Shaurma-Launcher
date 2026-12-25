// Вигляд структур на карті: набір гри -> значок і колір. Назви — у мовних файлах (wm.st.<набір>).
export interface StructureLook { set: string; icon: string; color: string; rank: number }

const looks: StructureLook[] = [
  { set: 'villages', icon: 'ti-home', color: '#d97706', rank: 1 },
  { set: 'strongholds', icon: 'ti-eye', color: '#0f766e', rank: 1 },
  { set: 'ancient_cities', icon: 'ti-building-monument', color: '#155e75', rank: 1 },
  { set: 'woodland_mansions', icon: 'ti-building-castle', color: '#7c2d12', rank: 1 },
  { set: 'trial_chambers', icon: 'ti-key', color: '#b45309', rank: 2 },
  { set: 'ocean_monuments', icon: 'ti-building-lighthouse', color: '#0891b2', rank: 2 },
  { set: 'pillager_outposts', icon: 'ti-flag', color: '#4b5563', rank: 2 },
  { set: 'desert_pyramids', icon: 'ti-pyramid', color: '#ca8a04', rank: 2 },
  { set: 'jungle_temples', icon: 'ti-building-pavilion', color: '#3f6212', rank: 2 },
  { set: 'igloos', icon: 'ti-snowflake', color: '#0284c7', rank: 3 },
  { set: 'swamp_huts', icon: 'ti-cat', color: '#6b21a8', rank: 3 },
  { set: 'trail_ruins', icon: 'ti-shovel', color: '#92400e', rank: 3 },
  { set: 'abandoned_camp', icon: 'ti-tent', color: '#65a30d', rank: 3 },
  { set: 'nether_complexes', icon: 'ti-tower', color: '#991b1b', rank: 2 },
  { set: 'end_cities', icon: 'ti-building-skyscraper', color: '#a21caf', rank: 2 },
  { set: 'ruined_portals', icon: 'ti-door', color: '#7e22ce', rank: 4 },
  { set: 'shipwrecks', icon: 'ti-ship', color: '#1d4ed8', rank: 4 },
  { set: 'ocean_ruins', icon: 'ti-columns-3', color: '#0e7490', rank: 4 },
  { set: 'buried_treasures', icon: 'ti-map-pin', color: '#dc2626', rank: 4 },
  { set: 'mineshafts', icon: 'ti-pick', color: '#57534e', rank: 5 },
  { set: 'nether_fossils', icon: 'ti-bone', color: '#78716c', rank: 5 },
]
const bySet = new Map(looks.map((l) => [l.set, l]))
const other: StructureLook = { set: 'other', icon: 'ti-star', color: '#64748b', rank: 3 }

const rules: [RegExp, string][] = [
  [/village/, 'villages'], [/stronghold/, 'strongholds'], [/ancient_city/, 'ancient_cities'], [/mansion/, 'woodland_mansions'],
  [/trial_chambers/, 'trial_chambers'], [/monument/, 'ocean_monuments'], [/pillager_outpost/, 'pillager_outposts'], [/desert_pyramid/, 'desert_pyramids'],
  [/jungle_(pyramid|temple)/, 'jungle_temples'], [/igloo/, 'igloos'], [/swamp_hut/, 'swamp_huts'], [/trail_ruins/, 'trail_ruins'], [/abandoned_camp/, 'abandoned_camp'],
  [/(nether_)?fortress|bastion/, 'nether_complexes'], [/end_?city/, 'end_cities'], [/ruined_portal/, 'ruined_portals'], [/shipwreck/, 'shipwrecks'],
  [/ocean_ruin/, 'ocean_ruins'], [/buried_treasure/, 'buried_treasures'], [/mineshaft/, 'mineshafts'], [/nether_fossil/, 'nether_fossils'],
]

export function lookOfSet(set: string): StructureLook { return bySet.get(set) ?? { ...other, set } }

/** Значок справжньої структури за її ID; структури модів мають спільний значок. */
export function lookOfId(id: string): StructureLook {
  if (id.startsWith('minecraft:')) for (const [re, set] of rules) if (re.test(id)) return bySet.get(set)!
  return other
}

/** Рідкісне й цінне — увімкнено одразу; шахти й корабельні уламки закрили б карту. */
export const defaultSets = ['villages', 'strongholds', 'ancient_cities', 'woodland_mansions', 'trial_chambers', 'ocean_monuments', 'pillager_outposts', 'desert_pyramids', 'jungle_temples', 'nether_complexes', 'end_cities']
export const denseSets = ['mineshafts', 'buried_treasures', 'nether_fossils', 'ruined_portals', 'ocean_ruins', 'shipwrecks']
