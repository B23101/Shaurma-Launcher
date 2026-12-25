<script lang="ts">
  import ServerWorldsTab from './ServerWorldsTab.svelte'

  let { serverId = '', owner = '', running = false }: { serverId?: string; owner?: string; running?: boolean } = $props()
</script>

<ServerWorldsTab {serverId} {owner} {running} />
