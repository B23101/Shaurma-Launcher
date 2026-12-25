<script lang="ts">
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { formatBytes } from '../ui/format'
  import StSelect from '../ui/StSelect.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import EditDialog from './EditDialog.svelte'
  import NbtNode from './NbtNode.svelte'
  import WorldPlayer from './WorldPlayer.svelte'
  import WorldInventory from './WorldInventory.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, DatFile, MapPlayer, NbtNodeData } from './types'

  let { kind, id, world, busy, played = 0, onedited, dirty = $bindable(false) }: { kind: CloudKind; id: string; world: string; busy: boolean; played?: number; onedited: () => void; dirty?: boolean } = $props()

  let files = $state.raw<DatFile[] | null>(null)
  let path = $state('')
  let session = $state('')
  let root = $state<NbtNodeData | null>(null)
  let failed = $state('')
  let saving = $state(false)
  let adding = $state.raw<{ path: string[]; node: NbtNodeData; done: () => void } | null>(null)
  let form = $state({ name: '', type: 'string', value: '' })
  let players = $state.raw<MapPlayer[]>([])
  let heads = $state.raw<Record<string, string>>({})
  let part = $state<'basic' | 'items' | 'all'>('basic')

  const playerOf = (p: string) => players.find((x) => x.file === p)
  const isPlayer = $derived(!!files?.some((f) => f.path === path && f.kind === 'player'))
  const simple = $derived(isPlayer && part !== 'all')

  async function mode(next: typeof part) {
    if (next === part) return
    if (dirty && !(await confirmDialog(t('wm.discardTitle'), t('wm.discardMsg'), { confirmLabel: t('wm.discard'), cancelLabel: t('cancel') }))) return
    part = next; dirty = false
    if (next === 'all') void open(path, true) // інші вкладки могли змінити файл
  }

  function list(keep = '') {
    App.WorldNBTFiles(kind, id, world).then((f) => { files = f ?? []; const next = files.find((x) => x.path === keep) ?? files[0]; if (next) void open(next.path, true) }).catch((e) => (failed = errText(e)))
    App.WorldPlayers(kind, id, world).then((list) => {
      players = list ?? []
      for (const p of players) App.GetAccountHead(p.uuid, p.name, p.uuid[14] === '4').then((src) => { if (src) heads = { ...heads, [p.uuid]: src } }).catch(() => {})
    }).catch(() => {})
  }
  onMount(() => {
    list()
    return () => { if (session) void App.CloseWorldNBT(session) }
  })

  async function open(p: string, force = false) {
    if (dirty && !force && !(await confirmDialog(t('wm.discardTitle'), t('wm.discardMsg'), { confirmLabel: t('wm.discard'), cancelLabel: t('cancel') }))) return
    const old = session
    root = null; failed = ''; path = p; dirty = false
    try {
      const s = await App.OpenWorldNBT(kind, id, world, p)
      const kids = await App.WorldNBTChildren(s, [], 0)
      session = s
      root = { name: '', type: 'compound', count: kids.length }
    } catch (e) { failed = errText(e) }
    if (old) void App.CloseWorldNBT(old)
  }

  async function save(_: string, backup: boolean): Promise<boolean> {
    try {
      const r = await App.SaveWorldNBT(session, backup)
      dirty = false
      onedited()
      toast(t('wm.fileSaved', { file: path }), 'success', 10000, { label: t('wb.undo'), onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { void open(path, true); onedited() }).catch((e) => toast(errText(e), 'error', 6000)) } })
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }

  const types = ['string', 'int', 'byte', 'short', 'long', 'float', 'double', 'compound', 'list', 'int[]', 'long[]', 'byte[]'].map((v) => ({ value: v, label: v }))
  const elem = $derived(adding?.node.type === 'list' && adding.node.elem && adding.node.elem !== 'end' ? adding.node.elem : '')
  const type = $derived(elem || form.type)
  async function add() {
    const a = adding!
    try {
      await App.AddWorldNBT(session, a.path, form.name.trim(), type, form.value)
      if (a.node.type === 'list' && !elem) a.node.elem = type
      adding = null
      a.done()
    } catch (e) { toast(errText(e), 'error', 6000) }
  }
</script>

