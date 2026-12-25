<script lang="ts">
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { formatDateTime } from '../ui/format'
  import { tip as launcherTip } from '../friends/tooltip'
  import UiModal from '../ui/UiModal.svelte'
  import PackSyncDialog from './PackSyncDialog.svelte'
  import type { BuildView, SyncEntry, SyncGroup } from '../types'

  let { packId }: { packId: string } = $props()

  let groups = $state<SyncGroup[]>([])
  let builds = $state<BuildView[]>([])
  let editing = $state(false)
  let histOpen = $state(false)
  let history = $state<SyncEntry[] | null>(null)

  const fail = (e: unknown) => toast(String((e as Error)?.message ?? e), 'error', 8000)
  const load = () => App.GetSyncGroups().then((g) => (groups = g ?? [])).catch(fail)
  $effect(() => {
    void packId
    void load()
    // Варіанти беруть усе від головної збірки, тому окремо не синхронізуються.
    App.GetBuilds().then((b) => (builds = (b ?? []).filter((x) => x.installed && (!x.build.group || x.build.group === x.build.id)))).catch(fail)
    return on('packsync:changed', () => { void load(); if (histOpen) void openHistory() })
  })

  const group = $derived(groups.find((g) => g.packs.includes(packId)))
  const others = $derived((group?.packs ?? []).filter((p) => p !== packId))
  const available = $derived(builds.some((b) => b.build.id === packId) && builds.length > 1)
  const nameOf = (id: string) => builds.find((b) => b.build.id === id)?.build.name ?? id

  /** Записує групу; решта груп без цих збірок, а групи з однією збіркою зникають. */
  async function store(g: SyncGroup | null, source: string) {
    const rest = groups
      .filter((x) => x.id !== (g ?? group)?.id)
      .map((x) => ({ ...x, packs: x.packs.filter((p) => !g?.packs.includes(p)) }))
    const left = g ?? (group && { ...group, packs: others })
    groups = await App.SaveSyncGroups([...rest, ...(left ? [left] : [])].filter((x) => x.packs.length > 1), source)
  }
  async function save(g: SyncGroup, source: string) {
    try {
      await store(g, source)
      editing = false
      toast(t('psync.saved'), 'success')
    } catch (e) { fail(e) }
  }
  async function stop() {
    if (!(await confirmDialog(t('psync.stopTitle'), t('psync.stopText'), { confirmLabel: t('psync.stop'), cancelLabel: t('cancel') }))) return
    try { await store(null, '') } catch (e) { fail(e) }
  }
  async function openHistory() {
    if (!group) return
    if (!histOpen) history = null
    histOpen = true
    try { history = (await App.GetSyncHistory(group.id)) ?? [] } catch (e) { history = []; fail(e) }
  }
  async function undo(h: SyncEntry) {
    if (!group) return
    try { await App.UndoSync(group.id, h.rev); toast(t('psync.undone'), 'success', 6000) } catch (e) { fail(e) }
  }

  const act = { add: '+', change: '~', remove: '−' } as Record<string, string>
  const itemName = (c: { kind: string; item: string }) => (c.kind === 'keys' ? c.item.replace(/^key\./, '') : c.kind === 'commands' ? '' : c.item)
</script>

{#if available || group}
  <div class="st-row">
    <div class="st-row-text">
      <div class="st-row-name">{t('psync.title')}</div>
      <div class="st-row-hint">{group ? others.map(nameOf).join(', ') : t('psync.titleHint')}</div>
      {#if group}<div class="ps-kinds">{#each group.kinds as k (k)}<span class="st-tag">{t('psync.k.' + k)}</span>{/each}</div>{/if}
    </div>
    <div class="st-row-ctl">
      {#if group}
        <button type="button" class="st-iconbtn" aria-label={t('psync.history')} use:launcherTip={t('psync.history')} onclick={openHistory}><i class="ti ti-history"></i></button>
        <button type="button" class="st-iconbtn danger" aria-label={t('psync.stop')} use:launcherTip={t('psync.stop')} onclick={stop}><i class="ti ti-unlink"></i></button>
      {/if}
      <button type="button" class="btn btn-ghost btn-sm" onclick={() => (editing = true)}><i class="ti ti-arrows-exchange"></i> {group ? t('psync.change') : t('psync.pick')}</button>
    </div>
  </div>
{/if}

{#if editing}
  <PackSyncDialog {packId} {builds} {groups} current={group} onclose={() => (editing = false)} onsave={save} />
{/if}

{#if histOpen}
  <UiModal open size="lg" title={t('psync.history')} icon="ti-history" onclose={() => (histOpen = false)}>
    {#if !history}
      <div class="st-empty"><i class="ti ti-loader-2 spin"></i></div>
    {:else if !history.length}
      <div class="st-empty">{t('psync.noHistory')}</div>
    {:else}
      <ul class="ps-hist">
        {#each history as h (h.rev)}
          <li>
            <div class="ps-h">
              <b>{h.undo ? t('psync.wasUndo') : h.packName || h.packId}</b>
              <span>{formatDateTime(new Date(h.at).toISOString())}</span>
              <button type="button" class="btn btn-ghost btn-sm" onclick={() => undo(h)}><i class="ti ti-arrow-back-up"></i> {t('psync.undo')}</button>
            </div>
            <p>
              {#each h.changes.slice(0, 8) as c (c.kind + c.item)}<span class="ps-c {c.action}">{act[c.action]} {t('psync.k.' + c.kind)}{itemName(c) ? ': ' + itemName(c) : ''}</span>{/each}
              {#if h.total > 8}<span class="ps-c">+{h.total - 8}</span>{/if}
            </p>
          </li>
        {/each}
      </ul>
    {/if}
  </UiModal>
{/if}

<style>
  .ps-kinds { display: flex; flex-wrap: wrap; gap: 5px; margin-top: 7px; }
  .ps-hist { list-style: none; margin: 0; padding: 0; }
  .ps-hist li { padding: 11px 0; }
  .ps-hist li + li { border-top: 1px solid var(--border); }
  .ps-h { display: flex; align-items: center; gap: 10px; font-size: 13.5px; }
  .ps-h span { flex: 1; color: var(--text-mute); font-size: 12.5px; }
  .ps-hist p { display: flex; flex-wrap: wrap; gap: 5px 12px; margin: 6px 0 0; font-size: 12.5px; }
  .ps-c { color: var(--text-mute); overflow-wrap: anywhere; }
  .ps-c.add { color: var(--green); }
  .ps-c.remove { color: var(--red); }
</style>
