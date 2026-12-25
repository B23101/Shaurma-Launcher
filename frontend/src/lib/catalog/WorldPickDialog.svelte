<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  // Datapack target: pick worlds of a pack (saves/<world>/datapacks) and/or the pack-wide datapacks folder.
  import { t } from '../i18n.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import UiModal from '../ui/UiModal.svelte'

  let {
    packId,
    title,
    subtitle = '',
    oninstall,
    onclose,
  } = $props<{
    packId: string
    title: string
    subtitle?: string
    // Resolves when the install is done; the dialog then closes itself through onclose.
    oninstall: (worlds: string[], global: boolean) => Promise<void>
    onclose: () => void
  }>()

  let worlds = $state<string[]>([])
  let selected = $state<string[]>([])
  let global = $state(false)
  let loading = $state(true)
  let busy = $state(false)

  $effect(() => {
    const id = packId
    loading = true
    worlds = []
    selected = []
    App.ListInstanceWorlds(id)
      .then(list => { if (id === packId) worlds = list ?? [] })
      .catch((e: any) => toast(t('error.withMessage', { message: e }), 'error'))
      .finally(() => { if (id === packId) loading = false })
  })

  // 1 світ / 2–4 світи / 5+ світів (as in Ukrainian plural rules; English strings use the same keys).
  function installLabel(n: number): string {
    if (global) return n ? t('browser.world.installGlobalAndWorlds') : t('browser.world.installGlobalBtn')
    if (n <= 1) return t('browser.world.installBtn')
    const mod10 = n % 10
    const mod100 = n % 100
    if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return t('browser.world.installBtnPlural2', { n })
    return t('browser.world.installBtnPlural5', { n })
  }

  async function install() {
    if (busy || (!selected.length && !global)) return
    busy = true
    try {
      await oninstall([...selected], global)
      onclose()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      busy = false
    }
  }
</script>

<UiModal open={true} {title} {subtitle} icon="ti-world" color="var(--tb-c, var(--orange))" width="480px" {onclose}>
  {#if loading}
    <SkeletonRows count={4} height={60} />
  {:else if worlds.length === 0}
    <div class="wp-state">
      <i class="ti ti-world-off"></i>
      <div class="wp-state-t">{t('browser.world.noWorlds')}</div>
      <div class="wp-state-s">{t('browser.world.noWorldsHint')}</div>
    </div>
  {:else}
    <div class="wp-bar">
      <span class="wp-count">{t('browser.world.selected', { n: selected.length, total: worlds.length })}</span>
      <div class="wp-quick">
        <button class="btn btn-ghost btn-sm" onclick={() => (selected = [...worlds])} disabled={selected.length === worlds.length}>{t('browser.world.selectAll')}</button>
        <button class="btn btn-ghost btn-sm" onclick={() => (selected = [])} disabled={selected.length === 0}>{t('browser.world.selectNone')}</button>
      </div>
    </div>
    <div class="wp-list">
      {#each worlds as w (w)}
        <label class="wp-row">
          <input type="checkbox" bind:group={selected} value={w} />
          <i class="ti ti-world"></i>
          <span>{w}</span>
        </label>
      {/each}
    </div>
  {/if}
  <label class="wp-global">
    <input type="checkbox" bind:checked={global} />
    <i class="ti ti-folder-data"></i>
    <span>{t('browser.world.installGlobal')}</span>
  </label>
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose}>{t('browser.alreadyInstalled.cancel')}</button>
    <button class="btn btn-primary" onclick={install} disabled={(!selected.length && !global) || busy || loading}>
      {#if busy}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-download"></i>{/if}
      {installLabel(selected.length)}
    </button>
  {/snippet}
</UiModal>

<style>
  .wp-state {
    display: flex; flex-direction: column; align-items: center; gap: 6px;
    padding: 26px 16px; text-align: center; color: var(--text-mute);
  }
  .wp-state > i { font-size: 26px; color: var(--border-hi); }
  .wp-state-t { font: 700 13px/1.3 var(--font-ui); color: var(--text); }
  .wp-state-s { font-size: 12px; line-height: 1.45; max-width: 340px; }
  .wp-bar { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 8px; }
  .wp-count { font: 600 11.5px/1 var(--font-mono); color: var(--text-mute); }
  .wp-quick { display: flex; gap: 6px; }
  .wp-list {
    display: flex; flex-direction: column; gap: 4px;
    max-height: 300px; overflow-y: auto;
    padding: 4px; border: 1px solid var(--border); border-radius: 12px;
  }
  .wp-row {
    display: flex; align-items: center; gap: 9px;
    padding: 9px 11px; border: 1px solid transparent; border-radius: 9px;
    background: var(--bg-input); font-size: 12.5px; cursor: pointer;
    transition: border-color .15s ease, background-color .15s ease;
  }
  .wp-row:hover { border-color: var(--border-hi); }
  .wp-row:has(input:checked) { border-color: rgba(var(--orange-rgb), .5); background: rgba(var(--orange-rgb), .08); }
  .wp-row i { color: var(--text-mute); font-size: 15px; }
  .wp-row span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .wp-global {
    display: flex; align-items: center; gap: 9px;
    margin-top: 10px; padding: 10px 12px;
    background: var(--hover); border: 1px solid var(--border); border-radius: 12px; cursor: pointer;
    font: 650 12px/1.3 var(--font-ui); color: var(--text-mute);
    transition: border-color .15s ease, background-color .15s ease;
  }
  .wp-global:hover { border-color: rgba(var(--orange-rgb), .5); }
  .wp-global i { color: var(--orange); font-size: 14px; }
</style>
