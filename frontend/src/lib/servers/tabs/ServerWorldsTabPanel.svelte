<script lang="ts">
  import ServerWorldsTab from './ServerWorldsTab.svelte'

  let { serverId = '', running = false }: { serverId?: string; running?: boolean } = $props()
</script>

<ServerWorldsTab {serverId} {running} />
