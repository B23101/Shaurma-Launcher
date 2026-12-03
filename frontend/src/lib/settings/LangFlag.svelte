<script lang="ts">
  let { code }: { code: string } = $props()
</script>

{#if code === 'uk'}
  <span class="lf" aria-hidden="true">
    <svg viewBox="0 0 60 40"><rect width="60" height="20" fill="#0057b7" /><rect y="20" width="60" height="20" fill="#ffd700" /></svg>
  </span>
{:else if code === 'en'}
  <span class="lf" aria-hidden="true">
    <svg viewBox="0 0 60 40" preserveAspectRatio="none">
      <rect width="60" height="40" fill="#012169" />
      <path d="M0 0L60 40M60 0L0 40" stroke="#fff" stroke-width="8" />
      <path d="M0 0L60 40M60 0L0 40" stroke="#c8102e" stroke-width="3" />
      <path d="M30 0V40M0 20H60" stroke="#fff" stroke-width="13" />
      <path d="M30 0V40M0 20H60" stroke="#c8102e" stroke-width="8" />
    </svg>
  </span>
{:else if code === 'auto'}
  <i class="ti ti-world lf-ic" aria-hidden="true"></i>
{:else}
  <i class="ti ti-language lf-ic" aria-hidden="true"></i>
{/if}

<style>
  .lf { display: inline-block; width: 20px; height: 14px; border-radius: 3px; overflow: hidden; flex: none; box-shadow: 0 0 0 1px rgba(127, 127, 127, .35); }
  .lf svg { display: block; width: 100%; height: 100%; }
  .lf-ic { font-size: 16px; flex: none; }
</style>
