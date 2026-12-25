<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { onMount } from 'svelte'
  import GroupBox from './GroupBox.svelte'
  import FileDiff from './FileDiff.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { formatAgo, formatBytes, formatBytesOrEmpty, formatDateTime } from '../ui/format'
  import { combine, fileLabel, groupOf, GROUP_ICONS, FILE_GROUPS, isTextFile, type GroupId } from './selection'
  import { applyCloud, type CloudTarget } from './cloudStore.svelte'
  import type { CloudChange, CloudReviewView } from '../types'

  // Що зміниться на цьому ПК. Змінене на обох ПК гравець вирішує сам: своє, з хмари або обидва.
  let {
    target, account, cloudId, snapshot = '', restore = false, onclose, onstarted,
  }: {
    target: CloudTarget
    account: string
    cloudId: string
    /** Порожньо — найновіша версія. */
    snapshot?: string
    /** Повернути саме той стан, без злиття. */
    restore?: boolean
    onclose: () => void
    /** Отримання пішло у фон. */
    onstarted: () => void
  } = $props()

  type Pick = 'take' | 'keep' | 'both'
  let view = $state.raw<CloudReviewView | null>(null)
  let failed = $state('')
  let picked = $state<Record<string, Pick>>({})
  let open = $state<Partial<Record<GroupId, boolean>>>({})
  let compared = $state('')

  const changes = $derived(view?.changes ?? [])
  const order: GroupId[] = ['settings', 'look', ...FILE_GROUPS]
  const groups = $derived(order.map((id) => ({ id, list: changes.filter((c) => groupOf(c.path) === id) })).filter((g) => g.list.length > 0))
  const chosen = $derived(changes.filter((c) => picked[c.path] !== 'keep'))
  const conflicts = $derived(changes.filter((c) => c.conflict).length)

  const boxState = (list: CloudChange[]) => combine(list.map((c) => (picked[c.path] !== 'keep' ? 'checked' : 'unchecked')))
  const base = (path: string) => path.slice(path.lastIndexOf('/') + 1)

  function toggleGroup(list: CloudChange[]) {
    const on = boxState(list) !== 'checked'
    for (const c of list) picked[c.path] = !on ? 'keep' : c.mergeable ? 'both' : 'take'
  }

  onMount(() => {
    App.CloudReview(target.kind, target.id, snapshot, restore)
      .then((v) => {
        // Своя версія не зникає, поки гравець сам не вирішить.
        for (const c of v.changes ?? []) picked[c.path] = !c.conflict ? 'take' : c.mergeable ? 'both' : 'keep'
        view = v
      })
      .catch((e) => (failed = String(e?.message ?? e)))
  })

  function apply() {
    if (!view) return
    const paths = (p: Pick) => changes.filter((c) => picked[c.path] === p).map((c) => c.path)
    void applyCloud(target, view.snapshot, view.restore, paths('take'), paths('both'))
    onstarted()
  }
</script>

