<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { onMount } from 'svelte'
  import '../settings/settings.css'
  import CloudPushPanel from './CloudPushPanel.svelte'
  import CloudReviewPanel from './CloudReviewPanel.svelte'
  import CloudHistory from './CloudHistory.svelte'
  import FileDiff from './FileDiff.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { slideTabs } from '../ui/slideTabs'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatAgo, formatBytes, formatDateTime } from '../ui/format'
  import { FILE_GROUPS, GROUP_ICONS, fileLabel, groupOf, isTextFile, type GroupId } from './selection'
  import { cancelCloudJob, cloudJob, cloudJobIcon, cloudJobText, installCloud, openCloudLibrary, refreshCloudStatus, syncCloud, type CloudTarget } from './cloudStore.svelte'
  import { groupCloud, originOf, variantName } from './groups'
  import type { CloudEntry, CloudState } from '../types'

  // Сторінка хмари однієї збірки чи сервера: стан, вміст копії, отримання змін та історія.
  let { target, onback }: { target: CloudTarget; onback: () => void } = $props()

  type Tab = 'home' | 'push' | 'receive' | 'history'
  let tab = $state<Tab>('home')
  let info = $state.raw<CloudState | null>(null)
  let checking = $state(true)
  let failed = $state('')
  let entry = $state.raw<CloudEntry | null>(null)
  // Склад хмарної мультизбірки, якщо відкрита копія — її головна.
  let members = $state.raw<CloudEntry[]>([])
  let incoming = $state<number | null>(null)
  let source = $state({ snapshot: '', restore: false })
  let compared = $state('')

  const local = $derived(!!target.id)
  const account = $derived(info?.account || target.item?.account || '')
  const cloudId = $derived(info?.cloudId || target.item?.cloudId || '')
  const inCloud = $derived(!!cloudId && !!account && !info?.gone)
  const job = $derived(local ? cloudJob(target.id) : undefined)
  const lastSync = $derived([info?.sentAt, info?.syncedAt].filter((x): x is string => !!x).sort((a, b) => Date.parse(b) - Date.parse(a))[0])
  const unsent = $derived((info?.changes?.length ?? 0) + (info?.more ?? 0))
  const tabs = $derived(([
    { id: 'home', icon: 'ti-cloud' }, { id: 'push', icon: 'ti-arrow-up' }, { id: 'receive', icon: 'ti-arrow-down' }, { id: 'history', icon: 'ti-git-branch' },
  ] as { id: Tab; icon: string }[]).filter((x) => x.id === 'home' ? local && !!info?.linked : x.id === 'push' ? local : x.id === 'receive' ? local && inCloud && (!!info?.update || tab === 'receive') : inCloud))

  // Плитки вмісту копії: файли за тими самими групами, що й у виборі.
  const tiles = $derived(FILE_GROUPS.map((id) => {
    const parts = (info?.parts ?? []).filter((p) => groupOf(p.path) === id)
    return { id: id as GroupId, files: parts.reduce((n, p) => n + p.files, 0), bytes: parts.reduce((n, p) => n + p.bytes, 0) }
  }).filter((x) => x.files))
  const total = $derived(tiles.reduce((s, x) => ({ files: s.files + x.files, bytes: s.bytes + x.bytes }), { files: 0, bytes: 0 }))
  const CHANGE_ICONS = { add: 'ti-plus', update: 'ti-pencil', delete: 'ti-minus' }
  const fail = (e: any) => toast(String(e?.message ?? e), 'error', 8000)

  let first = true
  let seq = 0
  async function load() {
    const n = ++seq
    checking = true; failed = ''
    try {
      if (local) {
        // Спершу збережене: сторінка не чекає ні на звіряння файлів, ні на мережу.
        const saved = await App.CloudCheck(target.kind, target.id, false)
        if (n !== seq) return
        if (!info || !saved.linked) info = saved
        if (first) {
          first = false
          if (!saved.linked) tab = 'push'
          else if (target.review) receive('')
        }
        if (saved.linked) {
          const fresh = await App.CloudCheck(target.kind, target.id, true)
          if (n !== seq) return
          info = fresh
          if (fresh.gone && tab === 'history') tab = 'home'
          void countIncoming(n)
        }
      } else tab = 'history'
      void loadEntry(n)
    } catch (e: any) { if (n === seq) failed = String(e?.message ?? e) }
    finally { if (n === seq) checking = false }
  }
  async function countIncoming(n: number) {
    incoming = null
    if (!info?.update) return
    try { const v = await App.CloudReview(target.kind, target.id, '', false); if (n === seq) incoming = v.changes?.length ?? 0 } catch { /* кількість з'явиться на вкладці отримання */ }
  }
  async function loadEntry(n: number) {
    if (!account) return
    try {
      const list = (await App.CloudList(account)) ?? []
      if (n !== seq) return
      entry = list.find((e) => e.id === cloudId) ?? null
      const group = groupCloud(list).find((g) => g.item.id === cloudId)
      members = group?.variants.length ? [group.item, ...group.variants] : []
    } catch { members = [] }
  }
  onMount(() => {
    void refreshCloudStatus()
    void load()
    return on('cloud:changed', () => { if (!checking) void load() })
  })

  function receive(snapshot: string, restore = false) { source = { snapshot, restore }; tab = 'receive' }
  function go(x: Tab) { if (x === 'receive') receive(''); else tab = x }
  const home = () => { tab = info?.linked ? 'home' : 'push' }
  function separate(snapshot = '') {
    void installCloud(account, { id: cloudId, kind: target.kind === 'server' ? 'server' : 'build', name: target.name }, snapshot)
  }
  async function undo() {
    const point = info?.undo
    if (!point || !(await confirmDialog(t('cloud.undoTitle'), t('cloud.undoMsg', { date: formatDateTime(point.at) }), { confirmLabel: t('wb.undo'), cancelLabel: t('cancel'), danger: false }))) return
    try { await App.CloudUndo(target.kind, target.id, point.id); toast(t('wb.undone'), 'success') } catch (e) { fail(e) }
  }
  async function unlink() {
    if (!(await confirmDialog(t('cloud.unlinkTitle'), t('cloud.unlinkMsg'), { confirmLabel: t('cloud.unlink'), cancelLabel: t('cancel'), danger: false }))) return
    try { await App.CloudUnlink(target.kind, target.id); onback() } catch (e) { fail(e) }
  }
