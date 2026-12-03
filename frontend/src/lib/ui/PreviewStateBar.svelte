<script lang="ts" module>
  export interface PreviewStateItem { id: string; label: string; icon: string; group?: string }
</script>

<script lang="ts">
  // Перемикач станів превʼю (картка збірки/сервера): під превʼю по центру, компактно — ‹ список › .
  // Поки користувач його не чіпав, стани гортаються самі кожні `interval` мс; після дотику — пауза на `idleResume` мс.
  import StSelect from './StSelect.svelte'
  import { t } from '../i18n.svelte'

  let {
    states, value = $bindable(), label = '', interval = 5000, idleResume = 30000,
  }: {
    states: PreviewStateItem[]
    value: string
    label?: string
    interval?: number
    idleResume?: number
  } = $props()

  const idx = $derived(Math.max(0, states.findIndex((s) => s.id === value)))
  let pausedUntil = 0
  const reduced = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches

  function step(d: number) { value = states[(idx + d + states.length) % states.length].id }
  function touch() { pausedUntil = Date.now() + idleResume }

  $effect(() => {
    if (reduced) return
    const ms = interval
    const timer = setInterval(() => {
      if (Date.now() < pausedUntil || document.hidden || states.length < 2) return
      step(1)
    }, ms)
    return () => clearInterval(timer)
  })
</script>

<div class="psb">
  <div class="psb-ctl">
    <button type="button" class="psb-arr" aria-label={t('psb.prev')} onclick={() => { touch(); step(-1) }}><i class="ti ti-chevron-left"></i></button>
    <StSelect {value} minWidth="168px" ariaLabel={label || t('psb.state')}
              options={states.map((s) => ({ value: s.id, label: s.label, icon: s.icon, group: s.group }))}
              onchange={(v) => { touch(); value = v }} />
    <button type="button" class="psb-arr" aria-label={t('psb.next')} onclick={() => { touch(); step(1) }}><i class="ti ti-chevron-right"></i></button>
  </div>
</div>

<style>
  .psb { display: flex; justify-content: center; margin-top: 10px; }
  .psb-ctl { display: inline-flex; align-items: center; gap: 4px; }
  .psb-arr {
    width: 30px; height: 30px; display: grid; place-items: center; border-radius: 8px; cursor: pointer;
    background: var(--bg-input); border: 1px solid var(--border); color: var(--text-mute);
  }
  .psb-arr:hover { color: var(--text); border-color: var(--border-hi); }
  .psb-ctl :global(.st-select-btn) { height: 30px; }
</style>
