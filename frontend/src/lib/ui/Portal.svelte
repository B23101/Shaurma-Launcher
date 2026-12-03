<script lang="ts">

  let { children, target = 'body' } = $props<{
    children: import('svelte').Snippet
    target?: string | HTMLElement
  }>()

  let host: HTMLElement | null = null

  function resolveTarget(): HTMLElement {
    if (typeof target !== 'string') return target
    return (document.querySelector(target) as HTMLElement) ?? document.body
  }

  function mount(node: HTMLElement) {
    host = node
    resolveTarget().appendChild(node)
    return {
      destroy() {
        node.remove()
      }
    }
  }
</script>

<div use:mount style="display:contents">
  {@render children()}
</div>