<div class="wn">
  <aside>
    {#each ['level', 'player', 'data'] as g (g)}
      {@const list = (files ?? []).filter((f) => f.kind === g)}
      {#if list.length}
        <h4>{t('wm.files.' + g)}</h4>
        {#each list as f (f.path)}
          <button class="file" class:on={f.path === path} onclick={() => { if (f.path !== path) void open(f.path) }}>
            {#if playerOf(f.path) && heads[playerOf(f.path)!.uuid]}<img src={heads[playerOf(f.path)!.uuid]} alt="" />{:else}<i class="ti {g === 'level' ? 'ti-world' : g === 'player' ? 'ti-user' : 'ti-database'}"></i>{/if}
            <span><b>{playerOf(f.path)?.name || f.path.split('/').pop()}</b><small>{f.path.includes('/') ? f.path.slice(0, f.path.lastIndexOf('/')) + ' · ' : ''}{formatBytes(f.size)}</small></span>
          </button>
        {/each}
      {/if}
    {/each}
  </aside>
  <section>
    {#if isPlayer}
      <div class="modes" role="tablist">
        {#each ['basic', 'items', 'all'] as const as x (x)}
          <button class="btn btn-sm {part === x ? 'btn-primary' : 'btn-ghost'}" role="tab" aria-selected={part === x} onclick={() => mode(x)}>{t('wm.player.' + x)}</button>
        {/each}
      </div>
    {/if}
    {#if simple}
      {#key path}
        {#if part === 'items'}<WorldInventory {kind} {id} {world} file={path} name={playerOf(path)?.name || t('wm.player')} {busy} {played} {onedited} bind:dirty />
        {:else}<WorldPlayer {kind} {id} {world} file={path} name={playerOf(path)?.name || t('wm.player')} {busy} {played} {onedited} ondeleted={() => { dirty = false; list(path) }} bind:dirty />{/if}
      {/key}
    {:else}
    <p class="warn"><i class="ti ti-alert-triangle"></i> {t('wm.nbtWarn')}</p>
    <div class="tree">
      {#if failed}<div class="state">{failed}</div>
      {:else if !root}<div class="state"><i class="ti ti-loader spin"></i></div>
      {:else}
        {#key session}<NbtNode {session} node={root} path={[]} {busy} open ontouch={() => (dirty = true)} onremove={() => {}}
          onadd={(p, node, done) => { form = { name: '', type: 'string', value: '' }; adding = { path: p, node, done } }} />{/key}
      {/if}
    </div>
    {/if}
    {#if dirty && !simple}
      <div class="save"><i class="ti ti-pencil"></i><span>{t('wm.unsavedFile', { file: path.split('/').pop() ?? '' })}</span>
        <button class="btn btn-ghost btn-sm" onclick={() => open(path, true)}>{t('wm.discard')}</button>
        <button class="btn btn-primary btn-sm" disabled={busy} onclick={() => (saving = true)}><i class="ti ti-device-floppy"></i> {t('wm.save')}</button></div>
    {/if}
  </section>
</div>

{#if saving}
  <EditDialog {kind} {id} {world} {played} title={t('wm.saveTitle')} message={path} icon="ti-device-floppy" danger={false} confirmLabel={t('wm.save')} run={save} onclose={() => (saving = false)} />
{/if}
{#if adding}
  <UiModal open title={t('wm.addField')} icon="ti-plus" size="sm" onclose={() => (adding = null)}>
    <div class="form">
      {#if adding.node.type !== 'list'}<label><span>{t('wm.fieldName')}</span><input bind:value={form.name} spellcheck="false" /></label>{/if}
      {#if !elem}<div class="lab"><span>{t('wm.fieldType')}</span><StSelect ariaLabel={t('wm.fieldType')} value={form.type} options={types} minWidth="100%" onchange={(v) => (form.type = v)} /></div>{/if}
      {#if type !== 'compound' && type !== 'list'}<label><span>{t('wm.fieldValue')} ({type})</span><input bind:value={form.value} spellcheck="false" onkeydown={(e) => { if (e.key === 'Enter') void add() }} /></label>{/if}
    </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => (adding = null)}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={add} disabled={adding?.node.type !== 'list' && !form.name.trim()}>{t('wm.add')}</button>
    {/snippet}
  </UiModal>
{/if}

<style>
  .wn { flex: 1; min-height: 0; display: grid; grid-template-columns: 250px minmax(0, 1fr); gap: 12px; }
  aside { min-height: 0; overflow-y: auto; padding: 10px; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); }
  h4 { margin: 10px 6px 6px; font: 700 12px var(--font-ui); color: var(--text-mute); }
  h4:first-child { margin-top: 2px; }
  .file { display: flex; align-items: center; gap: 10px; width: 100%; padding: 8px; border: 0; border-radius: 10px; background: none; color: var(--text); text-align: left; cursor: pointer; }
  .file:hover { background: var(--hover); }
  .file.on { background: color-mix(in srgb, var(--orange) 13%, transparent); }
  .modes { display: flex; gap: 6px; }
  .file img { width: 22px; height: 22px; flex: none; image-rendering: pixelated; border-radius: 4px; }
  .file i { font-size: 17px; color: var(--text-dim); }
  .file.on i { color: var(--orange); }
  .file span { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .file b { font-size: 12.5px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .file small { font-size: 11px; color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  section { position: relative; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
  .warn { margin: 0; display: flex; align-items: center; gap: 9px; font-size: 12.5px; color: var(--text-mute); }
  .warn i { color: var(--yellow); font-size: 17px; }
  .tree { flex: 1; min-height: 0; overflow-y: auto; padding: 8px 8px 70px; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); }
  .state { padding: 50px 20px; text-align: center; color: var(--text-mute); font-size: 13px; }
  .save { position: absolute; left: 50%; bottom: 14px; translate: -50% 0; display: flex; align-items: center; gap: 12px; padding: 9px 10px 9px 16px; border-radius: 14px; font-size: 13px; white-space: nowrap; background: var(--bg-panel); border: 1px solid var(--border-hi); box-shadow: 0 14px 36px rgba(0,0,0,.45); }
  .save > i { color: var(--orange); }
  .form { display: flex; flex-direction: column; gap: 12px; }
  .form label, .lab { display: flex; flex-direction: column; gap: 6px; font-size: 12px; color: var(--text-mute); }
  .form input { padding: 9px 11px; border-radius: 10px; border: 1px solid var(--border-hi); background: var(--bg-input); color: var(--text); font: 500 13px var(--font-mono); outline: none; }
  .form input:focus { border-color: var(--orange); }
</style>
