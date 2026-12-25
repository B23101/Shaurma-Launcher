<script lang="ts">
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import type { PackSandboxState } from '../types'

  // Позначка на банері: гра цієї збірки ізольована. running — гра зараз запущена.
  let { packId, running, onopen }: { packId: string; running: boolean; onopen: () => void } = $props()

  let info = $state.raw<PackSandboxState | null>(null)
  let seq = 0
  async function load(id: string) {
    const n = ++seq
    try { const s = await App.GetPackSandbox(id); if (n === seq) info = s } catch { if (n === seq) info = null }
  }
  $effect(() => { void running; void load(packId) })
  $effect(() => {
    const offs = [on('builds:changed', () => void load(packId)), on('sandbox:changed', () => void load(packId))]
    return () => offs.forEach((f) => f())
  })
  const active = $derived(running && !!info?.running)
</script>

{#if info?.on || active}
  <button type="button" class="ib-tag mv-banner-tag sandbox" class:active onclick={onopen}
          use:launcherTip={[t(active ? 'sandbox.tipRunning' : 'sandbox.tipOn'), info?.network ? '' : t('sandbox.noNetwork')].filter(Boolean).join(' ')}>
    <i class="ti ti-shield-lock"></i> {t(active ? 'sandbox.running' : 'sandbox.on')}
  </button>
{/if}

<style>
  .sandbox i { color: #60a5fa; }
  .sandbox.active { border-color: #60a5fa; }
</style>
