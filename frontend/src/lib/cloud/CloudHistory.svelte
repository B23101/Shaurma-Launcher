<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { onMount } from 'svelte'
  import FileDiff from './FileDiff.svelte'
  import { App, on } from '../wails'
  import { confirmDialog, toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatAgo, formatBytes, formatDateTime } from '../ui/format'
  import { fileLabel, isTextFile } from './selection'
  import { fillHeight } from '../ui/scrollPanes'
  import type { CloudBranch, CloudDiffView, CloudFileChange, CloudKind, CloudVersion, CloudVersionsView } from '../types'

  // Історія копії: гілки пристроїв, версії та порівняння вибраної версії з попередньою.
  let { account, cloudId, kind, id = '', name, onrestore, onmerge, onseparate }: {
    account: string; cloudId: string; kind: CloudKind; id?: string; name: string
    onrestore?: (snapshot: string) => void
    onmerge?: (snapshot: string) => void
    onseparate: (snapshot: string) => void
  } = $props()

  let view = $state.raw<CloudVersionsView | null>(null)
  let failed = $state('')
  let only = $state('') // гілка, версії якої показано
  let picked = $state('')
  let against = $state<'prev' | 'here'>('prev')
  let diff = $state.raw<CloudDiffView | null>(null)
  let diffFailed = $state('')
  let openFile = $state('')
  let limit = $state(150)

  const COLORS = ['#ff901e', '#3b82f6', '#10b981', '#a855f7', '#ec4899', '#eab308', '#14b8a6']
  const branches = $derived(view?.branches ?? [])
  const color = (branch?: string) => { const i = branches.findIndex((b) => b.id === branch); return i < 0 ? 'var(--text-dim)' : COLORS[i % COLORS.length] }
  // Назва збірки потрібна лише тоді, коли з одного ПК відправляють кілька збірок.
  const label = (x: { deviceName?: string; build?: string }) => {
    const many = new Set(branches.filter((b) => b.deviceName === x.deviceName).map((b) => b.build)).size > 1
    return [x.deviceName || t('cloud.otherDevice'), many ? x.build : ''].filter(Boolean).join(' · ')
  }
  const versions = $derived((view?.versions ?? []).filter((v) => !only || v.branch === only))
  const current = $derived(view?.versions.find((v) => v.id === picked))
  const here = $derived(view?.versions.find((v) => v.here)?.id ?? '')

  let seq = 0
  async function load() {
    const n = ++seq
    failed = ''
    try {
      const v = await App.CloudVersions(account, cloudId, kind, id)
      if (n !== seq) return
      view = v
      if (!v.versions.some((x) => x.id === picked)) picked = v.versions[0]?.id ?? ''
    } catch (e: any) { if (n === seq) failed = String(e?.message ?? e) }
  }
  onMount(() => { void load(); return on('cloud:changed', () => void load()) })

  $effect(() => {
    const snapshot = picked, base = against === 'here' && here !== picked ? here : ''
    let stale = false
    diff = null; diffFailed = ''; openFile = ''; limit = 150
    if (!snapshot) return
    App.CloudVersionDiff(account, cloudId, snapshot, base)
      .then((d) => { if (!stale) diff = d })
      .catch((e) => { if (!stale) diffFailed = String(e?.message ?? e) })
    return () => { stale = true }
  })

  const STATE_ICON = { same: 'ti-check', ahead: 'ti-arrow-down', behind: 'ti-check', diverged: 'ti-git-merge' }
  const stateText = (b: CloudBranch) => (b.mine ? t('cloud.branch.mine') : t('cloud.branch.' + b.state))
  const ICONS = { add: 'ti-plus', update: 'ti-pencil', delete: 'ti-minus' }
  const sizeText = (c: CloudFileChange) => (c.action === 'update' && c.oldSize !== undefined && c.oldSize !== c.size
    ? `${formatBytes(c.oldSize)} → ${formatBytes(c.size)}` : formatBytes(c.action === 'delete' ? c.oldSize ?? 0 : c.size))
  const base = (path: string) => path.slice(path.lastIndexOf('/') + 1)

  async function remove(v: CloudVersion) {
    if (!(await confirmDialog(t('wb.cloudDeleteTitle', { date: formatDateTime(v.at) }), t('wb.cloudDeleteMsg'), { confirmLabel: t('wb.cloudDelete'), cancelLabel: t('cancel') }))) return
    try { await App.CloudDeleteVersion(account, cloudId, v.id) } catch (e: any) { toast(String(e?.message ?? e), 'error', 8000) }
  }
</script>

