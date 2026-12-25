<script lang="ts">
  import { t } from '../i18n.svelte'

  let { useCustomRam = $bindable(false), ramMinValue = $bindable(2048), ramMaxValue = $bindable(4096), globalMb = 0, step = 0 }:
    { useCustomRam?: boolean; ramMinValue?: number; ramMaxValue?: number; globalMb?: number; step?: number } = $props()

  const ramMin = 1024
  const ramMax = 16384
  const ramStep = 512
  let ramDragging = $state(false)
  const ramMinPct = $derived(((ramMinValue - ramMin) / (ramMax - ramMin)) * 100)
  const ramMaxPct = $derived(((ramMaxValue - ramMin) / (ramMax - ramMin)) * 100)

  function ramValueFromPoint(e: PointerEvent | MouseEvent, el: HTMLElement): number {
    const r = el.getBoundingClientRect()
    let pct = (e.clientX - r.left) / r.width
    pct = Math.max(0, Math.min(1, pct))
    return Math.round((ramMin + pct * (ramMax - ramMin)) / ramStep) * ramStep
  }

  function startRamDrag(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement
    el.setPointerCapture(e.pointerId)
    ramDragging = true
    ramMaxValue = Math.max(ramMinValue + ramStep, Math.min(ramMax, ramValueFromPoint(e, el)))
  }
  function onRamDragMove(e: PointerEvent) {
    if (!ramDragging) return
    const el = e.currentTarget as HTMLElement
    ramMaxValue = Math.max(ramMinValue + ramStep, Math.min(ramMax, ramValueFromPoint(e, el)))
  }
  function stopRamDrag() { ramDragging = false }
</script>

<div class="card" data-tour="perf">
  <div class="card-head">
    <div class="ci green"><i class="ti ti-cpu"></i></div>
    <div class="ctw"><div class="ct">{t('createPack.section.perf')}</div></div>
    {#if step}<span class="step-num">{step}</span>{/if}
  </div>
  <div class="row">
    <div class="row-label"><div class="rl-name">{t('createPack.customRam')}</div></div>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="toggle" class:on={useCustomRam} onclick={() => useCustomRam = !useCustomRam} role="button" tabindex="0"></div>
  </div>
  {#if useCustomRam}
    <div class="row col">
      <div class="flex" style="justify-content:space-between">
        <div class="rl-sub">{t('createPack.ramMin')}: <b class="mono" style="color:#fff">{ramMinValue} MB</b></div>
        <div class="rl-sub">{t('createPack.ramMax')}: <b class="mono" style="color:var(--pc)">{ramMaxValue} MB</b></div>
      </div>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="ram-track" onpointerdown={startRamDrag} onpointermove={onRamDragMove} onpointerup={stopRamDrag} onpointercancel={stopRamDrag}>
        <div class="ram-fill" style="left:{ramMinPct}%;width:{ramMaxPct - ramMinPct}%"></div>
        <div class="ram-knob" style="left:{ramMaxPct}%"></div>
      </div>
      {#if globalMb}<div class="rl-sub mono">{t('createPack.ramGlobal', { mb: globalMb, gb: (ramMax / 1024).toFixed(0) })}</div>{/if}
    </div>
  {/if}
</div>
