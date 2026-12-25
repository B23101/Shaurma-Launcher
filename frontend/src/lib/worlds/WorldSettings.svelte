<script lang="ts">
  import '../settings/settings.css'
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { t, getLanguage } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { formatDateTime } from '../ui/format'
  import StSelect from '../ui/StSelect.svelte'
  import EditDialog from './EditDialog.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, WorldField, WorldInfoDat } from './types'

  let { kind, id, world, busy, onedited, dirty = $bindable(false) }: { kind: CloudKind; id: string; world: string; busy: boolean; onedited: () => void; dirty?: boolean } = $props()

  let info = $state.raw<WorldInfoDat | null>(null)
  let fields = $state.raw<WorldField[]>([])
  let edits = $state<Record<string, string>>({})
  let texts = $state.raw<Record<string, string>>({})
  let failed = $state('')
  let query = $state('')
  let saving = $state(false)

  const valueOf = (f: WorldField) => edits[f.key] ?? f.value
  const changed = $derived(fields.filter((f) => f.key in edits && edits[f.key] !== f.value))
  $effect(() => { dirty = changed.length > 0 })
  const invalid = $derived(changed.filter((f) => f.type === 'int' ? !/^-?\d+$/.test(edits[f.key].trim()) || (f.max !== undefined && Number(edits[f.key]) > f.max) || Number(edits[f.key]) < (f.min ?? 0) : f.type === 'text' && !edits[f.key].trim()))

  // З 1.21.11 правила мають нові назви, а переклади гри лишились під старими.
  const renamed: Record<string, string> = {
    advance_time: 'doDaylightCycle', advance_weather: 'doWeatherCycle', block_drops: 'doTileDrops', command_blocks_work: 'commandBlocksEnabled',
    entity_drops: 'doEntityDrops', immediate_respawn: 'doImmediateRespawn', limited_crafting: 'doLimitedCrafting', max_block_modifications: 'commandModificationBlockLimit',
    max_command_forks: 'maxCommandForkCount', max_command_sequence_length: 'maxCommandChainLength', max_minecart_speed: 'minecartMaxSpeed',
    max_snow_accumulation_height: 'snowAccumulationHeight', mob_drops: 'doMobLoot', natural_health_regeneration: 'naturalRegeneration', respawn_radius: 'spawnRadius',
    show_advancement_messages: 'announceAdvancements', spawn_mobs: 'doMobSpawning', spawn_patrols: 'doPatrolSpawning', spawn_phantoms: 'doInsomnia',
    spawn_wandering_traders: 'doTraderSpawning', spawn_wardens: 'doWardenSpawning', spawner_blocks_work: 'spawnerBlocksEnabled', spread_vines: 'doVinesSpread',
  }
  const camel = (s: string) => s.replace(/_([a-z])/g, (_, c) => c.toUpperCase())

  function label(f: WorldField): string {
    if (f.group !== 'rules') return t('wm.f.' + f.key)
    const [ns, path] = f.key.includes(':') ? f.key.split(':') : ['', f.key]
    return texts['gamerule.' + (ns ? `${ns}.${path}` : path)] || texts['gamerule.' + path] || texts['gamerule.' + (renamed[path] ?? camel(path))] || path.replace(/([a-z])([A-Z])/g, '$1 $2').replaceAll('_', ' ')
  }
  const hint = (f: WorldField) => { const k = 'wm.f.' + f.key + 'Hint'; const s = t(k); return f.group === 'rules' ? f.key : s === k ? '' : s }
  const groups = $derived((['main', 'weather', 'spawn', 'rules'] as const).map((g) => {
    const q = query.trim().toLowerCase()
    return { id: g, list: fields.filter((f) => f.group === g && (!q || label(f).toLowerCase().includes(q) || f.key.toLowerCase().includes(q))) }
  }).filter((g) => g.list.length))

  async function load() {
    try {
      const v = await App.GetWorldSettings(kind, id, world)
      info = v.info; fields = v.fields ?? []; edits = {}; failed = ''
    } catch (e) { failed = errText(e) }
  }
  onMount(() => {
    void load()
    App.WorldTexts(kind, id, getLanguage()).then((x) => (texts = x ?? {})).catch(() => {})
  })

  async function save(_: string, backup: boolean): Promise<boolean> {
    try {
      const out: Record<string, string> = {}
      for (const f of changed) out[f.key] = f.type === 'int' ? edits[f.key].trim() : edits[f.key]
      const r = await App.SaveWorldSettings(kind, id, world, out, backup)
      await load()
      onedited()
      toast(t('wm.settingsSaved'), 'success', 10000, { label: t('wb.undo'), onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { void load(); onedited() }).catch((e) => toast(errText(e), 'error', 6000)) } })
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }
</script>

