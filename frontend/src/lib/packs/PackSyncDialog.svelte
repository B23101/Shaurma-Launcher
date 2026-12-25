<script lang="ts">
  import { untrack } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import type { BuildView, SyncGroup } from '../types'
  import '../settings/settings.css'

  let { packId, builds, groups, current, onclose, onsave }: {
    packId: string
    builds: BuildView[]
    groups: SyncGroup[]
    current?: SyncGroup
    onclose: () => void
    onsave: (g: SyncGroup, source: string) => Promise<void>
  } = $props()

  const KINDS = ['options', 'keys', 'servers', 'resourcepacks', 'shaderpacks', 'datapacks', 'commands', 'hotbars', 'screenshots', 'configs']
  const start = untrack(() => $state.snapshot(current) as SyncGroup | undefined)
  let base = $state<SyncGroup | undefined>(start)
  let picked = $state<string[]>((start?.packs ?? []).filter((p) => p !== untrack(() => packId)))
  let kinds = $state<string[]>(start?.kinds ?? ['options', 'keys', 'servers'])
  let configs = $state<string[]>(start?.configs ?? [])
  let candidates = $state<string[]>([])
  let busy = $state(false)

  const list = $derived(builds.filter((b) => b.build.id !== packId))
  const joining = $derived(!!base && !base.packs.includes(packId))
  const wantsConfigs = $derived(kinds.includes('configs'))
  $effect(() => {
    if (!wantsConfigs) return
    App.GetSyncConfigCandidates([packId, ...picked]).then((c) => (candidates = c ?? [])).catch(() => (candidates = []))
  })
  const files = $derived([...new Set([...configs, ...candidates])].sort())
  const toggle = (l: string[], v: string) => (l.includes(v) ? l.filter((x) => x !== v) : [...l, v])

  /** Якщо вибрана збірка вже з кимось синхронізується, ця приєднується до них з тими самими параметрами. */
  function pick(id: string) {
    const g = groups.find((x) => x.packs.includes(id))
    if (!base && g && !picked.includes(id)) {
      base = $state.snapshot(g) as SyncGroup
      picked = [...new Set([...picked, ...g.packs])]
      kinds = [...g.kinds]
      configs = [...(g.configs ?? [])]
      return
    }
    picked = toggle(picked, id)
    if (joining && !picked.length) base = undefined
  }

  async function save() {
    if (busy || !picked.length || !kinds.length) return
    busy = true
    const packs = [packId, ...picked]
    const name = packs.map((id) => builds.find((b) => b.build.id === id)?.build.name ?? id).join(', ').slice(0, 60)
    try { await onsave({ id: base?.id ?? `g${Date.now().toString(36)}`, name, kinds: [...kinds], packs, configs: [...configs] }, base ? '' : packId) } finally { busy = false }
  }
</script>

<UiModal open size="lg" title={t('psync.title')} icon="ti-arrows-exchange" locked={busy} {onclose}>
  <div class="pe-label">{t('psync.packs')}</div>
  <div class="pe-list">
    {#each list as b (b.build.id)}
      <label class="pe-item">
        <input type="checkbox" checked={picked.includes(b.build.id)} onchange={() => pick(b.build.id)} />
        <span class="pe-n">{b.build.name}</span>
        <span class="pe-mute">{b.build.mcVersion}</span>
      </label>
    {/each}
  </div>
  {#if picked.length && (joining || !base)}
    <p class="pe-from"><i class="ti ti-info-circle" aria-hidden="true"></i> {joining ? t('psync.joins') : t('psync.starts')}</p>
  {/if}

  <div class="pe-label">{t('psync.what')}</div>
  <div class="pe-kinds">
    {#each KINDS as k (k)}
      <label class="pe-item"><input type="checkbox" checked={kinds.includes(k)} onchange={() => (kinds = toggle(kinds, k))} /><span class="pe-n">{t('psync.k.' + k)}</span></label>
    {/each}
  </div>

  {#if wantsConfigs}
    <div class="pe-label">{t('psync.configs')}</div>
    <p class="pe-mute">{t('psync.configsHint')}</p>
    <div class="pe-list">
      {#each files as c (c)}
        <label class="pe-item"><input type="checkbox" checked={configs.includes(c)} onchange={() => (configs = toggle(configs, c))} /><span class="pe-n mono">{c.replace(/^config\//, '')}</span></label>
      {:else}
        <div class="st-empty">{t('psync.noConfigs')}</div>
      {/each}
    </div>
  {/if}

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={busy}>{t('cancel')}</button>
    <button class="btn btn-primary" onclick={save} disabled={busy || !picked.length || !kinds.length}>{t('mg.save')}</button>
  {/snippet}
</UiModal>

<style>
  .pe-label { display: block; margin: 16px 0 7px; font-size: 13px; font-weight: 700; }
  .pe-label:first-child { margin-top: 0; }
  .pe-list { max-height: 210px; overflow: auto; border: 1px solid var(--border); border-radius: 12px; }
  .pe-kinds { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); }
  .pe-item { display: flex; align-items: center; gap: 10px; padding: 8px 12px; font-size: 13.5px; cursor: pointer; border-radius: 9px; }
  .pe-item:hover { background: var(--hover); }
  .pe-item input { width: 16px; height: 16px; accent-color: var(--orange); flex: none; }
  .pe-n { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pe-mute { color: var(--text-mute); font-size: 12.5px; margin: 0 0 8px; }
  .pe-item .pe-mute { margin: 0; }
  .pe-from { margin: 9px 0 0; font-size: 13px; color: var(--text-dim); }
  .mono { font-family: var(--font-mono); font-size: 12px; }
</style>
