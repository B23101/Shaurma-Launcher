<script lang="ts">
  import '../settings/settings.css'
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import EditDialog from './EditDialog.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, WorldField } from './types'

  let { kind, id, world, file, name, busy, played = 0, onedited, ondeleted, dirty = $bindable(false) }: { kind: CloudKind; id: string; world: string; file: string; name: string; busy: boolean; played?: number; onedited: () => void; ondeleted: () => void; dirty?: boolean } = $props()

  let fields = $state.raw<WorldField[] | null>(null)
  let edits = $state<Record<string, string>>({})
  let failed = $state('')
  let saving = $state(false)
  let deleting = $state(false)

  const value = (key: string) => edits[key] ?? fields?.find((f) => f.key === key)?.value ?? ''
  const spawns = $derived(value('spawn.on') === 'true')
  const changed = $derived((fields ?? []).filter((f) => f.key in edits && edits[f.key] !== f.value && (f.group !== 'respawn' || f.key === 'spawn.on' || spawns)))
  // Координати й поворот стоять одним рядком, решта параметрів — кожен у своєму.
  const rowsOf = (group: WorldField['group']) => {
    const out: { id: string; list: WorldField[] }[] = []
    for (const f of (fields ?? []).filter((x) => x.group === group)) {
      if (group === 'respawn' && f.key !== 'spawn.on' && !spawns) continue
      const id = /\.[xyz]$/.test(f.key) ? 'coords' : /\.(yaw|pitch)$/.test(f.key) ? 'turn' : f.key
      const last = out.at(-1)
      if (last?.id === id) last.list.push(f)
      else out.push({ id, list: [f] })
    }
    return out
  }
  const optionName = (key: string, o: string) => {
    if (!key.endsWith('.dim')) return t('wm.o.' + o)
    const k = 'wm.dim.' + o.replace('minecraft:', '')
    return t(k) === k ? o : t(k)
  }
  $effect(() => { dirty = changed.length > 0 })

  async function load() {
    try { fields = (await App.GetWorldPlayer(kind, id, world, file)) ?? []; edits = {}; failed = '' }
    catch (e) { failed = errText(e) }
  }
  onMount(() => { void load() })

  async function save(_: string, backup: boolean): Promise<boolean> {
    try {
      const out: Record<string, string> = {}
      for (const f of changed) out[f.key] = edits[f.key].trim().replace(',', '.')
      const r = await App.SaveWorldPlayer(kind, id, world, file, name, out, backup)
      await load()
      onedited()
      toast(t('wm.playerSaved'), 'success', 10000, { label: t('wb.undo'), onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { void load(); onedited() }).catch((e) => toast(errText(e), 'error', 6000)) } })
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }

  async function removePlayer(what: string, backup: boolean): Promise<boolean> {
    try {
      const r = await App.DeleteWorldPlayer(kind, id, world, file, name, what === 'all', backup)
      toast(t('wm.player.deleted', { name }), 'success', 12000, { label: t('wb.undo'), onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { onedited(); ondeleted() }).catch((e) => toast(errText(e), 'error', 6000)) } })
      onedited()
      ondeleted()
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }
</script>