</script>

<div class="cb">
  <header>
    <button class="back" onclick={onback} aria-label={t('pack.back')} use:launcherTip={t('pack.back')}><i class="ti ti-arrow-left"></i></button>
    {#if entry?.meta?.icon}<img src={entry.meta.icon} alt="" />{:else}<span class="ic"><i class="ti {target.kind === 'server' ? 'ti-server' : 'ti-box'}"></i></span>{/if}
    <div class="tt">
      <h2>{target.name}</h2>
      <p>{[entry && originOf(entry), entry?.meta?.mc, info?.email].filter(Boolean).join(' · ') || t('cloud.card')}</p>
    </div>
    {#if tabs.length > 1}
      <div class="tabbar tb-slide" use:slideTabs role="tablist" aria-label={target.name}>
        {#each tabs as x (x.id)}
          <button class="tab-btn" class:active={tab === x.id} role="tab" aria-selected={tab === x.id} onclick={() => go(x.id)}>
            <i class="ti {x.icon}"></i><span>{t('cloud.tab.' + x.id)}</span>
          </button>
        {/each}
      </div>
    {/if}
    {#if !local}<button class="btn btn-primary btn-sm" disabled={!!entry?.busy} onclick={() => separate()}><i class="ti ti-download"></i> {t('cloud.installHere')}</button>{/if}
  </header>

  {#if job}
    <div class="job" role="status"><i class="ti {cloudJobIcon(job)}"></i><b>{cloudJobText(job)}</b><span class="gap"></span>
      <button class="btn btn-ghost btn-sm" onclick={() => cancelCloudJob(job)}>{t('cancel')}</button></div>
  {/if}

  {#if entry?.busy && !job}
    <div class="job" role="status"><i class="ti ti-loader spin"></i><b>{t('cloud.copyBusy', { device: entry.busy })}</b></div>
  {/if}

  {#if failed}<p class="center">{failed} <button class="btn btn-ghost btn-sm" onclick={load}>{t('wb.refresh')}</button></p>
  {:else if local && !info}<SkeletonRows count={4} height={84} gap={12} />
  {:else if tab === 'push'}
    {#if !job}<CloudPushPanel {target} onfail={onback} onsent={home} onreview={() => receive('')} onlinked={() => { tab = 'home'; void load() }} />{/if}
  {:else if tab === 'receive'}
    {#if !job}{#key source}<CloudReviewPanel {target} {account} {cloudId} snapshot={source.snapshot} restore={source.restore} onclose={home} onstarted={home} />{/key}{/if}
  {:else if tab === 'history' && inCloud}
    <CloudHistory {account} {cloudId} kind={target.kind} id={target.id} name={target.name} onseparate={separate}
                  onmerge={local ? (s) => receive(s) : undefined} onrestore={local ? (s) => receive(s, true) : undefined} />
  {:else if info?.gone}
    <p class="center"><i class="ti ti-cloud-off big"></i> {t('cloud.gone')}
      <button class="btn btn-primary btn-sm" onclick={() => (tab = 'push')}><i class="ti ti-arrow-up"></i> {t('cloud.sendAgain')}</button></p>
  {:else if info}
    <div class="flow">
      <section class:hot={unsent > 0}>
        <i class="ti ti-device-desktop"></i>
        <div><small>{t('cloud.thisPC')}</small>
          <b>{checking ? t('cloud.checking') : unsent ? t('cloud.unsentN', { n: unsent }) : t('cloud.nothingToSend')}</b></div>
        <button class="btn {unsent && !info.update ? 'btn-primary' : 'btn-ghost'}" disabled={!!job || checking || !!info.update} onclick={() => syncCloud(target.kind, target.id, target.name)}
                use:launcherTip={info.update ? t('cloud.receiveFirst') : ''}>{t('cloud.sendUp')} <i class="ti ti-arrow-right"></i></button>
      </section>
      <section class:hot={!!info.update}>
        <i class="ti ti-cloud"></i>
        <div><small>{t('cloud.inCloud')}{#if lastSync}{' · ' + t('cloud.syncedAt', { ago: formatAgo(lastSync) })}{/if}</small>
          <b>{info.error || (info.update ? t('cloud.newerFrom', { device: info.update.deviceName || t('cloud.otherDevice') }) + (incoming ? ` · ${t('cloud.changesN', { n: incoming })}` : '') : checking ? t('cloud.checking') : t('cloud.nothingToReceive'))}</b></div>
        <button class="btn {info.update ? 'btn-primary' : 'btn-ghost'}" disabled={!!job || !info.update} onclick={() => receive('')}><i class="ti ti-arrow-left"></i> {t('cloud.receiveDown')}</button>
      </section>
    </div>

    {#if info.changes?.length}
      <h4>{t('cloud.notSent')} <span>{unsent}</span></h4>
      <ul class="rows">
        {#each info.changes as c (c.path)}
          {@const text = isTextFile(c.path) && c.action !== 'delete'}
          <li class={c.action}>
            <button type="button" disabled={!text} aria-expanded={text ? compared === c.path : undefined} onclick={() => (compared = compared === c.path ? '' : c.path)}>
              <i class="ti {CHANGE_ICONS[c.action]}"></i><span title={c.path}>{fileLabel(c.path)}</span>
              <small>{t('cloud.local.' + c.action)}{#if !c.path.startsWith('@')}{' · ' + formatBytes(c.size)}{/if}</small>
            </button>
            {#if compared === c.path}<FileDiff {account} {cloudId} kind={target.kind} id={target.id} path={c.path} before={c.action === 'add' ? '' : info.base ?? ''} after="local" />{/if}
          </li>
        {/each}
        {#if info.more}<li><small class="more">{t('cloud.andMore', { n: info.more })}</small></li>{/if}
      </ul>
    {/if}

    <h4>{t('cloud.contents')} <span>{t('cloud.totals', { n: total.files, size: formatBytes(total.bytes) })}</span>
      <button class="btn btn-ghost btn-sm" onclick={() => (tab = 'push')}><i class="ti ti-adjustments-horizontal"></i> {t('cloud.choose')}</button></h4>
    <ul class="tiles">
      {#each tiles as x (x.id)}
        <li><i class="ti {GROUP_ICONS[x.id]}"></i><span><b>{t('cloud.group.' + x.id)}</b><small>{t('cloud.filesN', { n: x.files })} · {formatBytes(x.bytes)}</small></span></li>
      {/each}
    </ul>

    {#if members.length}
      <h4>{t('cloud.members')} <span>{members.length}</span></h4>
      <ul class="rows">
        {#each members as m, n (m.id)}
          <li><div class="row"><i class="ti {n ? 'ti-versions' : 'ti-box'}"></i><span>{n ? variantName(m) : t('multi.main')}</span><small>{[m.meta?.mc, m.meta?.loader, formatBytes(m.size)].filter(Boolean).join(' · ')}</small></div></li>
        {/each}
      </ul>
    {/if}

    <div class="st-card actions">
      <div class="st-row">
        <div class="st-row-text"><div class="st-row-name">{t('cloud.separate')}</div><div class="st-row-hint">{t('cloud.separateHint')}</div></div>
        <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" disabled={!!job || !!entry?.busy} onclick={() => separate()}><i class="ti ti-copy-plus"></i> {t('cloud.createHere')}</button></div>
      </div>
      {#if info.undo}
        <div class="st-row">
          <div class="st-row-text"><div class="st-row-name">{t('cloud.undoRow')}</div><div class="st-row-hint">{formatDateTime(info.undo.at)}</div></div>
          <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" disabled={!!job} onclick={undo}><i class="ti ti-arrow-back-up"></i> {t('wb.undo')}</button></div>
        </div>
      {/if}
      <div class="st-row">
        <div class="st-row-text"><div class="st-row-name">{t('cloud.unlinkRow')}</div></div>
        <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" disabled={!!job} onclick={unlink}>{t('cloud.unlink')}</button></div>
      </div>
      <div class="st-row">
        <div class="st-row-text"><div class="st-row-name">{t('cloud.library')}</div></div>
        <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" onclick={openCloudLibrary}>{t('cloud.open')}</button></div>
      </div>
    </div>
  {/if}
</div>

<style>
  .cb { display: flex; flex-direction: column; gap: 14px; min-height: 100%; --pc: var(--orange); }
  .cb > :global(*) { flex: none; }
  header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin-bottom: 4px; }
  .back { width: 38px; height: 38px; flex: none; display: grid; place-items: center; border-radius: 12px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text-mute); font-size: 18px; cursor: pointer; }
  .back:hover { color: var(--text); background: var(--hover); }
  img, .ic { width: 46px; height: 46px; flex: none; border-radius: 12px; }
  .ic { display: grid; place-items: center; font-size: 23px; color: var(--orange); background: color-mix(in srgb, var(--orange) 13%, transparent); }
  .tt { flex: 1; min-width: 180px; }
  h2 { margin: 0; font: 800 18px/1.2 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tt p { margin: 4px 0 0; font-size: 12.5px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tabbar { margin: 0 !important; }
  .gap { flex: 1; }
  .center { display: flex; flex-direction: column; align-items: center; gap: 12px; margin: 0; padding: 50px 12px; font-size: 13px; color: var(--text-mute); }
  .big { font-size: 38px; }
  .job { display: flex; align-items: center; gap: 11px; padding: 11px 15px; border-radius: 13px; font-size: 13px; border: 1px solid color-mix(in srgb, var(--orange) 40%, transparent); background: color-mix(in srgb, var(--orange) 9%, transparent); }
  .job > i { font-size: 19px; color: var(--orange); }
  .flow { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .flow section { display: flex; flex-direction: column; align-items: flex-start; gap: 13px; padding: 18px; border: 1px solid var(--border); border-radius: 17px; background: var(--bg-card); }
  .flow section.hot { border-color: color-mix(in srgb, var(--orange) 55%, transparent); background: color-mix(in srgb, var(--orange) 7%, var(--bg-card)); }
  .flow section > i { font-size: 27px; color: var(--text-mute); }
  .flow .hot > i { color: var(--orange); }
  .flow div { flex: 1; display: flex; flex-direction: column; gap: 5px; }
  .flow b { font-size: 15px; overflow-wrap: anywhere; }
  .flow .btn { width: 100%; justify-content: center; }
  small { font-size: 12px; color: var(--text-mute); }
  h4 { display: flex; align-items: center; gap: 9px; margin: 8px 0 -6px; min-height: 30px; font-size: 13.5px; }
  h4 span { font-size: 12px; font-weight: 500; color: var(--text-mute); }
  h4 .btn { margin-left: auto; }
  ul { list-style: none; margin: 0; padding: 0; }
  .rows { max-height: 420px; overflow-y: auto; border: 1px solid var(--border); border-radius: 13px; background: var(--bg-card); }
  .rows li + li { border-top: 1px solid var(--border); }
  .rows button, .row { width: 100%; box-sizing: border-box; display: flex; align-items: center; gap: 10px; padding: 9px 14px; border: 0; background: none; color: var(--text); font: 500 12.5px var(--font-ui); text-align: left; }
  .rows button:not(:disabled) { cursor: pointer; }
  .rows button:not(:disabled):hover { background: var(--hover); }
  .rows span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rows .add i { color: var(--green); }
  .rows .update i { color: var(--yellow); }
  .rows .delete i { color: var(--red); }
  .more { display: block; padding: 9px 14px; }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 8px; }
  .tiles li { display: flex; align-items: center; gap: 11px; padding: 11px 13px; border: 1px solid var(--border); border-radius: 13px; background: var(--bg-card); }
  .tiles i { font-size: 20px; color: var(--orange); }
  .tiles span { display: flex; flex-direction: column; gap: 2px; }
  .tiles b { font-size: 12.5px; }
  .actions { margin: 6px 0 0; overflow: hidden; }
  .actions > :global(* + *) { border-top: 1px solid var(--border); }
  @media (max-width: 860px) { .flow { grid-template-columns: 1fr; } }
</style>
