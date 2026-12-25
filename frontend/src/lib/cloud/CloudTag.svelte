<script lang="ts">
  import '../multi/multi.css'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatAgo, formatDateTime } from '../ui/format'
  import { cloud, openCloud } from './cloudStore.svelte'
  import type { CloudKind } from '../types'

  // Позначка на банері: чи є в хмарі й коли була остання синхронізація.
  let { kind, id, name }: { kind: CloudKind; id: string; name: string } = $props()

  const b = $derived(cloud.badges[id])
  const newer = $derived(b?.state === 'update')
  const at = $derived((newer && b?.since) || b?.at || '')
</script>

{#if b}
  <button type="button" class="ib-tag mv-banner-tag" class:warn={newer} onclick={() => openCloud(kind, id, name, newer)} use:launcherTip={formatDateTime(at)}>
    <i class="ti {newer ? 'ti-cloud-down' : 'ti-cloud-check'}"></i> {t(newer ? 'cloud.newerTag' : 'cloud.syncedTag', { ago: formatAgo(at) })}
  </button>
{/if}
