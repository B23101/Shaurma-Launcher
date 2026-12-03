<script lang="ts">
  import { App } from '../../wails'
  import FileBrowserPanel from '../../packs/FileBrowserPanel.svelte'
  import type { FileBrowserAPI } from '../../packs/FileBrowserPanel.svelte'

  let {
    serverId = '',
    serverName = '',
    running = false,
  }: {
    serverId?: string
    serverName?: string
    running?: boolean
  } = $props()

  const api: FileBrowserAPI = {
    list: (rootId, relPath) => App.ListServerFiles(rootId, relPath),
    readText: (rootId, relPath) => App.ReadServerTextFile(rootId, relPath),
    writeText: (rootId, relPath, content) => App.WriteServerTextFile(rootId, relPath, content),
    rename: (rootId, relPath, newName) => App.RenameServerEntry(rootId, relPath, newName),
    createFolder: (rootId, relPath, name) => App.CreateServerFolder(rootId, relPath, name),
    createFile: (rootId, relPath, name) => App.CreateServerFile(rootId, relPath, name),
    delete: (rootId, relPath) => App.DeleteServerEntry(rootId, relPath),
    reveal: (rootId, relPath) => App.RevealServerFile(rootId, relPath),
    getAsset: (rootId, relPath) => App.GetServerFileAsset(rootId, relPath),
  }
</script>

<FileBrowserPanel rootId={serverId} rootName={serverName} {api} serverRunning={running} />