<div class="pl">
  {#if failed}<p>{failed}</p>
  {:else if !fields}<p><i class="ti ti-loader spin"></i></p>
  {:else}
    {#each ['player', 'place', 'respawn'] as const as g (g)}
      {@const rows = rowsOf(g)}
      {#if g !== 'player' && rows.length}
        <h5><i class="ti {g === 'place' ? 'ti-map-pin' : 'ti-bed'}"></i> {t('wm.player.' + g)}</h5>
        {#if g === 'respawn' && !spawns}<p class="hint">{t('wm.player.noRespawn')}</p>{/if}
      {/if}
      {#each rows as r (r.id)}
        <div class="st-row">
          <div class="st-row-text"><div class="st-row-name">{t('wm.f.' + r.id)}</div>{#if r.id === 'spawn.forced' || r.id === 'turn'}<div class="st-row-hint">{t(`wm.f.${r.id}Hint`)}</div>{/if}</div>
          <div class="st-row-ctl">
            {#each r.list as f (f.key)}
              {@const v = edits[f.key] ?? f.value}
              {@const label = r.list.length > 1 ? t('wm.f.' + f.key.split('.')[1]) : t('wm.f.' + r.id)}
              {#if f.type === 'bool'}
                <button type="button" class="st-switch" class:on={v === 'true'} role="switch" aria-checked={v === 'true'} aria-label={label} disabled={busy} onclick={() => (edits[f.key] = v === 'true' ? 'false' : 'true')}></button>
              {:else if f.type === 'enum'}
                <StSelect ariaLabel={label} value={v} disabled={busy} options={(f.options ?? []).map((o) => ({ value: o, label: optionName(f.key, o) }))} onchange={(x) => (edits[f.key] = x)} />
              {:else}
                <label class="num">{#if r.list.length > 1}<span>{label}</span>{/if}<input value={v} disabled={busy} aria-label={label} inputmode="decimal" spellcheck="false" oninput={(e) => (edits[f.key] = e.currentTarget.value)} /></label>
              {/if}
            {/each}
          </div>
        </div>
      {/each}
    {/each}
    <h5><i class="ti ti-trash"></i> {t('wm.player.delete')}</h5>
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-hint">{t('wm.player.deleteHint')}</div></div>
      <div class="st-row-ctl"><button class="btn btn-danger btn-sm" disabled={busy} onclick={() => (deleting = true)}><i class="ti ti-trash"></i> {t('wm.player.deleteBtn')}</button></div>
    </div>
    {#if changed.length}
      <div class="save"><i class="ti ti-pencil"></i><span>{t('wm.player.unsaved', { n: changed.length })}</span>
        <button class="btn btn-ghost btn-sm" onclick={() => (edits = {})}>{t('wm.discard')}</button>
        <button class="btn btn-primary btn-sm" disabled={busy} onclick={() => (saving = true)}><i class="ti ti-device-floppy"></i> {t('wm.save')}</button></div>
    {/if}
  {/if}
</div>

{#if deleting}
  <EditDialog {kind} {id} {world} {played} title={t('wm.player.deleteTitle', { name })} icon="ti-user-x" confirmLabel={t('wm.player.deleteBtn')} run={removePlayer} onclose={() => (deleting = false)}
    choices={[{ id: 'data', icon: 'ti-backpack', title: t('wm.player.delData'), hint: t('wm.player.delDataHint'), danger: true }, { id: 'all', icon: 'ti-user-x', title: t('wm.player.delAll'), hint: t('wm.player.delAllHint'), danger: true }]} />
{/if}

{#if saving}
  <EditDialog {kind} {id} {world} {played} title={t('wm.saveTitle')} message={name} icon="ti-device-floppy" danger={false} confirmLabel={t('wm.save')} run={save} onclose={() => (saving = false)} />
{/if}

<style>
  .pl { position: relative; flex: 1; min-height: 0; overflow-y: auto; padding: 8px 14px 14px; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); }
  .pl input { width: 110px; padding: 7px 10px; border-radius: 10px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text); font: 500 12.5px var(--font-mono); }
  h5 { margin: 20px 4px 4px; display: flex; align-items: center; gap: 7px; font: 700 12.5px var(--font-ui); color: var(--text-mute); }
  .hint { margin: 4px; font-size: 12.5px; color: var(--text-dim); }
  .num { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-mute); }
  .st-row-ctl { flex-wrap: wrap; justify-content: flex-end; }
  .save { position: sticky; bottom: 0; width: fit-content; margin: 14px auto 0; display: flex; align-items: center; gap: 12px; padding: 9px 10px 9px 16px; border-radius: 14px; font-size: 13px; white-space: nowrap; background: var(--bg-panel); border: 1px solid var(--border-hi); box-shadow: 0 14px 36px rgba(0,0,0,.45); }
  .save > i { color: var(--orange); }
</style>
