<script lang="ts">
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import RichT from '../ui/RichT.svelte'
  import type { AIDiagnosis, AIFixResult } from '../types'

  let {
    phase, diag, busy = false, actionState = 'idle', actionResult = null,
    aiEnabled = true, canAnalyze = true,
    collapsed = $bindable(false), ramGb = $bindable(8),
    onanalyze, onapply, onrelaunch, oncopy, ondismiss,
  }: {
    phase: 'idle' | 'thinking' | 'done' | 'basic'
    diag: AIDiagnosis | null
    busy?: boolean
    actionState?: 'idle' | 'working' | 'done' | 'failed'
    actionResult?: AIFixResult | null
    aiEnabled?: boolean
    canAnalyze?: boolean
    collapsed?: boolean
    ramGb?: number
    onanalyze: () => void
    onapply: () => void
    onrelaunch: () => void
    oncopy: () => void
    ondismiss: () => void
  } = $props()

  const result = $derived(phase === 'done' ? (diag?.aiResult ?? null) : null)
  const action = $derived(result?.actionable ? result.recommendedAction : null)
  const ready = $derived(phase === 'done' || phase === 'basic')
</script>

<section class="ch" class:collapsed>
  <header>
    <span class="ch-ic"><i class="ti ti-stethoscope"></i></span>
    <b>{t('console.ai.title')}</b>
    <span class="ch-tools">
      {#if ready && canAnalyze}
        <button type="button" onclick={onanalyze} disabled={busy} aria-label={t('console.ai.retry')} title={t('console.ai.retry')}><i class="ti ti-refresh"></i></button>
      {/if}
      {#if ready}
        <button type="button" onclick={() => (collapsed = !collapsed)} aria-expanded={!collapsed}
          aria-label={collapsed ? t('console.ai.expand') : t('console.ai.collapse')} title={collapsed ? t('console.ai.expand') : t('console.ai.collapse')}>
          <i class="ti {collapsed ? 'ti-chevron-up' : 'ti-chevron-down'}"></i>
        </button>
      {/if}
      {#if phase !== 'thinking'}
        <button type="button" onclick={ondismiss} aria-label={t('console.ai.dismiss')} title={t('console.ai.dismiss')}><i class="ti ti-x"></i></button>
      {/if}
    </span>
  </header>

  {#if phase === 'thinking'}
    <div class="ch-wait"><i class="ti ti-loader-2 spin"></i> {t('console.ai.thinking')}</div>
  {:else if ready && collapsed}
    <p class="ch-dim ch-one">{result?.cause || t('console.ai.collapsedHint')}</p>
  {:else if result}
    <div class="ch-body">
      <p class="ch-cause">{result.cause}</p>
      {#if result.explanation}<p class="ch-dim">{result.explanation}</p>{/if}
      {#if result.steps?.length}
        <h4>{t('console.ai.steps')}</h4>
        <ol>{#each result.steps as step, i (i)}<li>{step}</li>{/each}</ol>
      {/if}
      {#if result.facts?.length}
        <ul>{#each result.facts as fact, i (i)}<li>{fact}</li>{/each}</ul>
      {/if}
      {#if action?.type === 'increase_ram'}
        <label class="ch-ram">
          <span>{t('console.ai.ramLabel')}</span>
          <input type="range" min="1" max="32" step="1" bind:value={ramGb} />
          <b>{ramGb} GB</b>
        </label>
      {/if}
    </div>
    <footer>
      {#if action && actionState !== 'done'}
        <button type="button" class="btn btn-primary btn-sm" onclick={onapply} disabled={busy}>
          {#if actionState === 'working'}<i class="ti ti-loader-2 spin"></i> {t('console.ai.working')}
          {:else if action.type === 'disable_mod'}<i class="ti ti-power"></i> {t('console.ai.disableMod', { mod: action.targetMod })}
          {:else if action.type === 'download_dependency'}<i class="ti ti-download"></i> {t('console.ai.downloadDep', { dep: action.dependencyName })}
          {:else if action.type === 'increase_ram'}<i class="ti ti-player-play"></i> {t('console.ai.applyAndRelaunch')}
          {:else}<i class="ti ti-tools"></i> {t('console.ai.repair')}{/if}
        </button>
      {/if}
      {#if actionState === 'done'}
        <button type="button" class="btn btn-primary btn-sm" onclick={onrelaunch}><i class="ti ti-player-play"></i> {t('console.ai.relaunch')}</button>
      {/if}
      {#if actionState === 'failed' && actionResult?.projectUrl}
        <button type="button" class="btn btn-ghost btn-sm" onclick={() => App.OpenExternal(actionResult!.projectUrl)}><i class="ti ti-external-link"></i> {t('console.ai.openPage')}</button>
      {/if}
      {#if result.copyText}
        <button type="button" class="btn btn-ghost btn-sm" onclick={oncopy}><i class="ti ti-copy"></i> {t('console.ai.copyImportant')}</button>
      {/if}
      <small>{result.model ? t('console.ai.model', { model: result.model }) : t('console.ai.byRules')}</small>
    </footer>
    {#if actionResult?.message}<p class="ch-result" class:ok={actionState === 'done'}>{actionResult.message}</p>{/if}
  {:else if phase === 'basic'}
    <p class="ch-cause">{t('console.ai.basicNote')}</p>
    {#if diag?.aiError}<p class="ch-dim">{diag.aiError}</p>{/if}
  {:else}
    <div class="ch-start">
      <p class="ch-dim">{t('console.ai.hint')}{#if !aiEnabled}<br /><RichT key="console.ai.disabled" />{/if}</p>
      <button type="button" class="btn btn-primary btn-sm" onclick={onanalyze} disabled={busy || !canAnalyze}><i class="ti ti-wand"></i> {t('console.ai.analyze')}</button>
    </div>
  {/if}
</section>

<style>
  .ch {
    flex: none; max-height: 340px; overflow-y: auto; margin: 0 14px 12px; padding: 12px 14px;
    background: var(--bg-card); border: 1px solid rgba(var(--orange-rgb), .35); border-radius: 14px;
    font: 500 12.5px/1.55 var(--font-ui); color: var(--text);
  }
  header { display: flex; align-items: center; gap: 10px; }
  header b { font-size: 13.5px; font-weight: 700; }
  .ch-ic { display: grid; place-items: center; width: 28px; height: 28px; border-radius: 9px; font-size: 16px; color: var(--orange); background: rgba(var(--orange-rgb), .14); }
  .ch-tools { display: flex; gap: 2px; margin-left: auto; }
  .ch-tools button { display: grid; place-items: center; width: 28px; height: 28px; border: 0; border-radius: 8px; background: none; color: var(--text-mute); font-size: 15px; cursor: pointer; }
  .ch-tools button:hover:not(:disabled) { color: var(--text); background: var(--hover); }
  .ch-tools button:disabled { opacity: .5; cursor: default; }
  p { margin: 0; }
  .ch-body, .ch-wait, .ch-start, .ch-cause, .ch > p { margin-top: 10px; }
  .ch-body .ch-cause { margin-top: 0; }
  .ch-wait { display: flex; align-items: center; gap: 8px; color: var(--text-mute); }
  .ch-start { display: flex; align-items: center; justify-content: space-between; gap: 14px; }
  .ch-cause { font-size: 13.5px; font-weight: 650; user-select: text; -webkit-user-select: text; white-space: pre-line; }
  .ch-dim { color: var(--text-mute); user-select: text; -webkit-user-select: text; white-space: pre-line; }
  .ch-one { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  h4 { margin: 10px 0 4px; font: 700 12px var(--font-ui); color: var(--orange); }
  ol { margin: 0; padding-left: 20px; }
  ol li { padding: 2px 0; user-select: text; -webkit-user-select: text; }
  ul { margin: 10px 0 0; padding: 8px 10px; list-style: none; border-radius: 10px; background: var(--bg-input); }
  ul li { font: 500 11.5px/1.6 var(--font-mono); color: var(--text-mute); overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
  .ch-ram { display: flex; align-items: center; gap: 12px; margin-top: 10px; }
  .ch-ram input { flex: 1; }
  footer { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  footer small { margin-left: auto; font-size: var(--fs-min); color: var(--text-dim); }
  .ch-result { padding: 8px 10px; border-radius: 10px; color: var(--red); background: color-mix(in srgb, var(--red) 10%, transparent); }
  .ch-result.ok { color: var(--green); background: color-mix(in srgb, var(--green) 10%, transparent); }
</style>
