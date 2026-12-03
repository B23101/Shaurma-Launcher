import type { BuildView, PackFolder } from '../types'

// deriveServerFolders — будує «серверні» PackFolder з folderId/folderName/ folderColor/folderOrder/folderPosition, які Pack Manager.
export function deriveServerFolders(builds: BuildView[]): PackFolder[] {
  const groups = new Map<string, BuildView[]>()
  for (const bv of builds) {
    const fid = bv.build.folderId
    if (!fid) continue
    const arr = groups.get(fid)
    if (arr) arr.push(bv)
    else groups.set(fid, [bv])
  }

  const folders: { folder: PackFolder; position: number }[] = []
  for (const [fid, members] of groups) {
    members.sort((a, b) => {
      const ao = a.build.folderOrder ?? 0, bo = b.build.folderOrder ?? 0
      if (ao !== bo) return ao - bo
      return a.build.id.localeCompare(b.build.id)
    })
    const head = members[0]
    folders.push({
      folder: {
        id: fid,
        name: head.build.folderName || fid,
        color: head.build.folderColor,
        packIds: members.map((m) => m.build.id),
        serverManaged: true,
      },
      position: head.build.folderPosition ?? 0,
    })
  }
  folders.sort((a, b) => a.position - b.position)
  return folders.map((f) => f.folder)
}

// mergeFolders — об'єднує серверні папки (завжди свіжі з builds) з локальними user-created (packFolders у settings.json).
export function mergeFolders(local: PackFolder[], server: PackFolder[]): PackFolder[] {
  const serverIds = new Set(server.map((f) => f.id))
  const localOnly = local.filter((f) => !serverIds.has(f.id))
  return [...server, ...localOnly]
}

export interface PackLayoutLike {
  order: string[]
  pinned: string[]
}

// byId — карта id → BuildView.
function byIdMap(builds: BuildView[]): Map<string, BuildView> {
  return new Map(builds.map((bv) => [bv.build.id, bv]))
}

function folderPackSet(folders: PackFolder[]): Set<string> {
  return new Set(folders.flatMap((f) => f.packIds))
}

// orderMainBuildViews — порядок для головного списку (sidebar/сітка): збірки з папок не показуються (вони всередині папок).
export function orderMainBuildViews(
  builds: BuildView[],
  layout: PackLayoutLike,
  folders: PackFolder[]
): BuildView[] {
  const byId = byIdMap(builds)
  const pinnedSet = new Set(layout.pinned)
  const orderKnown = new Set(layout.order)
  const inFolder = folderPackSet(folders)

  const pinned = layout.pinned
    .map((id) => byId.get(id))
    .filter((b): b is BuildView => !!b && !inFolder.has(b.build.id))

  const ordered = layout.order
    .filter((id) => !pinnedSet.has(id) && !inFolder.has(id))
    .map((id) => byId.get(id))
    .filter((b): b is BuildView => !!b)

  const rest = builds.filter(
    (bv) => !orderKnown.has(bv.build.id) && !pinnedSet.has(bv.build.id) && !inFolder.has(bv.build.id)
  )

  return [...pinned, ...ordered, ...rest]
}

// orderFlatBuildViews — порядок для плоских списків (модалка копіювання сервера, глобальний пошук тощо): те саме, що й у sidebar.
export function orderFlatBuildViews(
  builds: BuildView[],
  layout: PackLayoutLike,
  folders: PackFolder[]
): BuildView[] {
  const byId = byIdMap(builds)
  const pinnedSet = new Set(layout.pinned)
  const orderKnown = new Set(layout.order)
  const inFolder = folderPackSet(folders)

  const pinned = layout.pinned
    .map((id) => byId.get(id))
    .filter((b): b is BuildView => !!b && !inFolder.has(b.build.id))

  const ordered = layout.order
    .filter((id) => !pinnedSet.has(id) && !inFolder.has(id))
    .map((id) => byId.get(id))
    .filter((b): b is BuildView => !!b)

  const folderPacks: BuildView[] = []
  for (const f of folders) {
    for (const pid of f.packIds) {
      const bv = byId.get(pid)
      if (bv) folderPacks.push(bv)
    }
  }

  const folderPackIds = new Set(folderPacks.map((b) => b.build.id))
  const rest = builds.filter(
    (bv) =>
      !orderKnown.has(bv.build.id) &&
      !pinnedSet.has(bv.build.id) &&
      !inFolder.has(bv.build.id) &&
      !folderPackIds.has(bv.build.id)
  )

  return [...pinned, ...ordered, ...folderPacks, ...rest]
}
