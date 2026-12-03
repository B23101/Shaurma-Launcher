// Тека збірки, куди ставиться контент певного типу.
export function contentDirFor(type: string): string {
  switch (type) {
    case 'resourcepack': return 'resourcepacks'
    case 'shader': return 'shaderpacks'
    case 'datapack': return 'datapacks'
    default: return 'mods'
  }
}
