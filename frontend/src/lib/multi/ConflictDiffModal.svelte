<script lang="ts">
  import './multi.css'
  import { onMount } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { errText } from './variantSel'
  import type { ConflictRow, MultiView } from '../types'

  let { view, path, onclose, onchanged }:
    { view: MultiView; path: string; onclose: () => void; onchanged: () => Promise<void> } = $props()

  let rows = $state<ConflictRow[]>([])
  let picks = $state<Record<string, string>>({})
  let working = $state(false)
  let loaded = $state(false)

  const sides = $derived([...new Set(rows.flatMap((r) => Object.keys(r.values)))])
  const solved = $derived(rows.filter((r) => picks[r.key] !== undefined).length)
  const nameOf = (id: string) => {
    if (id === '*') return t('multi.sharedValue')
    const v = view.variants.find((x) => x.id === id)
    return v ? v.label || (v.root ? t('multi.main') : v.name) : id
  }

  onMount(() => {
    App.GetConflictDiff(view.root, path)
      .then((r) => { rows = r ?? []; loaded = true })
      .catch((e) => { toast(errText(e), 'error', 6000); onclose() })
  })

  function pickAll(side: string) {
    for (const r of rows) if (side in r.values) picks[r.key] = side
  }

  function onKey(e: KeyboardEvent) {
    const cell = (e.target as HTMLElement).closest<HTMLElement>('.mv-cell')
    if (!cell) return
    const row = Number(cell.dataset.row), col = Number(cell.dataset.col)
    const move: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] }
    const d = move[e.key]
    if (!d) return
    e.preventDefault()
    ;(e.currentTarget as HTMLElement).querySelector<HTMLElement>(`[data-row="${row + d[0]}"][data-col="${col + d[1]}"]`)?.focus()
  }

  async function apply() {
    working = true
    try {
      await App.ResolveConflict(view.root, path, $state.snapshot(picks))
      await onchanged()
      toast(t('multi.applied'), 'success', 8000, {
        label: t('multi.undo'),
        onClick: () => void App.UndoSharedChange(view.root, path).then(onchanged).catch((e) => toast(errText(e), 'error', 6000)),
      })
      onclose()
    } catch (e) { toast(errText(e), 'error', 6000) }
    working = false
  }
</script>

<UiModal open title={path} subtitle={t('multi.solved', { n: solved, total: rows.length })} icon="ti-git-compare" size="xl" locked={working} {onclose}>
  <div class="mv-checks" style="padding-left:0">
    {#each sides as s}
      <button class="btn btn-ghost btn-sm" onclick={() => pickAll(s)}>{t('multi.allAs', { name: nameOf(s) })}</button>
    {/each}
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <table class="mv-diff" onkeydown={onKey}>
    <thead><tr><th>{t('multi.param')}</th>{#each sides as s}<th>{nameOf(s)}</th>{/each}</tr></thead>
    <tbody>
      {#each rows as r, i (r.key)}
        <tr>
          <td>{r.key || t('multi.wholeFile')}</td>
          {#each sides as s, j}
            <td>
              {#if s in r.values}
                <button type="button" class="mv-cell" class:dim={picks[r.key] !== undefined && picks[r.key] !== s}
                        aria-pressed={picks[r.key] === s} aria-label="{nameOf(s)}: {r.values[s].slice(0, 80)}"
                        data-row={i} data-col={j} onclick={() => (picks[r.key] = s)}>{r.values[s] || '—'}</button>
              {/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
  {#if loaded && !rows.length}<p>{t('multi.noConflicts')}</p>{/if}

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={working}>{t('cancel')}</button>
    <button class="btn btn-primary" onclick={apply} disabled={working || !rows.length || solved < rows.length}>{t('multi.apply')}</button>
  {/snippet}
</UiModal>
