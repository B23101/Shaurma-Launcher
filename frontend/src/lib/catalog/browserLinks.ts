import type { BrowserEntry, BrowserProjectDetail } from '../types'

const modrinthTypes = new Set(['mod', 'modpack', 'resourcepack', 'shader', 'datapack', 'plugin', 'project'])
const curseforgeTypes: Record<string, string> = {
  'mc-mods': 'mod', modpacks: 'modpack', 'texture-packs': 'resourcepack',
  shaders: 'shader', 'data-packs': 'datapack', 'bukkit-plugins': 'plugin',
}

export function browserProjectLink(href: string) {
  const url = externalURL(href)
  if (!url || url.hash || [...url.searchParams.keys()].some(key => key !== 'ref' && !key.startsWith('utm_'))) return null
  let parts: string[]
  try {
    parts = url.pathname.split('/').filter(Boolean).map(decodeURIComponent)
  } catch {
    return null
  }
  const host = url.hostname.toLowerCase().replace(/^www\./, '')
  if (host === 'modrinth.com' && modrinthTypes.has(parts[0]) &&
      (parts.length === 2 || (parts.length === 4 && parts[2] === 'version')) &&
      /^[\w!@$().+,"'-]{1,64}$/.test(parts[1]) && (parts.length === 2 || /^[\w.+-]+$/.test(parts[3]))) {
    return { source: 'modrinth', id: parts[1], type: parts[0], versionId: parts[3] }
  }
  if (host === 'curseforge.com' && parts[0] === 'minecraft' && Object.hasOwn(curseforgeTypes, parts[1]) &&
      (parts.length === 3 || (parts.length === 5 && parts[3] === 'files' && /^\d+$/.test(parts[4]))) &&
      /^[\w-]+$/.test(parts[2])) {
    return { source: 'curseforge', id: parts[2], type: curseforgeTypes[parts[1]], versionId: parts[4] }
  }
  return null
}

export function externalURL(href: string): URL | null {
  try {
    const url = new URL(href)
    return (url.protocol === 'https:' || url.protocol === 'http:') && !url.username && !url.password ? url : null
  } catch {
    return null
  }
}

export function browserCatalogURL(entry: BrowserEntry): string {
  if (entry.source === 'modrinth' && modrinthTypes.has(entry.type)) {
    return 'https://modrinth.com/' + entry.type + '/' + encodeURIComponent(entry.projectId || entry.id)
  }
  if (entry.source === 'curseforge') {
    const category = Object.keys(curseforgeTypes).find(key => curseforgeTypes[key] === entry.type)
    if (category && entry.id && !/^\d+$/.test(entry.id)) return 'https://www.curseforge.com/minecraft/' + category + '/' + encodeURIComponent(entry.id)
  }
  return ''
}

export function browserVersionURL(project: BrowserProjectDetail, versionId: string): string {
  const url = externalURL(project.projectUrl)
  if (!url) return ''
  url.search = ''
  url.hash = ''
  url.pathname = url.pathname.replace(/\/$/, '') +
    (project.source === 'curseforge' ? '/files/' : '/version/') + encodeURIComponent(versionId)
  return url.href
}

export function browserReportURL(source: string, projectId: string, projectUrl: string, versionId?: string): string {
  if (source === 'modrinth' && projectId) {
    return 'https://modrinth.com/report?' + new URLSearchParams({
      item: versionId ? 'version' : 'project', itemID: versionId || projectId,
    })
  }
  if (source === 'curseforge') {
    return versionId ? 'https://support.curseforge.com/support/tickets/new' : projectUrl
  }
  return ''
}