<div class="ws">
  {#if failed}<div class="state"><i class="ti ti-file-alert"></i><span>{failed}</span></div>
  {:else if !info}<div class="state"><i class="ti ti-loader spin"></i></div>
  {:else}
    <div class="top">
      <div class="facts">
        <span><small>{t('wm.version')}</small><b>{info.version || '—'}</b></span>
        <span><small>{t('wm.seed')}</small><b class="mono">{info.seed || '—'}</b></span>
        <span><small>{t('wm.lastPlayed')}</small><b>{info.lastPlayed ? formatDateTime(new Date(info.lastPlayed).toISOString()) : '—'}</b></span>
      </div>
      <label class="search"><i class="ti ti-search"></i><input bind:value={query} placeholder={t('wm.settingSearch')} aria-label={t('wm.settingSearch')} /></label>
    </div>
    <div class="scroll">
      {#each groups as g (g.id)}
        <h3>{t('wm.g.' + g.id)}</h3>
        <div class="card">
          {#each g.list as f (f.key)}
            {@const v = valueOf(f)}
            <div class="st-row" class:edited={f.key in edits && edits[f.key] !== f.value}>
              <div class="st-row-text"><div class="st-row-name">{label(f)}</div>{#if hint(f)}<div class="st-row-hint" class:mono={g.id === 'rules'}>{hint(f)}</div>{/if}</div>
              <div class="st-row-ctl">
                {#if f.type === 'bool'}
                  <button type="button" class="st-switch" class:on={v === 'true'} role="switch" aria-checked={v === 'true'} aria-label={label(f)} disabled={busy} onclick={() => (edits[f.key] = v === 'true' ? 'false' : 'true')}></button>
                {:else if f.type === 'enum'}
                  <StSelect ariaLabel={label(f)} value={v} disabled={busy} options={(f.options ?? []).map((o) => ({ value: o, label: t('wm.o.' + o) }))} onchange={(x) => (edits[f.key] = x)} />
                {:else}
                  <input class="in" class:wide={f.type === 'text'} class:bad={invalid.includes(f)} value={v} disabled={busy} aria-label={label(f)} inputmode={f.type === 'int' ? 'numeric' : 'text'} spellcheck="false"
                         oninput={(e) => (edits[f.key] = e.currentTarget.value)} />
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {:else}<div class="state">{t('wm.nothing')}</div>{/each}
    </div>
    {#if changed.length}
      <div class="save"><i class="ti ti-pencil"></i><span>{t('wm.unsaved', { n: changed.length })}</span>
        <button class="btn btn-ghost btn-sm" onclick={() => (edits = {})}>{t('wm.discard')}</button>
        <button class="btn btn-primary btn-sm" disabled={busy || invalid.length > 0} onclick={() => (saving = true)}><i class="ti ti-device-floppy"></i> {t('wm.save')}</button></div>
    {/if}
  {/if}
</div>

{#if saving}
  <EditDialog {kind} {id} {world} played={info?.lastPlayed ?? 0} title={t('wm.saveTitle')} icon="ti-device-floppy" danger={false} confirmLabel={t('wm.save')}
              message={changed.slice(0, 6).map((f) => label(f)).join(', ') + (changed.length > 6 ? ` +${changed.length - 6}` : '')} run={save} onclose={() => (saving = false)} />
{/if}

<style>
  .ws { position: relative; flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 12px; }
  .top { display: flex; align-items: center; flex-wrap: wrap; gap: 14px; }
  .facts { flex: 1; display: flex; flex-wrap: wrap; gap: 26px; }
  .facts span { display: flex; flex-direction: column; gap: 3px; }
  .facts small { font-size: 11.5px; color: var(--text-dim); }
  .facts b { font-size: 13px; user-select: text; }
  .mono { font-family: var(--font-mono); }
  .search { display: flex; align-items: center; gap: 8px; width: 250px; height: 36px; padding: 0 12px; border-radius: 11px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text-dim); }
  .search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); font: 500 13px var(--font-ui); }
  .scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 0 4px 70px 0; }
  h3 { margin: 18px 0 8px; font: 700 14px var(--font-ui); }
  h3:first-child { margin-top: 0; }
  .card { border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); overflow: hidden; }
  .edited { background: color-mix(in srgb, var(--orange) 7%, transparent); }
  .in { width: 120px; box-sizing: border-box; padding: 8px 11px; border-radius: 10px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text); font: 500 13px var(--font-mono); text-align: right; }
  .in.wide { width: 260px; text-align: left; font-family: var(--font-ui); }
  .in:focus { outline: none; border-color: var(--orange); }
  .in.bad { border-color: var(--red); }
  .save { position: absolute; left: 50%; bottom: 14px; translate: -50% 0; display: flex; align-items: center; gap: 12px; padding: 9px 10px 9px 16px; border-radius: 14px; font-size: 13px; white-space: nowrap; background: var(--bg-panel); border: 1px solid var(--border-hi); box-shadow: 0 14px 36px rgba(0,0,0,.45); animation: up .2s var(--ease-out); }
  .save > i { color: var(--orange); }
  @keyframes up { from { opacity: 0; transform: translateY(8px); } }
  .state { display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 60px 20px; color: var(--text-mute); font-size: 13px; text-align: center; }
  .state i { font-size: 32px; }
</style>
