<script lang="ts">
  import { onMount } from 'svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { formatAgo, formatCount, formatDateTime } from '../ui/format'
  import EmptyState from '../ui/EmptyState.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, UndoPoint } from './types'

  let { kind, id, world, busy, onedited }: { kind: CloudKind; id: string; world: string; busy: boolean; onedited: () => void } = $props()
  let list = $state.raw<UndoPoint[] | null>(null)
  let working = $state(false)

  async function load() { try { list = (await App.WorldUndoList(kind, id, world)) ?? [] } catch (e) { list = []; toast(errText(e), 'error', 6000) } }
  onMount(() => { void load(); return on('world:edited', (e: any) => { if (e?.id === id && e?.world === world) void load() }) })

  const icon = (op: string) => op.startsWith('player') ? 'ti-user' : op.endsWith('biome') ? 'ti-trees' : op.endsWith('delete') ? 'ti-refresh-dot' : op.endsWith('clear') ? 'ti-wind' : op.endsWith('swap') ? 'ti-arrows-exchange' : op === 'blocks' ? 'ti-replace' : op === 'nbt' ? 'ti-braces' : 'ti-adjustments'
  const details = (p: UndoPoint) => p.op === 'player' || p.op === 'player-items' || p.op === 'player-delete' ? p.args?.name ?? '' : p.op === 'player-move' ? `${p.args?.name ?? ''} → ${p.args?.x}, ${p.args?.z}` : p.op === 'blocks' ? t('wm.h.blocks', { n: formatCount(p.blocks) }) : p.op === 'nbt' ? p.args?.file ?? '' : p.op === 'settings' ? t('wm.h.fields', { n: p.args?.n ?? '' }) : t('wm.h.chunks', { n: formatCount(p.chunks) })

  async function undo(p: UndoPoint) {
    if (!(await confirmDialog(t('wm.undoTitle'), t(p.played ? 'wm.undoPlayed' : 'wm.undoMsg', { date: formatDateTime(p.at) }), { confirmLabel: t('wm.undoGo'), cancelLabel: t('cancel'), danger: p.played }))) return
    working = true
    try { await App.WorldUndo(kind, id, world, p.id, p.played); toast(t('wm.undone'), 'success'); onedited(); await load() }
    catch (e) { toast(errText(e), 'error', 8000) }
    finally { working = false }
  }
</script>

<div class="wh">
  {#if list?.length === 0}<EmptyState icon="ti-history" title={t('wm.noEdits')} hint={t('wm.noEditsHint')} />
  {:else}
    <p>{t('wm.historyHint')}</p>
    <ol>
      {#each list ?? [] as p, i (p.id)}
        <li>
          <span class="ic"><i class="ti {icon(p.op)}"></i></span>
          <div><b>{t('wm.op.' + p.op)}</b><span>{formatAgo(p.at)} · {details(p)}{#if p.played} · <em>{t('wm.playedSince')}</em>{/if}</span></div>
          {#if i === 0}<button class="btn btn-ghost btn-sm" disabled={busy || working} onclick={() => undo(p)}><i class="ti {working ? 'ti-loader spin' : 'ti-arrow-back-up'}"></i> {t('wm.undoGo')}</button>{/if}
        </li>
      {/each}
    </ol>
  {/if}
</div>

<style>
  .wh { flex: 1; min-height: 0; overflow-y: auto; }
  p { margin: 0 0 12px; font-size: 13px; color: var(--text-mute); }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; align-items: center; gap: 12px; padding: 12px 14px; border: 1px solid var(--border); border-radius: 14px; background: var(--bg-card); }
  li div { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  li b { font-size: 13.5px; }
  li div span { font-size: 12px; color: var(--text-mute); }
  em { color: var(--yellow); font-style: normal; }
  .ic { width: 38px; height: 38px; flex: none; display: grid; place-items: center; border-radius: 11px; font-size: 18px; color: var(--orange); background: color-mix(in srgb, var(--orange) 13%, transparent); }
</style>
