<script lang="ts">
  // Кроки встановлення сервера (як у збірки): Java → Ядро → Моди (міграція модів — лише коли вона є). Пройдені — з галочкою.
  import { t } from '../../i18n.svelte'
  import type { ServerInstallProgress } from '../../types'
  import { CORE_META } from '../constants'

  let { progress, withMods = false, core = '' }: { progress: ServerInstallProgress | null; withMods?: boolean; core?: string } = $props()

  const steps = $derived([
    // Як у збірки: Java — червоний з логотипом Java, ядро — з іконкою самого ядра.
    { id: 'java', icon: 'ti-coffee', img: undefined, label: 'Java' },
    { id: 'core', icon: 'ti-box', img: CORE_META[core.toLowerCase()]?.icon, label: CORE_META[core.toLowerCase()]?.label || t('servers.metrics.core') },
    ...(withMods || progress?.stage === 'mods' ? [{ id: 'mods', icon: 'ti-transfer', label: t('servers.tabs.mods') }] : []),
  ])
  const cur = $derived(Math.max(0, steps.findIndex((s) => s.id === (progress?.stage || 'core'))))
  const pct = $derived(progress && progress.percent >= 0 ? Math.round(progress.percent) : -1)
</script>

<div class="ist {steps[cur]?.id}">
  <div class="ist-steps">
    {#each steps as s, i (s.id)}
      <span class="ist-s st-{s.id}" class:done={i < cur} class:cur={i === cur}>
        {#if i < cur}<i class="ti ti-check"></i>{:else if s.img}<img src={s.img} alt="" />{:else}<i class="ti {s.icon}"></i>{/if}{s.label}
      </span>
      {#if i < steps.length - 1}<span class="ist-sep" class:done={i < cur}></span>{/if}
    {/each}
  </div>
  <div class="ist-bar">
    {#if pct >= 0}<div class="ist-fill" style="width:{pct}%"></div>{:else}<div class="ist-fill indet"></div>{/if}
  </div>
  <div class="ist-msg">
    <span>{progress?.message || t('servers.status.installing')}</span>
    {#if pct >= 0}<b>{pct}%</b>{/if}
  </div>
</div>

<style>
  .ist { display: flex; flex-direction: column; gap: 7px; min-width: 0; }
  .ist-steps { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .ist-s { display: inline-flex; align-items: center; gap: 4px; flex-shrink: 0; font: 600 11px/1 var(--font-ui); color: var(--text-dim);
    padding: 4px 7px; border-radius: 7px; border: 1px solid var(--border); background: var(--bg-input); }
  .ist-s i { font-size: 12px; }
  .ist-s img { width: 13px; height: 13px; object-fit: contain; }
  .ist-s.done { color: var(--text-mute); }
  .ist-s.done i { color: #22c55e; }
  .ist-s.cur { color: var(--text); border-color: color-mix(in srgb, var(--pcol, var(--orange)) 55%, transparent);
    background: color-mix(in srgb, var(--pcol, var(--orange)) 16%, var(--bg-input)); }
  .ist-s.cur i { color: var(--pcol, var(--orange)); }
  .ist-s.cur.st-java { color: var(--red); border-color: rgba(239, 68, 68, .5); background: rgba(239, 68, 68, .15); }
  .ist-s.cur.st-java i { color: var(--red); filter: drop-shadow(0 0 3px rgba(239, 68, 68, .6)); }
  .ist-s.cur.st-core { border-color: rgba(239, 68, 68, .4); background: var(--bg-input-hi, var(--bg-input)); }
  .ist-s.cur img { animation: ist-bob 1s ease-in-out infinite; }
  @keyframes ist-bob { 50% { transform: translateY(-1.5px); } }
  .ist-sep { flex: 1; min-width: 6px; height: 2px; border-radius: 2px; background: var(--border); }
  .ist-sep.done { background: color-mix(in srgb, #22c55e 55%, transparent); }
  .ist-bar { height: 5px; border-radius: 3px; background: color-mix(in srgb, var(--text) 10%, transparent); overflow: hidden; }
  .ist.java .ist-fill, .ist.core .ist-fill { background: var(--red); }
  .ist-fill { position: relative; overflow: hidden; height: 100%; border-radius: 3px; background: var(--pcol, var(--orange)); transition: width .45s cubic-bezier(.22, 1, .36, 1); }
  .ist-fill::after { content: ''; position: absolute; inset: 0; background: linear-gradient(90deg, transparent, rgba(255,255,255,.25), transparent);
    transform: translateX(-100%); animation: prog-shimmer 1.6s ease-in-out infinite; }
  .ist-fill.indet { width: 40%; animation: ist-slide 1.6s ease-in-out infinite; }
  @keyframes ist-slide { 0% { transform: translateX(-100%); } 100% { transform: translateX(260%); } }
  .ist-msg { display: flex; align-items: center; gap: 8px; font: 500 11px/1.3 var(--font-ui); color: var(--text-mute); min-width: 0; }
  .ist-msg span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ist-msg b { flex-shrink: 0; font-family: var(--font-mono); color: var(--text); font-variant-numeric: tabular-nums; }
  @media (prefers-reduced-motion: reduce) { .ist-fill::after, .ist-fill.indet, .ist-s.cur img { animation: none; } }
</style>
