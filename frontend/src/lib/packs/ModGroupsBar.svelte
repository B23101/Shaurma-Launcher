<script lang="ts">
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import UiModal from '../ui/UiModal.svelte'
  import type { ModEntry, ModGroup } from '../types'
  import { modKey } from './modGroups'

  let {
    packId, mods, groups = $bindable<ModGroup[]>([]), active = $bindable(''),
    selected, onAssigned, onToggle, busy = false,
  }: {
    packId: string
    mods: ModEntry[]
    groups?: ModGroup[]
    active?: string
    selected: Set<string>
    onAssigned: () => void
    onToggle: (files: string[], enable: boolean) => void
    busy?: boolean
  } = $props()

  const COLORS = ['#ff8a00', '#9d7cff', '#10b981', '#3b82f6', '#f43f5e', '#eab308']

  $effect(() => {
    const id = packId
    active = ''
    App.GetModGroups(id).then((g) => { if (id === packId) groups = g ?? [] }).catch(() => (groups = []))
  })

  const byGroup = $derived.by(() => {
    const owner = new Map(groups.flatMap((g) => g.mods.map((m) => [m, g.id] as const)))
    const out: Record<string, ModEntry[]> = {}
    for (const m of mods) (out[owner.get(modKey(m)) ?? ''] ??= []).push(m)
    return out
  })
  const cur = $derived(groups.find((g) => g.id === active))
  const curMods = $derived(cur ? byGroup[cur.id] ?? [] : [])
  const allOn = $derived(curMods.length > 0 && curMods.every((m) => m.enabled))

  async function save(next: ModGroup[]): Promise<boolean> {
    try { groups = await App.SaveModGroups(packId, next); return true } catch (e) { toast(String(e), 'error'); return false }
  }

  let edit = $state<{ id: string; name: string; color: string; keys?: string[] } | null>(null)
  const openNew = (keys?: string[]) => (edit = { id: '', name: '', color: COLORS[groups.length % COLORS.length], keys })
  const selectedKeys = () => mods.filter((m) => selected.has(m.fileName)).map(modKey)

  async function submit() {
    if (!edit?.name.trim()) return
    const e = edit
    const keys = e.id ? [] : e.keys ?? selectedKeys()
    const rest = groups.map((g) => ({ ...g, mods: g.mods.filter((m) => !keys.includes(m)) }))
    const id = e.id || `g${Date.now().toString(36)}`
    const next = e.id ? rest.map((g) => (g.id === id ? { ...g, name: e.name, color: e.color } : g)) : [...rest, { id, name: e.name, color: e.color, mods: keys }]
    if (await save(next)) {
      edit = null
      // Додали один мод із меню рядка — фільтр і вибір не чіпаємо.
      if (!e.keys) {
        active = id
        if (keys.length) onAssigned()
      }
    }
  }

  /** Мод належить лише одній групі: з решти його прибираємо. groupId '-' — без групи. */
  export async function assign(groupId: string, only?: string[]) {
    const keys = only ?? selectedKeys()
    const next = groups.map((g) => ({ ...g, mods: g.id === groupId ? [...new Set([...g.mods, ...keys])] : g.mods.filter((m) => !keys.includes(m)) }))
    if ((await save(next)) && !only) onAssigned()
  }
  export function createFromSelection() { openNew() }
  export function createWith(keys: string[]) { openNew(keys) }

  async function remove() {
    if (!cur) return
    const g = cur
    if (!(await confirmDialog(t('mg.deleteTitle', { name: g.name }), t('mg.deleteText'), { confirmLabel: t('mg.delete'), cancelLabel: t('cancel') }))) return
    if (await save(groups.filter((x) => x.id !== g.id))) active = ''
  }
</script>

