<script lang="ts">
  import { t } from '../i18n.svelte'
  import type { BrowserProgress } from '../types'

  let { progress }: { progress?: BrowserProgress } = $props()

  const downloading = $derived(!!progress && (progress.total <= 0 || progress.downloaded < progress.total))
  const percent = $derived(downloading && progress && progress.total > 0 ? progress.percent : undefined)
  const label = $derived(t(downloading ? 'browser.loading' : 'browser.install.installing'))
</script>

<div class="install-progress">
  <div class="install-label">
    <span>{label}</span>
    {#if percent !== undefined}<span>{percent}%</span>{/if}
  </div>
  <div class="install-track" role="progressbar" aria-label={label} aria-valuenow={percent}>
    <div class="install-fill" class:indeterminate={percent === undefined} style:width={percent === undefined ? '35%' : `${percent}%`}></div>
  </div>
</div>

<style>
  .install-progress { display: grid; gap: 8px; padding: 14px 0; }
  .install-label { display: flex; justify-content: space-between; gap: 12px; color: var(--text); font-variant-numeric: tabular-nums; }
  .install-track { height: 6px; overflow: hidden; border-radius: 999px; background: var(--bg-input-hi); }
  .install-fill { height: 100%; border-radius: inherit; background: var(--tb-c, var(--orange)); }
  .indeterminate { animation: download-progress 1.2s ease-in-out infinite alternate; }
  @keyframes download-progress { to { transform: translateX(186%); } }
  @media (prefers-reduced-motion: reduce) { .indeterminate { animation: none; } }
</style>