{#if failed}
  <p class="center">{failed}</p>
{:else if !view}
  <SkeletonRows count={6} height={48} icon={24} label={t('cloud.comparing')} />
{:else if changes.length === 0}
  <p class="center"><i class="ti ti-circle-check big"></i> {t('cloud.noChanges')}</p>
{:else}
  <div class="from">
    <i class="ti {view.restore ? 'ti-history' : view.merge ? 'ti-git-merge' : 'ti-arrow-down'}"></i>
    <div>
      <b>{view.restore ? t('cloud.restoreTitle', { date: formatDateTime(view.at) }) : t(view.merge ? 'cloud.mergeFrom' : 'cloud.reviewFrom', { device: view.deviceName || t('cloud.otherDevice'), ago: formatAgo(view.at) })}</b>
      <small>{t(view.restore ? 'cloud.restoreHint' : conflicts ? 'cloud.conflictHint' : 'cloud.receiveHint')}</small>
    </div>
  </div>
  <ul class="groups">
    {#each groups as g (g.id)}
      {@const clash = g.list.filter((c) => c.conflict).length}
      <li>
        <div class="group">
          <GroupBox state={boxState(g.list)} label={t('cloud.group.' + g.id)} onclick={() => toggleGroup(g.list)} />
          <button type="button" class="g-main" onclick={() => (open[g.id] = !(open[g.id] ?? clash > 0))} aria-expanded={open[g.id] ?? clash > 0}>
            <i class="ti {GROUP_ICONS[g.id]}"></i>
            <b>{t('cloud.group.' + g.id)}</b>
            <span class="count">{g.list.filter((c) => picked[c.path] !== 'keep').length} / {g.list.length}</span>
            {#if clash}<span class="tag warn">{t('cloud.conflicts', { n: clash })}</span>{/if}
            <i class="ti ti-chevron-right chev" class:turned={open[g.id] ?? clash > 0}></i>
          </button>
        </div>
        {#if open[g.id] ?? clash > 0}
          <ul class="files">
            {#each g.list as c (c.path)}
              <li>
                <div class="file">
                  {#if !c.conflict}
                    <input type="checkbox" aria-label={fileLabel(c.path)} checked={picked[c.path] !== 'keep'} onchange={(e) => (picked[c.path] = e.currentTarget.checked ? 'take' : 'keep')} />
                  {/if}
                  <span class="path" title={c.path}>{#if c.replaces}<s>{base(c.replaces)}</s> → {base(c.path)}{:else}{fileLabel(c.path)}{/if}</span>
                  {#if c.conflict}<span class="tag warn">{t(c.removed ? 'cloud.removedHere' : 'cloud.changedHere')}</span>{/if}
                  <span class="tag {c.action}">{t('cloud.action.' + c.action)}</span>
                  <span class="size">{formatBytesOrEmpty(c.size)}</span>
                  {#if isTextFile(c.path)}
                    <button class="btn btn-ghost btn-sm" aria-expanded={compared === c.path} onclick={() => (compared = compared === c.path ? '' : c.path)}>{t('cloud.showDiff')}</button>
                  {/if}
                  {#if c.conflict}
                    <span class="seg" role="group" aria-label={fileLabel(c.path)}>
                      {#each (c.mergeable ? ['keep', 'both', 'take'] : ['keep', 'take']) as Pick[] as p (p)}
                        <button type="button" class:on={picked[c.path] === p} aria-pressed={picked[c.path] === p} onclick={() => (picked[c.path] = p)}>{t('cloud.pick.' + p)}</button>
                      {/each}
                    </span>
                  {/if}
                </div>
                {#if compared === c.path}
                  <FileDiff {account} {cloudId} kind={target.kind} id={target.id} path={c.path} before="local" after={c.action === 'delete' ? '' : view.snapshot} />
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ul>
  <div class="create-footer">
    <span class="sum">{t('cloud.selected', { n: chosen.length, size: formatBytes(chosen.reduce((s, c) => s + (c.action === 'delete' ? 0 : c.size), 0)) })}</span>
    <button class="btn btn-ghost" onclick={onclose}>{t('cancel')}</button>
    <button class="btn btn-primary" onclick={apply} disabled={view.restore && chosen.length === 0}>
      <i class="ti {view.restore ? 'ti-history' : view.merge ? 'ti-git-merge' : 'ti-arrow-down'}"></i>
      {t(view.restore ? 'wb.restore' : chosen.length === 0 ? 'cloud.keepAllMine' : view.merge ? 'cloud.merge' : 'cloud.receiveDown')}
    </button>
  </div>
{/if}

<style>
  .center { display: flex; flex-direction: column; align-items: center; gap: 10px; margin: 0; padding: 50px 10px; font-size: 13px; color: var(--text-mute); }
  .big { font-size: 34px; color: var(--green); }
  .from { display: flex; align-items: center; gap: 13px; margin-bottom: 14px; }
  .from > i { width: 42px; height: 42px; flex: none; display: grid; place-items: center; border-radius: 12px; font-size: 21px; color: var(--orange); background: color-mix(in srgb, var(--orange) 14%, transparent); }
  .from div { display: flex; flex-direction: column; gap: 3px; }
  .from b { font-size: 14.5px; }
  .from small { font-size: 12px; color: var(--text-mute); }
  .groups, .files { list-style: none; margin: 0; padding: 0; }
  .groups { display: flex; flex-direction: column; gap: 7px; }
  .groups > li { border: 1px solid var(--border); border-radius: 13px; background: var(--bg-card); overflow: hidden; }
  .group { display: flex; align-items: center; gap: 10px; padding-left: 14px; }
  .g-main { flex: 1; display: flex; align-items: center; gap: 10px; padding: 12px 14px 12px 0; border: 0; background: none; color: var(--text); font: inherit; cursor: pointer; text-align: left; }
  .g-main b { font-size: 13px; }
  .count { font-size: 12px; color: var(--text-mute); }
  .chev { margin-left: auto; transition: transform .18s; }
  .chev.turned { transform: rotate(90deg); }
  .files > li { border-top: 1px solid var(--border); }
  .file { display: flex; align-items: center; flex-wrap: wrap; gap: 9px; min-height: 42px; padding: 4px 14px; font-size: 12.5px; }
  .path { flex: 1; min-width: 180px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .path s { color: var(--text-mute); }
  .tag { flex: none; padding: 2px 8px; border-radius: 999px; font-size: var(--fs-min); background: var(--hover); color: var(--text-mute); }
  .tag.add { color: var(--green); }
  .tag.delete { color: var(--red); }
  .tag.warn { color: var(--yellow); background: color-mix(in srgb, var(--yellow) 13%, transparent); }
  .size { flex: none; min-width: 58px; text-align: right; font-size: var(--fs-min); color: var(--text-dim); }
  .seg { display: flex; gap: 2px; padding: 3px; border-radius: 10px; background: var(--bg-input); border: 1px solid var(--border); }
  .seg button { padding: 5px 10px; border: 0; border-radius: 7px; background: none; color: var(--text-mute); font: 600 11.5px var(--font-ui); cursor: pointer; }
  .seg button.on { background: var(--orange); color: #fff; }
  .seg button:focus-visible { outline: 2px solid var(--orange); outline-offset: 1px; }
  .create-footer { margin-top: 18px; }
  .sum { margin-right: auto; font-size: 12px; color: var(--text-mute); }
</style>
