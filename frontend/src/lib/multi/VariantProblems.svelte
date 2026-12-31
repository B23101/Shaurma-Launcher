<script lang="ts">
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { modIcon } from '../packs/modIcon'
  import type { VariantProblem } from '../types'

  // Що варіант не отримав від основи: який саме файл, чому і що з цим зробити.
  let { packId, base, baseName, problems, busy = false, run }: {
    packId: string
    base: string
    baseName: string
    problems: VariantProblem[]
    busy?: boolean
    run: (fn: () => Promise<unknown>) => void
  } = $props()

  const STEP = 30
  let shown = $state(STEP)
  const file = (p: VariantProblem) => (p.path ?? '').slice((p.path ?? '').lastIndexOf('/') + 1)
  // Де є власна версія мода, «Повернути» нічого не дасть: такі файли вирішуються поодинці.
  const gone = $derived(problems.filter((p) => p.kind === 'missing' && !p.own))

  function why(p: VariantProblem): string {
    if (p.kind === 'failed') return p.reason === 'other' || !p.reason ? p.detail ?? '' : t('multi.why.' + p.reason)
    if (p.own) return t('multi.why.own', { file: p.own + (p.ownVersion ? ` (${p.ownVersion})` : '') })
    return t('multi.why.missing')
  }
</script>

<div class="st-row">
  <div class="st-row-text"><div class="st-row-name mv-warn">{t('multi.problems', { name: baseName, n: problems.length })}</div></div>
  {#if gone.length > 1}
    <div class="st-row-ctl wrap">
      <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(async () => { for (const p of gone) await App.ResolveMissing(packId, p.path!, true) })}>{t('multi.restoreAll')}</button>
      <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(async () => { for (const p of gone) await App.ResolveMissing(packId, p.path!, false) })}>{t('multi.dontInheritAll')}</button>
    </div>
  {/if}
</div>
{#each problems.slice(0, shown) as p (p.kind + '|' + (p.path ?? ''))}
  <div class="st-row">
    <div class="vp">
      <span class="ic"><i class="ti {p.path?.startsWith('mods/') ? 'ti-puzzle' : p.path ? 'ti-file' : 'ti-alert-triangle'}"></i>{#if p.hasIcon}<img use:modIcon={{ packId: base, fileName: file(p) }} alt="" />{/if}</span>
      <div class="st-row-text">
        {#if p.path}<div class="st-row-name" use:launcherTip={p.path}>{p.name || file(p)}{#if p.version}<em>{p.version}</em>{/if}</div>{/if}
        {#if p.name}<div class="st-row-hint mono">{file(p)}</div>{/if}
        <div class="st-row-hint why" class:bad={p.kind === 'failed'} title={p.detail}>{why(p)}</div>
      </div>
    </div>
    <div class="st-row-ctl wrap">
      {#if p.kind === 'failed'}
        <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(() => App.SyncVariant(packId))}>{t('multi.retry')}</button>
      {:else if p.own}
        <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(() => App.ResolveOwnMod(packId, p.path!, true))}>{t('multi.takeBase')}</button>
        <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(() => App.ResolveOwnMod(packId, p.path!, false))}>{t('multi.keepMine')}</button>
      {:else}
        <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(() => App.ResolveMissing(packId, p.path!, true))}>{t('multi.restore')}</button>
        <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => run(() => App.ResolveMissing(packId, p.path!, false))}>{t('multi.dontInherit')}</button>
      {/if}
    </div>
  </div>
{/each}
{#if problems.length > shown}
  <div class="st-row"><button type="button" class="btn btn-ghost btn-sm" onclick={() => (shown += STEP)}>{t('multi.showMore', { n: problems.length - shown })}</button></div>
{/if}

<style>
  .vp { flex: 1; min-width: 0; display: flex; align-items: center; gap: 12px; }
  .ic { position: relative; flex: none; width: 36px; height: 36px; display: grid; place-items: center; overflow: hidden; border-radius: 9px; background: var(--bg-input); color: var(--violet); font-size: 18px; }
  .ic img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; background: var(--bg-input); }
  .st-row-name { overflow-wrap: anywhere; }
  em { margin-left: 8px; font: 500 11.5px var(--font-mono); color: var(--text-dim); }
  .mono { font-family: var(--font-mono); overflow-wrap: anywhere; }
  .why { color: var(--yellow); }
  .why.bad { color: var(--red); overflow-wrap: anywhere; }
</style>
