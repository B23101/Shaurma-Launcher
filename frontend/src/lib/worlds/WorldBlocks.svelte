<script lang="ts">
  import { onMount } from 'svelte'
  import { App, on } from '../wails'
  import { t, getLanguage } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatCount } from '../ui/format'
  import StSelect from '../ui/StSelect.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import EditDialog from './EditDialog.svelte'
  import { errText } from './worldStore.svelte'
  import type { BlockInfo, CloudKind, WorldBlock, WorldBlocksView } from './types'

  let { kind, id, world, played = 0, onedited, onshow }: {
    kind: CloudKind; id: string; world: string; played?: number
    onedited: () => void
    onshow: (block: string) => void
  } = $props()

  let view = $state.raw<WorldBlocksView | null>(null)
  let failed = $state('')
  let progress = $state(0)
  let query = $state('')
  let mod = $state('')
  let only = $state<'all' | 'missing'>('all')
  let icons = $state.raw<Record<string, string>>({})
  let chosen = $state.raw(new Set<string>())
  let picking = $state(false)
  let choiceQuery = $state('')
  let choices = $state.raw<BlockInfo[]>([])
  let choiceIcons = $state.raw<Record<string, string>>({})
  let target = $state.raw<BlockInfo | null>(null)
  let limit = $state(150)

  const air: BlockInfo = $derived({ id: 'minecraft:air', title: t('wm.air'), state: 'ok' })
  const solid = $derived((view?.blocks ?? []).filter((b) => !/^minecraft:(cave_|void_)?air$/.test(b.id)))
  const solidTotal = $derived(solid.reduce((s, b) => s + b.count, 0))
  const missing = $derived(solid.filter((b) => b.state === 'missing'))
  const mods = $derived.by(() => {
    const m = new Map<string, { label: string; n: number }>()
    for (const b of solid) { const k = b.modId ?? ''; const e = m.get(k); if (e) e.n++; else m.set(k, { label: b.mod || k, n: 1 }) }
    return [...m].sort((a, b) => b[1].n - a[1].n)
  })
  const rows = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return (only === 'missing' ? missing : solid).filter((b) => (!mod || b.modId === mod) && (!q || b.title.toLowerCase().includes(q) || b.id.includes(q)))
  })
  const most = $derived(rows[0]?.count ?? 1)
  $effect(() => { void query; void mod; void only; limit = 150 })

  async function load() {
    failed = ''
    progress = 0
    try {
      view = await App.ScanWorldBlocks(kind, id, world, getLanguage())
      chosen = new Set([...chosen].filter((c) => view!.blocks.some((b) => b.id === c)))
    } catch (e) { failed = errText(e) }
  }

  // Значки — лише для того, що видно, пакетами.
  let asked = new Set<string>()
  $effect(() => {
    const want = rows.slice(0, limit).map((b) => b.id).filter((b) => !asked.has(b))
    if (!want.length) return
    want.forEach((b) => asked.add(b))
    App.WorldBlockIcons(kind, id, want).then((r) => { icons = { ...icons, ...r } }).catch(() => {})
  })

  onMount(() => {
    void load()
    const off = on('world:job', (p: any) => { if (p?.id === id && p?.world === world && (p.stage === 'blocks' || p.stage === 'replace') && p.total) progress = Math.round((p.done / p.total) * 100) })
    const offEdit = on('world:edited', (p: any) => { if (p?.id === id && p?.world === world) void load() })
    return () => { off(); offEdit(); void App.CancelWorldBlocks(kind, id, world) }
  })

  function toggle(b: string) {
    const next = new Set(chosen)
    if (!next.delete(b)) next.add(b)
    chosen = next
  }
  function pick(ids: string[]) { chosen = new Set(ids); choiceQuery = ''; picking = true }

  let choiceRun = 0
  $effect(() => {
    if (!picking) return
    const q = choiceQuery
    const run = ++choiceRun
    const timer = setTimeout(() => {
      App.WorldBlockChoices(kind, id, q, getLanguage()).then((list) => {
        if (run !== choiceRun) return
        choices = (list ?? []).filter((b) => !chosen.has(b.id) && b.id !== 'minecraft:air')
        App.WorldBlockIcons(kind, id, choices.map((b) => b.id)).then((r) => { if (run === choiceRun) choiceIcons = r }).catch(() => {})
      }).catch(() => {})
    }, q ? 160 : 0)
    return () => clearTimeout(timer)
  })

  const names = $derived([...chosen].map((c) => solid.find((b) => b.id === c)?.title ?? c))
  const count = $derived(solid.filter((b) => chosen.has(b.id)).reduce((s, b) => s + b.count, 0))

  async function replace(_: string, backup: boolean): Promise<boolean> {
    try {
      const r = await App.ReplaceWorldBlocks({ kind, id, world, from: [...chosen], to: target!.id, dims: [], backup })
      chosen = new Set()
      onedited()
      toast(t('wm.replaced', { n: formatCount(r.blocks) }), 'success', 12000, {
        label: t('wb.undo'),
        onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { toast(t('wm.undone'), 'success'); onedited() }).catch((e) => toast(errText(e), 'error', 6000)) },
      })
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }
  const pct = (n: number) => { const p = (n / Math.max(solidTotal, 1)) * 100; return p >= 0.1 ? p.toFixed(1) + '%' : '<0.1%' }
