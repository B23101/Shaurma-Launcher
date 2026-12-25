<script lang="ts">
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { cloud, cloudJob, cloudJobIcon, cloudJobText, openCloud, syncCloud } from './cloudStore.svelte'
  import type { CloudKind } from '../types'

  // Кнопки хмари в шапці збірки чи сервера: вікно, а поруч — отримати новіше або відправити зміни.
  let { kind, id, name, busy = false }: { kind: CloudKind; id: string; name: string; busy?: boolean } = $props()

  const badge = $derived(cloud.badges[id])
  const job = $derived(cloudJob(id))
</script>

<button class="btn btn-ghost btn-sm cb" onclick={() => openCloud(kind, id, name)} use:launcherTip={t(badge?.state === 'update' ? 'cloud.badgeUpdate' : 'cloud.tip')}>
  {#if job && kind === 'server'}<i class="ti {cloudJobIcon(job)}"></i> {cloudJobText(job)}
  {:else}<i class="ti ti-cloud"></i> {t('cloud.btn')}{#if badge?.state === 'update'}<span class="dot"></span>{/if}{/if}
</button>
{#if badge?.state === 'update'}
  <button class="btn btn-ghost btn-sm" disabled={busy || !!job} onclick={() => openCloud(kind, id, name, true)} use:launcherTip={t('cloud.receiveTip')}>
    <i class="ti ti-cloud-down"></i> {t('cloud.receive')}</button>
{:else if badge}
  <button class="btn btn-ghost btn-sm" disabled={busy || !!job} onclick={() => syncCloud(kind, id, name)} aria-label={t('cloud.sync')} use:launcherTip={t('cloud.syncTip')}>
    <i class="ti ti-cloud-up"></i></button>
{/if}

<style>
  .cb { position: relative; }
  .dot { position: absolute; top: 4px; right: 4px; width: 8px; height: 8px; border-radius: 50%; background: var(--orange); }
</style>
