<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import { t } from '../i18n.svelte'
  import type { LaunchWarnings } from '../types'

  let {
    warnings = null as null | LaunchWarnings,
    packName = '',
    ramMb = $bindable(0),
    dismiss = $bindable(false),
    onproceed = null as null | (() => void),
    oncancel = null as null | (() => void)
  }: {
    warnings?: null | LaunchWarnings
    packName?: string
    ramMb?: number
    dismiss?: boolean
    onproceed?: null | (() => void)
    oncancel?: null | (() => void)
  } = $props()

  const rw = $derived(warnings)
  const ramMax = $derived(rw ? Math.max(16384, rw.totalRamMb, rw.effectiveRamMb, rw.recommendedRamMb) : 16384)
</script>

{#if rw}
  <UiModal
    open={true}
    size="md"
    title={t('ramWarning.title', { pack: packName })}
    icon="ti-alert-triangle"
    color="var(--yellow)"
    shake={true}
    onclose={() => oncancel?.()}
  >
        <div style="display:flex;flex-direction:column;gap:14px">
          {#if rw.showLowRam}
            <div class="rw-card" style="border-left:3px solid var(--red)">
              <div class="rw-title" style="color:var(--red)"><i class="ti ti-device-desktop"></i> {t('ramWarning.lowRamTitle')}</div>
              <div class="rw-text">{t('ramWarning.lowRamText', { ram: rw.effectiveRamMb, available: rw.availableRamMb, total: rw.totalRamMb })}</div>
            </div>
          {/if}
          {#if rw.showRecommended}
            <div class="rw-card" style="border-left:3px solid var(--yellow)">
              <div class="rw-title" style="color:var(--yellow)"><i class="ti ti-trophy"></i> {t('ramWarning.recTitle')}</div>
              <div class="rw-text">{t('ramWarning.recText', { ram: rw.effectiveRamMb, rec: rw.recommendedRamMb })}</div>
            </div>
          {/if}

          <div class="rw-card" style="border-left:3px solid var(--blue)">
            <div class="rw-title"><i class="ti ti-cpu"></i> {t('ramWarning.ramLabel')} <span style="color:var(--text);font-weight:700">{t('ram.mbVal', { v: ramMb })}</span></div>
            <input type="range" min="1024" max="{ramMax}" step="1"
                   value={ramMb} oninput={(e: any) => ramMb = Number(e.target.value)}
                   style="width:100%;accent-color:var(--orange);margin-top:6px" />
            <div style="display:flex;justify-content:space-between;font-size:var(--fs-min);color:var(--text-mute);margin-top:2px">
              <span>{t('ram.mbVal', { v: 1024 })}</span><span>{t('ram.mbVal', { v: ramMax })}</span>
            </div>
          </div>

          <label class="cb-dont" style="display:flex;align-items:center;gap:8px;font-size:11.5px;color:var(--text-mute);cursor:pointer;user-select:none">
            <input type="checkbox" checked={dismiss} onchange={() => dismiss = !dismiss} style="accent-color:var(--orange)" />
            {t('ramWarning.dontShow')}
          </label>
        </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={oncancel}><i class="ti ti-x"></i> {t('cancel')}</button>
      <button class="btn btn-primary" onclick={onproceed}>
        <i class="ti ti-player-play"></i> {t('ramWarning.launch')}
      </button>
    {/snippet}
  </UiModal>
{/if}

<style>
  .rw-card {
    background: var(--bg-input); border: 1px solid var(--border);
    border-radius: var(--r-md); padding: 12px 14px;
  }
  .rw-title {
    display: flex; align-items: center; gap: 7px;
    font-size: 12.5px; font-weight: 700; margin-bottom: 6px;
  }
  .rw-title i { font-size: 14px; }
  .rw-text { font-size: 12px; color: var(--text-mute); line-height: 1.6; }
</style>