</script>

{#snippet face(b: BlockInfo, src?: string)}
  {#if src}<img class="face" {src} alt="" />{:else}<span class="face" style="background:{b.color ?? 'repeating-conic-gradient(#d946ef 0 25%, #1c1c1f 0 50%) 0 0 / 50% 50%'}"></span>{/if}
{/snippet}

<div class="wbx">
  {#if !view && !failed}
    <div class="state">
      <i class="ti ti-cube spin-slow"></i><b>{t('wm.counting')}</b>
      <div class="bar"><span style="width:{progress}%"></span></div>
    </div>
  {:else if failed}
    <div class="state"><i class="ti ti-alert-triangle"></i><span>{failed}</span><button class="btn btn-ghost btn-sm" onclick={load}>{t('wm.retry')}</button></div>
  {:else if view}
    <div class="tools">
      <label class="search"><i class="ti ti-search"></i><input bind:value={query} placeholder={t('wm.blockSearch')} aria-label={t('wm.blockSearch')} /></label>
      <StSelect ariaLabel={t('wm.mod')} value={mod} minWidth="190px" onchange={(v) => (mod = v)}
                options={[{ value: '', label: t('wm.allMods') }, ...mods.map(([k, m]) => ({ value: k, label: `${m.label} (${m.n})` }))]} />
      <span class="gap"></span>
      <span class="sum">{t('wm.blocksSum', { kinds: formatCount(solid.length), n: formatCount(solidTotal) })}</span>
    </div>

    {#if missing.length}
      <div class="alert">
        <i class="ti ti-puzzle-off"></i>
        <span><b>{t('wm.missingTitle', { n: missing.length })}</b> {t('wm.missingHint')}</span>
        <button class="btn btn-ghost btn-sm" onclick={() => (only = only === 'missing' ? 'all' : 'missing')}>{t(only === 'missing' ? 'wm.showAll' : 'wm.showMissing')}</button>
      </div>
    {/if}

    <div class="table" role="table" aria-label={t('wm.tab.blocks')}>
      {#each rows.slice(0, limit) as b (b.id)}
        <div class="line" class:on={chosen.has(b.id)} role="row">
          <button class="check" role="checkbox" aria-checked={chosen.has(b.id)} aria-label={t('wm.pickBlock', { name: b.title })} onclick={() => toggle(b.id)}>
            <i class="ti {chosen.has(b.id) ? 'ti-square-rounded-check' : 'ti-square-rounded'}"></i>
          </button>
          {@render face(b, icons[b.id])}
          <div class="name"><b>{b.title}</b><span>{b.id}</span></div>
          <div class="mod">
            {#if b.state === 'missing'}<span class="tag bad" use:launcherTip={t('wm.state.missingTip')}><i class="ti ti-puzzle-off"></i> {t('wm.state.missing')}</span>
            {:else if b.state === 'unsure'}<span class="tag" use:launcherTip={t('wm.state.unsureTip')}><i class="ti ti-help"></i> {b.mod || b.modId}</span>
            {:else}{b.mod}{/if}
          </div>
          <div class="count"><b>{formatCount(b.count)}</b><span>{pct(b.count)}</span><i style="width:{Math.max((b.count / most) * 100, 1)}%"></i></div>
          <button class="btn btn-ghost btn-sm" onclick={() => onshow(b.id)}><i class="ti ti-map-2"></i> {t('wm.onMap')}</button>
          <button class="btn btn-ghost btn-sm" disabled={!view.canReplace} onclick={() => pick([b.id])}><i class="ti ti-replace"></i> {t('wm.replace')}</button>
        </div>
      {:else}
        <div class="state"><i class="ti ti-search-off"></i><span>{t('wm.nothing')}</span></div>
      {/each}
      {#if rows.length > limit}<button class="btn btn-ghost more" onclick={() => (limit += 300)}>{t('wm.more', { n: formatCount(rows.length - limit) })}</button>{/if}
    </div>

    {#if chosen.size && !picking}
      <div class="pill"><b>{t('wm.selected', { n: chosen.size })}</b>
        <button class="btn btn-primary btn-sm" disabled={!view.canReplace} onclick={() => { choiceQuery = ''; picking = true }}><i class="ti ti-replace"></i> {t('wm.replace')}</button>
        <button class="btn btn-ghost btn-sm" onclick={() => (chosen = new Set())}>{t('wm.unselect')}</button></div>
    {/if}
    {#if !view.canReplace}<p class="note">{t('wm.replaceOld')}</p>{/if}
  {/if}
</div>

{#if picking && !target}
  <UiModal open title={t('wm.replaceWith')} subtitle={names.slice(0, 3).join(', ') + (names.length > 3 ? ` +${names.length - 3}` : '')} icon="ti-replace" size="lg" onclose={() => (picking = false)}>
    <button class="opt air" onclick={() => (target = air)}><span class="face none"><i class="ti ti-wind"></i></span><span class="name"><b>{t('wm.air')}</b><span>{t('wm.airHint')}</span></span></button>
    <label class="search wide"><i class="ti ti-search"></i><input bind:value={choiceQuery} placeholder={t('wm.blockSearch')} aria-label={t('wm.blockSearch')} /></label>
    <div class="opts">
      {#each choices as b (b.id)}
        <button class="opt" onclick={() => (target = b)}>{@render face(b, choiceIcons[b.id])}<span class="name"><b>{b.title}</b><span>{b.mod}</span></span></button>
      {:else}<div class="state">{t('wm.nothing')}</div>{/each}
    </div>
  </UiModal>
{/if}
{#if target}
  <EditDialog {kind} {id} {world} {played} title={t('wm.replaceTitle')} icon="ti-replace" confirmLabel={t('wm.replace')} danger={target.id === 'minecraft:air'}
              message={t('wm.replaceMsg', { from: names.slice(0, 3).join(', ') + (names.length > 3 ? ` +${names.length - 3}` : ''), n: formatCount(count), to: target.title })}
              run={replace} onclose={() => { target = null; picking = false }} />
{/if}

<style>
  .wbx { position: relative; flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
  .tools { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
  .search { display: flex; align-items: center; gap: 8px; width: 280px; padding: 0 12px; height: 36px; border-radius: 11px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text-dim); }
  .search:focus-within { border-color: var(--orange); }
  .search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); font: 500 13px var(--font-ui); }
  .search.wide { width: 100%; box-sizing: border-box; margin: 10px 0; }
  .gap { flex: 1; }
  .sum { font-size: 12.5px; color: var(--text-mute); font-variant-numeric: tabular-nums; }
  .alert { display: flex; align-items: center; gap: 12px; padding: 11px 14px; border-radius: 13px; font-size: 12.5px; line-height: 1.45; color: var(--text-mute); background: rgba(239, 68, 68, .08); border: 1px solid rgba(239, 68, 68, .26); }
  .alert > i { font-size: 20px; color: var(--red); }
  .alert span { flex: 1; }
  .alert b { color: var(--text); }
  .table { flex: 1; min-height: 0; overflow-y: auto; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); padding: 4px; }
  .line { display: flex; align-items: center; gap: 12px; padding: 8px 10px; border-radius: 12px; content-visibility: auto; contain-intrinsic-size: auto 52px; }
  .line:hover { background: var(--hover); }
  .line.on { background: color-mix(in srgb, var(--orange) 9%, transparent); }
  .check { width: 28px; height: 28px; flex: none; padding: 0; border: 0; background: none; color: var(--text-dim); font-size: 20px; cursor: pointer; }
  .line.on .check { color: var(--orange); }
  .face { width: 34px; height: 34px; flex: none; border-radius: 7px; image-rendering: pixelated; box-shadow: inset 0 0 0 1px rgba(255,255,255,.08); }
  .face.none { display: grid; place-items: center; background: var(--hover); color: var(--text-mute); font-size: 18px; }
  .name { flex: 1.4; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .name b { font-size: 13px; font-weight: 600; color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .name span { font: 500 11px var(--font-mono); color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mod { flex: 1; min-width: 0; font-size: 12px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tag { display: inline-flex; align-items: center; gap: 5px; padding: 3px 9px; border-radius: 999px; background: var(--hover); font-size: 11.5px; }
  .tag.bad { color: var(--red); background: rgba(239, 68, 68, .12); }
  .count { position: relative; width: 150px; flex: none; display: flex; justify-content: space-between; align-items: baseline; padding-bottom: 6px; font-variant-numeric: tabular-nums; }
  .count b { font-size: 12.5px; color: var(--text); }
  .count span { font-size: 11px; color: var(--text-dim); }
  .count i { position: absolute; left: 0; bottom: 0; height: 3px; border-radius: 2px; background: var(--orange); opacity: .75; }
  .more { display: block; margin: 8px auto; }
  .pill { position: absolute; left: 50%; bottom: 18px; translate: -50% 0; display: flex; align-items: center; gap: 10px; padding: 9px 12px 9px 16px; border-radius: 14px; font-size: 13px; background: var(--bg-panel); border: 1px solid var(--border-hi); box-shadow: 0 14px 36px rgba(0,0,0,.45); animation: up .2s var(--ease-out); }
  @keyframes up { from { opacity: 0; transform: translateY(8px); } }
  .note { margin: 0; font-size: 12px; color: var(--text-mute); }
  .state { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; padding: 50px 20px; text-align: center; font-size: 13px; color: var(--text-mute); }
  .state > i { font-size: 34px; color: var(--text-dim); }
  .state b { color: var(--text); }
  .bar { width: 260px; height: 6px; border-radius: 3px; background: var(--hover-strong); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--orange); border-radius: 3px; transition: width .2s; }
  .spin-slow { animation: turn 2.4s linear infinite; }
  @keyframes turn { to { transform: rotate(360deg); } }
  .opts { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 6px; max-height: 46vh; overflow-y: auto; }
  .opt { display: flex; align-items: center; gap: 11px; padding: 9px 11px; border-radius: 12px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text); text-align: left; cursor: pointer; }
  .opt:hover { border-color: var(--orange); }
  .opt .name span { font-family: var(--font-ui); }
  .opt.air { width: 100%; }
  @media (max-width: 1080px) { .mod { display: none; } }
</style>
