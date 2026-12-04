<script lang="ts">
  // «Вимкнеться через 4:32» + продовжити / не вимикати. Показується, лише поки йде відлік.
  import { onMount } from 'svelte'
  import { App } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { idleTimers, idleNow, startIdleTimers } from '../idleTimers.svelte'

  let { serverId, compact = false }: { serverId: string; compact?: boolean } = $props()
  onMount(startIdleTimers)

  const left = $derived(idleTimers[serverId] ? Math.max(0, Math.round((idleTimers[serverId] - idleNow.ms) / 1000)) : -1)
  const text = $derived(left < 0 ? '' : `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`)
  const extend = (m: number) => (e: MouseEvent) => { e.stopPropagation(); App.ExtendIdleTimer(serverId, m).catch(() => {}) }
</script>

{#if left >= 0}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="idc" class:compact class:soon={left <= 60} onclick={(e) => e.stopPropagation()}>
    <i class="ti ti-power"></i>
    <span class="idc-t" title={t('srvIdle.left', { t: text })}>{compact ? text : t('srvIdle.left', { t: text })}</span>
    <div class="idc-a">
      <button type="button" onclick={extend(1)}>+{t('acc.modal.minutes', { m: 1 })}</button>
      {#if !compact}<button type="button" onclick={extend(5)}>+{t('acc.modal.minutes', { m: 5 })}</button>{/if}
      <button type="button" onclick={(e) => { e.stopPropagation(); App.CancelIdleTimer(serverId).catch(() => {}) }}>{t('srvIdle.cancel')}</button>
    </div>
  </div>
{/if}

<style>
  .idc { display: flex; align-items: center; gap: 8px; padding: 6px 6px 6px 10px; border-radius: 10px;
    background: var(--bg-input); border: 1px solid var(--border); font-size: 12px; color: var(--text-mute); }
  .idc > i { font-size: 14px; color: var(--orange); }
  .idc.soon { border-color: color-mix(in srgb, var(--red) 45%, var(--border)); }
  .idc.soon > i { color: var(--red); }
  .idc-t { flex: 1; min-width: 0; font-weight: 600; color: var(--text); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .idc-a { display: flex; gap: 4px; }
  .idc:not(.compact) { flex-wrap: wrap; margin-bottom: 8px; }
  .idc:not(.compact) .idc-t { flex: 0 0 auto; }
  .idc-a button { height: 24px; padding: 0 8px; border-radius: 7px; border: 1px solid var(--border); background: var(--bg-card);
    color: var(--text-mute); font: 600 11.5px var(--font-ui); cursor: pointer; display: inline-flex; align-items: center; }
  .idc-a button:hover { color: var(--text); border-color: var(--border-hi); }
</style>