<div class="mg" role="toolbar" aria-label={t('mg.title')}>
  {#if groups.length}
    <button class="mg-chip" class:on={active === ''} aria-pressed={active === ''} onclick={() => (active = '')}>{t('mg.all')} <span>{mods.length}</span></button>
    {#each groups as g (g.id)}
      <button class="mg-chip" class:on={active === g.id} aria-pressed={active === g.id} style="--gc:{g.color || 'var(--orange)'}" onclick={() => (active = active === g.id ? '' : g.id)}>
        <i class="mg-dot" aria-hidden="true"></i>{g.name} <span>{byGroup[g.id]?.length ?? 0}</span>
      </button>
    {/each}
    {#if byGroup['']?.length}
      <button class="mg-chip" class:on={active === '-'} aria-pressed={active === '-'} onclick={() => (active = active === '-' ? '' : '-')}>{t('mg.none')} <span>{byGroup[''].length}</span></button>
    {/if}
  {/if}
  <button class="mg-chip mg-new" onclick={() => openNew()}><i class="ti ti-plus"></i> {t('mg.new')}</button>
  {#if cur}
    <span class="mg-acts">
      <button class="btn btn-ghost btn-sm" disabled={busy || curMods.length === 0} onclick={() => onToggle(curMods.map((m) => m.fileName), !allOn)}>
        <i class="ti ti-power"></i> {allOn ? t('mg.disableAll') : t('mg.enableAll')}
      </button>
      <button class="mg-ic" aria-label={t('mg.edit')} use:launcherTip={t('mg.edit')} onclick={() => cur && (edit = { id: cur.id, name: cur.name, color: cur.color || COLORS[0] })}><i class="ti ti-pencil"></i></button>
      <button class="mg-ic" aria-label={t('mg.delete')} use:launcherTip={t('mg.delete')} onclick={remove}><i class="ti ti-trash"></i></button>
    </span>
  {/if}
</div>

{#if edit}
  <UiModal open size="sm" title={edit.id ? t('mg.edit') : t('mg.new')} icon="ti-tags" onclose={() => (edit = null)}>
    <form onsubmit={(e) => { e.preventDefault(); void submit() }}>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="mg-input" bind:value={edit.name} maxlength="60" placeholder={t('mg.namePh')} aria-label={t('mg.name')} autofocus />
      <div class="mg-colors" role="radiogroup" aria-label={t('mg.color')}>
        {#each COLORS as c (c)}
          <button type="button" role="radio" aria-checked={edit.color === c} aria-label={c} class:on={edit.color === c} style="background:{c}" onclick={() => edit && (edit.color = c)}></button>
        {/each}
      </div>
      {#if !edit.id && (edit.keys?.length || selected.size)}<p class="mg-hint">{t('mg.willAdd', { n: edit.keys?.length || selected.size })}</p>{/if}
    </form>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => (edit = null)}>{t('cancel')}</button>
      <button class="btn btn-primary" disabled={!edit?.name.trim()} onclick={submit}>{t('mg.save')}</button>
    {/snippet}
  </UiModal>
{/if}

<style>
  .mg { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin: 0 0 10px; }
  .mg-chip { display: inline-flex; align-items: center; gap: 7px; height: 30px; padding: 0 11px; border-radius: 9px; border: 1px solid var(--border);
    background: none; color: var(--text); font: 600 12.5px var(--font-ui); cursor: pointer; max-width: 240px; white-space: nowrap; }
  .mg-chip:hover { background: var(--hover); }
  .mg-chip.on { background: var(--hover-strong); border-color: var(--gc, var(--orange)); }
  .mg-chip span { color: var(--text-mute); font-weight: 500; font-variant-numeric: tabular-nums; }
  .mg-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--gc); }
  .mg-new { color: var(--text-mute); border-style: dashed; }
  .mg-acts { display: inline-flex; align-items: center; gap: 4px; margin-left: auto; }
  .mg-ic { width: 30px; height: 30px; border: 0; border-radius: 8px; background: none; color: var(--text-mute); cursor: pointer; font-size: 16px; }
  .mg-ic:hover { background: var(--hover); color: var(--text); }
  .mg-input { width: 100%; box-sizing: border-box; padding: 10px 12px; border-radius: 10px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text); font: 14px var(--font-ui); }
  .mg-colors { display: flex; gap: 10px; margin-top: 14px; }
  .mg-colors button { width: 26px; height: 26px; border-radius: 50%; border: 0; cursor: pointer; }
  .mg-colors button.on { outline: 2px solid var(--text); outline-offset: 2px; }
  .mg-hint { margin: 12px 0 0; font-size: 12.5px; color: var(--text-mute); }
</style>
