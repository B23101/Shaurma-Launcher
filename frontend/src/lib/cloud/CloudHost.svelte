<script lang="ts">
  // Підписки хмари живуть увесь час роботи застосунку, а не лише поки відкрита її сторінка.
  import { onMount } from 'svelte'
  import { watchCloud } from './cloudStore.svelte'

  onMount(() => watchCloud())
</script>
