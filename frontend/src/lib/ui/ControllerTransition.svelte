<script lang="ts">
  import { t } from '../i18n.svelte'
  import { pad } from './controllerState.svelte'
</script>

{#if pad.transition}
  <div class="pt" role="status" aria-live="polite">
    <div class="pt-ring"></div>
    <div class="pt-ring pt-ring2"></div>
    <div class="pt-core">
      <i class="ti ti-device-gamepad-2"></i>
      <div class="pt-title">{pad.transition === 'enter' ? t('pad.bp.on') : t('pad.bp.off')}</div>
    </div>
  </div>
{/if}

<style>
  .pt {
    position: fixed; inset: 0; z-index: 3000000; display: grid; place-items: center; pointer-events: none;
    background: radial-gradient(70% 70% at 50% 50%, color-mix(in srgb, var(--orange) 22%, #000), #000 75%);
    animation: pt-run 1.6s cubic-bezier(.4, 0, .2, 1) both;
  }
  .pt-core { display: flex; flex-direction: column; align-items: center; gap: 14px; color: #fff; animation: pt-pop .9s cubic-bezier(.2, 1.3, .4, 1) .15s both; }
  .pt-core i { font-size: 92px; filter: drop-shadow(0 0 24px var(--orange)); }
  .pt-title { font-size: 26px; font-weight: 800; letter-spacing: .02em; }
  .pt-ring { position: absolute; width: 220px; height: 220px; border-radius: 50%; border: 3px solid var(--orange); opacity: 0; animation: pt-ring 1.3s ease-out .1s both; }
  .pt-ring2 { animation-delay: .35s; }
  @keyframes pt-run { 0% { opacity: 0; } 22% { opacity: 1; } 72% { opacity: 1; } 100% { opacity: 0; } }
  @keyframes pt-pop { from { transform: scale(.6); opacity: 0; } to { transform: none; opacity: 1; } }
  @keyframes pt-ring { 0% { transform: scale(.4); opacity: .9; } 100% { transform: scale(4.2); opacity: 0; } }
  @media (prefers-reduced-motion: reduce) { .pt, .pt-core, .pt-ring { animation: none; } .pt-ring { display: none; } }
</style>
