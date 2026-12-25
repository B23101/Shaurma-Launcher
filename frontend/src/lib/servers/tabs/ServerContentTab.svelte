<script lang="ts">
  import { App } from '../../wails'
  import PackModsSection from '../../packs/PackModsSection.svelte'
  import { serverModTarget, type ServerContentKind } from '../../packs/modTarget'
  import { serverVisual } from '../serverTargets'
  import type { ServerView } from '../../types'

  let {
    srv,
    kind = 'mods',
    running = false,
    onSearchOnline = null,
    onOpenModPage = null,
  }: {
    srv: ServerView
    kind?: ServerContentKind
    running?: boolean
    onSearchOnline?: ((serverId: string, kind: ServerContentKind, text?: string) => void) | null
    onOpenModPage?: ((source: string, projectId: string) => void) | null
  } = $props()

  const serverId = $derived(srv.id)
  let loader = $state<string | null>(null)
  $effect(() => {
    const id = serverId
    const k = kind
    loader = null
    App.ServerBrowserContext(id)
      .then(ctx => { if (id === serverId && k === kind) loader = (k === 'plugins' ? ctx?.pluginLoader : ctx?.modLoader) || '' })
      .catch(() => { if (id === serverId && k === kind) loader = '' })
  })

  const visual = $derived(serverVisual(srv))
</script>

{#key `${serverId}:${kind}`}
  {#if loader !== null}
  <PackModsSection
    packId={serverModTarget(serverId, kind)}
    packName={srv.name}
    mcVersion={srv.mcVersion}
    {loader}
    iconUrl={visual.src ?? ''}
    icon={visual.ti}
    color={visual.color}
    {running}
    onSearchMods={onSearchOnline ? (text?: string) => onSearchOnline?.(serverId, kind, text) : null}
    {onOpenModPage}
  />
  {/if}
{/key}
