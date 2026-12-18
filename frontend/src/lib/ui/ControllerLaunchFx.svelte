<script lang="ts">
  import { onMount } from 'svelte'
  import { fade } from 'svelte/transition'
  import { t } from '../i18n.svelte'
  import { pad } from './controllerState.svelte'

  const fx = $derived(pad.launchFx)
  let grown = $state(false)

  onMount(() => {
    const a = requestAnimationFrame(() => requestAnimationFrame(() => { grown = true }))
    // Запасне закриття: якщо запуск завис, анімація не має вічно закривати екран.
    const b = window.setTimeout(() => { pad.launchFx = null }, 14000)
    return () => { cancelAnimationFrame(a); window.clearTimeout(b) }
  })
</script>

{#if fx}
  <div class="lf" class:grown style="--c:{fx.color};--x:{fx.rect.x}px;--y:{fx.rect.y}px;--w:{fx.rect.w}px;--h:{fx.rect.h}px" role="status" aria-live="polite" out:fade={{ duration: 450 }}>
    <div class="lf-art">
      {#if fx.iconSrc}<img src={fx.iconSrc} alt="" />{:else}<i class="ti {fx.icon || 'ti-puzzle'}"></i>{/if}
    </div>
    <div class="lf-info">
      <div class="lf-name">{fx.name}</div>
      <div class="lf-sub"><i class="ti ti-loader-2 lf-spin"></i> {t('pad.launching')}</div>
    </div>
  </div>
{/if}

<style>
  .lf {
    position: fixed; z-index: 2500000; overflow: hidden; display: grid; place-items: center; align-content: center; gap: 22px;
    left: var(--x); top: var(--y); width: var(--w); height: var(--h); border-radius: 28px;
    background: radial-gradient(90% 90% at 50% 40%, color-mix(in srgb, var(--c) 45%, #07070a), #07070a 80%);
    transition: left .55s cubic-bezier(.22, 1, .36, 1), top .55s cubic-bezier(.22, 1, .36, 1), width .55s cubic-bezier(.22, 1, .36, 1), height .55s cubic-bezier(.22, 1, .36, 1), border-radius .55s ease;
  }
  .lf.grown { left: 0; top: 0; width: 100vw; height: 100vh; border-radius: 0; }
  .lf-art { width: 25vmin; max-width: 220px; aspect-ratio: 1; display: grid; place-items: center; border-radius: 26px; overflow: hidden; font-size: 12vmin; color: var(--c); background: color-mix(in srgb, var(--c) 22%, transparent); animation: lf-pulse 1.8s ease-in-out infinite; }
  .lf-art img { width: 100%; height: 100%; object-fit: cover; }
  .lf-info { opacity: 0; text-align: center; transition: opacity .35s ease .35s; }
  .lf.grown .lf-info { opacity: 1; }
  .lf-name { font-size: clamp(28px, 5vmin, 56px); font-weight: 800; color: #fff; }
  .lf-sub { margin-top: 8px; font-size: clamp(15px, 2.4vmin, 22px); color: rgba(255,255,255,.7); }
  .lf-spin { display: inline-block; animation: lf-rot 1s linear infinite; }
  @keyframes lf-rot { to { transform: rotate(360deg); } }
  @keyframes lf-pulse { 50% { transform: scale(1.06); } }
  @media (prefers-reduced-motion: reduce) { .lf { transition: none; } .lf-art, .lf-spin { animation: none; } }
</style>
