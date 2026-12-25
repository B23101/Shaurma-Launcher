<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { formatBytes, formatDateTime } from '../ui/format'
  import type { BackupInfo, CloudKind, WorldCopyPreview } from '../types'

  let {
    kind, id, world, copy, taken, onclose, onchanged,
  }: {
    kind: CloudKind
    id: string
    world: string
    copy: BackupInfo
    /** Назви наявних світів — щоб новий світ не збігся з ними. */
    taken: string[]
    onclose: () => void
    onchanged: () => void
  } = $props()

  let preview = $state<WorldCopyPreview | null>(null)
  let failed = $state('')
  let asNew = $state(false)
  // svelte-ignore state_referenced_locally
  let newName = $state(freeName(world))
  let busy = $state(false)

  function freeName(base: string): string {
    const used = new Set(taken.map((n) => n.toLowerCase()))
    for (let i = 2; ; i++) {
      const name = `${base} (${i})`
      if (!used.has(name.toLowerCase())) return name
    }
  }

  const nameError = $derived(asNew && taken.some((n) => n.toLowerCase() === newName.trim().toLowerCase()) ? t('wb.nameTaken') : '')

  $effect(() => {
    App.InspectWorldCopy(kind, id, world, copy.id)
      .then((p) => (preview = p))
      .catch((e) => (failed = String(e?.message ?? e)))
  })

  async function restore() {
    busy = true
    try {
      const name = asNew ? newName.trim() : ''
      const result = await App.RestoreWorldCopy(kind, id, world, copy.id, name)
      const undo = result.undoId
      // Тост живе довше за вікно: після закриття пропси вже порожні.
      const at = { kind, id, world, refresh: onchanged }
      if (name) {
        toast(t('wb.restoredNew', { world: result.newName || name }), 'success')
      } else {
        toast(t('wb.restored', { world }), 'success', undo ? 15000 : 3500, undo ? {
          label: t('wb.undo'),
          onClick: () => {
            App.RestoreWorldCopy(at.kind, at.id, at.world, undo, '')
              .then(() => { toast(t('wb.undone'), 'success'); at.refresh() })
              .catch((e) => toast(String(e?.message ?? e), 'error', 6000))
          },
        } : undefined)
      }
      onchanged()
      onclose()
    } catch (e: any) {
      toast(String(e?.message ?? e), 'error', 6000)
    } finally {
      busy = false
    }
  }
</script>

<UiModal open title={t('wb.restoreTitle')} subtitle={formatDateTime(copy.created)} icon="ti-history" size="md" locked={busy} {onclose}>
  <div class="card">
    {#if preview?.icon}<img src={preview.icon} alt="" />{:else}<span class="ic"><i class="ti ti-map-2"></i></span>{/if}
    <div class="txt">
      <b>{preview?.levelName || world}</b>
      <span>
        {#if failed}{failed}
        {:else if !preview}{t('loading')}
        {:else}
          {#if preview.lastPlayed}{t('wb.lastPlayed', { date: formatDateTime(new Date(preview.lastPlayed).toISOString()) }) + ' · '}{/if}{formatBytes(preview.bytes)}
        {/if}
      </span>
    </div>
  </div>

  <div class="choices" role="radiogroup" aria-label={t('wb.restoreTitle')}>
    <button type="button" role="radio" aria-checked={!asNew} class="choice" class:on={!asNew} onclick={() => (asNew = false)}>
      <i class="ti {asNew ? 'ti-circle' : 'ti-circle-check-filled'}"></i>
      <span><b>{t('wb.replace')}</b><small>{t('wb.replaceHint')}</small></span>
    </button>
    <button type="button" role="radio" aria-checked={asNew} class="choice" class:on={asNew} onclick={() => (asNew = true)}>
      <i class="ti {asNew ? 'ti-circle-check-filled' : 'ti-circle'}"></i>
      <span><b>{t('wb.asNew')}</b><small>{t('wb.asNewHint')}</small></span>
    </button>
  </div>
  {#if asNew}
    <input class="name" bind:value={newName} maxlength="64" aria-label={t('wb.newName')} spellcheck="false" />
    {#if nameError}<small class="err">{nameError}</small>{/if}
  {/if}

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={busy}>{t('cancel')}</button>
    <button class="btn btn-primary" onclick={restore} disabled={busy || !!failed || (asNew && (!newName.trim() || !!nameError))}>
      <i class="ti {busy ? 'ti-loader spin' : 'ti-history'}"></i> {t('wb.restore')}
    </button>
  {/snippet}
</UiModal>

<style>
  .card { display: flex; align-items: center; gap: 12px; margin-bottom: 14px; }
  .card img, .ic { width: 52px; height: 52px; border-radius: 12px; flex: none; image-rendering: pixelated; }
  .ic { display: grid; place-items: center; font-size: 24px; background: var(--hover); color: var(--text-mute); }
  .txt { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .txt b { font-size: 15px; }
  .txt span { font-size: 12px; color: var(--text-mute); }
  .choices { display: flex; flex-direction: column; gap: 8px; }
  .choice {
    display: flex; gap: 10px; align-items: flex-start; text-align: left; padding: 11px 13px; cursor: pointer;
    border: 1px solid var(--border); border-radius: 12px; background: var(--bg-card); color: var(--text); font: inherit;
  }
  .choice.on { border-color: var(--orange); }
  .choice i { font-size: 17px; margin-top: 1px; color: var(--text-dim); }
  .choice.on i { color: var(--orange); }
  .choice span { display: flex; flex-direction: column; gap: 3px; }
  .choice small { font-size: 12px; color: var(--text-mute); }
  .name {
    width: 100%; box-sizing: border-box; margin-top: 10px; padding: 9px 11px; border-radius: 10px;
    border: 1px solid var(--border-hi); background: var(--bg-input); color: var(--text); font: inherit;
  }
  .err { display: block; margin-top: 6px; color: var(--red, #ef4444); font-size: 12px; }
</style>
