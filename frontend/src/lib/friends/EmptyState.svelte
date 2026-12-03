<script lang="ts">
  import SharedEmptyState from '../ui/EmptyState.svelte'

  let { icon = 'ti-users', title = '', hint = '', compact = false, color = 'var(--orange)', children }: {
    icon?: string; title?: string; hint?: string; compact?: boolean; color?: string; children?: import('svelte').Snippet
  } = $props()
</script>

{#if compact}
  <SharedEmptyState {icon} {color} compact />
{:else}
  <SharedEmptyState {icon} {color} {title} {hint} actions={children} />
{/if}