{#if failed}<p class="center">{failed} <button class="btn btn-ghost btn-sm" onclick={load}>{t('wb.refresh')}</button></p>
{:else if !view}<SkeletonRows count={6} height={58} icon={28} />
{:else}
  <h4>{t('cloud.branches')} <small>{t('cloud.branchesHint')}</small></h4>
  <ul class="branches">
    {#each branches as b (b.id)}
      <li class:on={only === b.id} style="--c:{color(b.id)}">
        <button type="button" class="b-main" aria-pressed={only === b.id} onclick={() => (only = only === b.id ? '' : b.id)}>
          <i class="dot"></i>
          <span><b>{label(b)}</b><small>{formatAgo(b.at)}</small></span>
          <em class={b.mine ? 'mine' : b.state}><i class="ti {STATE_ICON[b.state]}"></i> {stateText(b)}</em>
        </button>
        {#if onmerge && !b.mine && (b.state === 'ahead' || b.state === 'diverged')}
          <button class="btn btn-primary btn-sm" onclick={() => onmerge(b.snapshot)}><i class="ti {b.state === 'ahead' ? 'ti-arrow-down' : 'ti-git-merge'}"></i> {t(b.state === 'ahead' ? 'cloud.receive' : 'cloud.merge')}</button>
        {/if}
      </li>
    {/each}
  </ul>

  <div class="split" use:fillHeight>
    <ol class="versions">
      {#each versions as v (v.id)}
        <li style="--c:{color(v.branch)}">
          <button type="button" class:on={picked === v.id} aria-pressed={picked === v.id} onclick={() => (picked = v.id)}>
            <i class="dot" class:merge={!!v.merged?.length}></i>
            <span>
              <b>{formatDateTime(v.at)}</b>
              <small>{v.deviceName ? label(v) : formatAgo(v.at)}{#if v.merged?.length}{' · ' + t('cloud.isMerge')}{/if}</small>
            </span>
            {#if v.here}<em class="mine">{t('cloud.hereNow')}</em>{/if}
            {#if v.files !== undefined}
              <span class="nums">{#if v.added}<i class="add">+{v.added}</i>{/if}{#if v.updated}<i class="update">~{v.updated}</i>{/if}{#if v.deleted}<i class="delete">−{v.deleted}</i>{/if}</span>
            {/if}
          </button>
        </li>
      {/each}
    </ol>

    <section class="diff">
      {#if current}
        <header>
          <div><b>{formatDateTime(current.at)}</b><small>{[current.deviceName && label(current), current.size ? formatBytes(current.size) : ''].filter(Boolean).join(' · ')}</small></div>
          {#if onrestore}<button class="btn btn-ghost btn-sm" onclick={() => onrestore(current.id)}><i class="ti ti-history"></i> {t('wb.restore')}</button>{/if}
          <button class="btn btn-ghost btn-sm" onclick={() => onseparate(current.id)}><i class="ti ti-copy-plus"></i> {t('cloud.separateShort')}</button>
          {#if view.versions.length > 1}<button class="btn btn-ghost btn-sm" onclick={() => remove(current)} aria-label={t('wb.cloudDelete')} use:launcherTip={t('wb.cloudDelete')}><i class="ti ti-trash"></i></button>{/if}
        </header>
        <div class="vs">
          {#if here && here !== current.id}
            <div class="seg" role="group" aria-label={t('cloud.compareWith')}>
              <button aria-pressed={against === 'prev'} class:on={against === 'prev'} onclick={() => (against = 'prev')}>{t('cloud.vsPrev')}</button>
              <button aria-pressed={against === 'here'} class:on={against === 'here'} onclick={() => (against = 'here')}>{t('cloud.vsHere')}</button>
            </div>
          {/if}
          <span>{#if diff}{diff.at ? t('cloud.vsDate', { date: formatDateTime(diff.at) }) : t('cloud.firstVersion')} · {t('cloud.filesN', { n: diff.changes.length })}{/if}</span>
        </div>
        {#if diffFailed}<p class="center">{diffFailed}</p>
        {:else if !diff}<SkeletonRows count={6} height={58} icon={28} />
        {:else if !diff.changes.length}<p class="center">{t('cloud.noChanges')}</p>
        {:else}
          <div class="scroll">
          <ul class="files">
            {#each diff.changes.slice(0, limit) as c (c.path)}
              {@const text = isTextFile(c.path)}
              <li class={c.action}>
                <button type="button" disabled={!text} aria-expanded={text ? openFile === c.path : undefined} onclick={() => (openFile = openFile === c.path ? '' : c.path)}>
                  <i class="ti {ICONS[c.action]}"></i>
                  <span title={c.path}>{#if c.from}<s>{base(c.from)}</s> → {base(c.path)}{:else}{fileLabel(c.path)}{/if}</span>
                  <small>{sizeText(c)}</small>
                  {#if text}<i class="ti ti-chevron-right chev" class:turned={openFile === c.path}></i>{/if}
                </button>
                {#if openFile === c.path}<FileDiff {account} {cloudId} {kind} {id} path={c.path} before={diff.against ?? ''} after={current.id} />{/if}
              </li>
            {/each}
          </ul>
          {#if diff.changes.length > limit}<button class="btn btn-ghost btn-sm more" onclick={() => (limit += 300)}>{t('cloud.andMore', { n: diff.changes.length - limit })}</button>{/if}
          </div>
        {/if}
      {/if}
    </section>
  </div>
{/if}

<style>
  h4 { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 10px; margin: 0 0 8px; font-size: 13.5px; }
  h4 small, small { font-size: 11.5px; font-weight: 500; color: var(--text-mute); }
  ul, ol { list-style: none; margin: 0; padding: 0; }
  .center { margin: 0; padding: 26px 12px; text-align: center; font-size: 13px; color: var(--text-mute); }
  .branches { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(400px, 100%), 1fr)); gap: 8px; margin-bottom: 14px; }
  .branches li { display: flex; align-items: center; gap: 8px; padding-right: 10px; border: 1px solid var(--border); border-radius: 13px; background: var(--bg-card); }
  .branches li.on { border-color: var(--c); }
  .b-main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 11px; padding: 11px 4px 11px 13px; border: 0; background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .b-main > span { flex: 1; min-width: 90px; display: flex; flex-direction: column; gap: 2px; }
  .b-main small { white-space: nowrap; }
  .b-main b { font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dot { width: 11px; height: 11px; flex: none; border-radius: 50%; background: var(--c); }
  .dot.merge { background: var(--bg-card); box-shadow: inset 0 0 0 3px var(--c); }
  em { flex: none; padding: 3px 9px; border-radius: 999px; font: 600 11px var(--font-ui); color: var(--text-mute); background: var(--hover); }
  em.mine, em.same { color: var(--green); background: color-mix(in srgb, var(--green) 13%, transparent); }
  em.ahead, em.diverged { color: var(--orange); background: color-mix(in srgb, var(--orange) 13%, transparent); }
  .split { display: grid; grid-template-columns: minmax(280px, 380px) minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); gap: 14px; }
  .versions { position: relative; align-self: start; max-height: 100%; box-sizing: border-box; overflow-y: auto; border: 1px solid var(--border); border-radius: 14px; background: var(--bg-card); }
  .versions li { position: relative; }
  .versions li:not(:last-child)::after { content: ''; position: absolute; left: 19px; top: 34px; bottom: -14px; width: 2px; background: var(--border-hi); }
  .versions button { width: 100%; display: flex; align-items: center; gap: 12px; padding: 10px 14px; border: 0; background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .versions .dot { position: relative; z-index: 1; }
  .versions button:hover { background: var(--hover); }
  .versions button.on { background: color-mix(in srgb, var(--orange) 12%, transparent); }
  .versions span { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .versions span:first-of-type { flex: 1; }
  .versions b { font-size: 12.5px; }
  .versions small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .versions .nums { flex-direction: row; gap: 6px; font: 600 11.5px var(--font-mono); }
  .nums i { font-style: normal; }
  .nums .add, .files .add > button > i:first-child { color: var(--green); }
  .nums .update, .files .update > button > i:first-child { color: var(--yellow); }
  .nums .delete, .files .delete > button > i:first-child { color: var(--red); }
  .diff { min-width: 0; align-self: start; display: flex; flex-direction: column; max-height: 100%; box-sizing: border-box; border: 1px solid var(--border); border-radius: 14px; background: var(--bg-card); overflow: hidden; }
  .diff > * { flex: none; }
  .scroll { flex: 0 1 auto; min-height: 0; overflow-y: auto; }
  .diff header { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 12px 14px; }
  .diff header div { flex: 1; min-width: 160px; display: flex; flex-direction: column; gap: 2px; }
  .diff header b { font-size: 14px; }
  .vs { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; padding: 0 14px 12px; font-size: 12px; color: var(--text-mute); }
  .seg { display: flex; gap: 3px; padding: 3px; border-radius: 10px; background: var(--bg-input); border: 1px solid var(--border); }
  .seg button { padding: 5px 11px; border: 0; border-radius: 7px; background: none; color: var(--text-mute); font: 600 12px var(--font-ui); cursor: pointer; }
  .seg button.on { background: var(--bg-card); color: var(--text); }
  .files li { border-top: 1px solid var(--border); }
  .files button { width: 100%; display: flex; align-items: center; gap: 10px; padding: 8px 14px; border: 0; background: none; color: var(--text); font: 500 12.5px var(--font-ui); text-align: left; cursor: pointer; }
  .files button:disabled { cursor: default; }
  .files button:not(:disabled):hover { background: var(--hover); }
  .files span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .files s { color: var(--text-mute); }
  .chev { color: var(--text-dim); transition: transform .18s; }
  .chev.turned { transform: rotate(90deg); }
  .more { margin: 10px 14px; }
  button:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; }
  @media (max-width: 1000px) { .split { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 2fr) minmax(0, 3fr); } }
</style>
