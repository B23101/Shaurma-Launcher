<script lang="ts">
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { t, getLanguage } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import EditDialog from './EditDialog.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, InventoryItem, WorldInventoryView } from './types'

  let { kind, id, world, file, name, busy, played = 0, onedited, dirty = $bindable(false) }: { kind: CloudKind; id: string; world: string; file: string; name: string; busy: boolean; played?: number; onedited: () => void; dirty?: boolean } = $props()

  let view = $state.raw<WorldInventoryView | null>(null)
  let failed = $state('')
  // Де зараз лежить кожен предмет: місце -> місце, з якого його взяли.
  let layout = $state.raw<Record<string, string>>({})
  let picked = $state('')
  let saving = $state(false)
  let ghost = $state.raw<{ from: string; x: number; y: number } | null>(null)
  let over = $state('')

  const items = $derived(new Map((view?.items ?? []).map((i) => [i.slot, i])))
  const at = (slot: string): InventoryItem | undefined => items.get(layout[slot] ?? '')
  const removed = $derived((view?.items.length ?? 0) - Object.keys(layout).length)
  const changed = $derived(removed > 0 || Object.entries(layout).some(([to, from]) => to !== from))
  $effect(() => { dirty = changed })

  const worn = [{ slot: 'head', icon: 'ti-helmet' }, { slot: 'chest', icon: 'ti-shirt' }, { slot: 'legs', icon: 'ti-hanger-2' }, { slot: 'feet', icon: 'ti-shoe' }, { slot: 'offhand', icon: 'ti-shield' }]
  const main = Array.from({ length: 27 }, (_, i) => String(i + 9))
  const hotbar = Array.from({ length: 9 }, (_, i) => String(i))
  const ender = $derived(Array.from({ length: view?.ender ?? 27 }, (_, i) => 'e' + i))

  const titleOf = (i: InventoryItem) => i.custom || view?.about[i.id]?.title || i.id
  const roman = ['', 'I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X']
  const enchantName = (id: string, n: number) => `${view?.enchants[id] ?? id.replace('minecraft:', '').replaceAll('_', ' ')} ${roman[n] ?? n}`
  const shown = $derived(at(picked))

  function reset(v: WorldInventoryView | null) {
    layout = Object.fromEntries((v?.items ?? []).map((i) => [i.slot, i.slot]))
    picked = ''
  }
  async function load() {
    try { const v = await App.GetWorldInventory(kind, id, world, file, getLanguage()); view = v; reset(v); failed = '' }
    catch (e) { failed = errText(e) }
  }
  onMount(() => { void load() })

  function move(from: string, to: string) {
    if (from === to || !layout[from] || busy) return
    const next = { ...layout }
    const there = next[to]
    next[to] = next[from]
    if (there) next[from] = there
    else delete next[from]
    layout = next
    picked = to
  }
  function remove(slot: string) {
    if (!layout[slot] || busy) return
    const next = { ...layout }
    delete next[slot]
    layout = next
    if (picked === slot) picked = ''
  }
  /** Швидке перенесення: з інвентаря в скриню Краю або назад, на перше вільне місце. */
  function send(slot: string) {
    const to = (slot.startsWith('e') ? [...hotbar, ...main] : ender).find((s) => !layout[s])
    if (to) move(slot, to)
    else toast(t('wm.inv.full'), 'info')
  }

  // Клік бере предмет, другий клік кладе. Перетягування робить те саме одним рухом.
  let press: { slot: string; x: number; y: number } | null = null
  let dragged = false
  const slotAt = (e: PointerEvent) => (document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-slot]') as HTMLElement | null)?.dataset.slot ?? ''
  function down(e: PointerEvent, slot: string) {
    dragged = false
    if (e.button !== 0 || busy || !layout[slot]) return
    press = { slot, x: e.clientX, y: e.clientY }
  }
  function drag(e: PointerEvent) {
    if (!press) return
    if (!ghost && Math.hypot(e.clientX - press.x, e.clientY - press.y) < 5) return
    ghost = { from: press.slot, x: e.clientX, y: e.clientY }
    over = slotAt(e)
  }
  function drop(e: PointerEvent) {
    if (ghost) {
      dragged = true
      const to = slotAt(e)
      if (to === 'trash') remove(ghost.from)
      else if (to) move(ghost.from, to)
      picked = '' // перетягнутий предмет уже на місці: наступний клік не повинен його рухати
      setTimeout(() => (dragged = false))
    }
    press = null; ghost = null; over = ''
  }
  function click(e: MouseEvent, slot: string) {
    if (dragged) { dragged = false; return }
    if (e.shiftKey && layout[slot]) { send(slot); return }
    if (picked && picked !== slot && layout[picked]) { move(picked, slot); picked = ''; return }
    picked = picked === slot || !layout[slot] ? '' : slot
  }
  function key(e: KeyboardEvent, slot: string) {
    if (e.key === 'Delete' && layout[slot]) { e.preventDefault(); remove(slot) }
    if (e.key === 'Escape' && picked) { e.preventDefault(); e.stopPropagation(); picked = '' }
  }

  async function save(_: string, backup: boolean): Promise<boolean> {
    try {
      const r = await App.SaveWorldInventory({ kind, id, world, file, name, rev: view!.rev, layout, backup })
      await load()
      onedited()
      toast(t('wm.inv.saved'), 'success', 10000, { label: t('wb.undo'), onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { void load(); onedited() }).catch((e) => toast(errText(e), 'error', 6000)) } })
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }
</script>

<svelte:window onpointermove={drag} onpointerup={drop} onpointercancel={() => { press = null; ghost = null; over = '' }} />

{#snippet face(i: InventoryItem)}
  {#if view?.icons[i.id]}<img src={view.icons[i.id]} alt="" draggable="false" />{:else}<span class="noimg">{titleOf(i).slice(0, 2)}</span>{/if}
  {#if i.count !== 1}<b class="n">{i.count}</b>{/if}
{/snippet}

{#snippet cell(slot: string, icon = '', label = '')}
  {@const i = at(slot)}
  <button type="button" class="slot" class:on={picked === slot} class:over={over === slot} class:gone={ghost?.from === slot} class:moved={!!i && layout[slot] !== slot} class:missing={!!i && view?.about[i.id]?.missing}
          class:magic={!!i?.enchants} data-slot={slot} disabled={busy && !i} aria-label={i ? `${titleOf(i)}, ${i.count}` : label || t('wm.inv.empty')} title={i ? titleOf(i) : label}
          onpointerdown={(e) => down(e, slot)} onclick={(e) => click(e, slot)} onkeydown={(e) => key(e, slot)}>
    {#if i}{@render face(i)}{:else if icon}<i class="ti {icon}"></i>{/if}
  </button>
{/snippet}

<div class="inv" class:dragging={!!ghost}>
  {#if failed}<p class="state">{failed}</p>
  {:else if !view}<p class="state"><i class="ti ti-loader spin"></i></p>
  {:else}
    <div class="scroll">
      <div class="boxes">
        <section>
          <h5><i class="ti ti-backpack"></i> {t('wm.inv.title')}</h5>
          <div class="body">
            <div class="worn">{#each worn as w (w.slot)}{@render cell(w.slot, w.icon, t('wm.inv.' + w.slot))}{/each}</div>
            <div>
              <div class="grid">{#each main as s (s)}{@render cell(s)}{/each}</div>
              <div class="grid bar">{#each hotbar as s (s)}{@render cell(s)}{/each}</div>
            </div>
          </div>
        </section>
        <section>
          <h5><i class="ti ti-box"></i> {t('wm.inv.ender')}</h5>
          <div class="grid">{#each ender as s (s)}{@render cell(s)}{/each}</div>
        </section>
      </div>

      <div class="about">
        {#if shown}
          <span class="pic">{@render face({ ...shown, count: 1 })}</span>
          <div class="tx">
            <b>{titleOf(shown)}{shown.count > 1 ? ` × ${shown.count}` : ''}</b>
            <small>{shown.id}{view.about[shown.id]?.mod ? ' · ' + view.about[shown.id].mod : ''}</small>
            {#if view.about[shown.id]?.missing}<small class="bad">{t('wm.inv.missing')}</small>{/if}
            {#if shown.enchants}<small class="ench">{Object.entries(shown.enchants).map(([e, n]) => enchantName(e, n)).join(', ')}</small>{/if}
            {#if shown.damage}<small>{t('wm.inv.damage', { n: shown.damage })}</small>{/if}
            {#if shown.inside}<small>{t('wm.inv.inside', { n: shown.inside })}</small>{/if}
          </div>
          <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => send(picked)}><i class="ti ti-arrows-exchange"></i> {t(picked.startsWith('e') ? 'wm.inv.toBag' : 'wm.inv.toEnder')}</button>
          <button class="btn btn-danger btn-sm" disabled={busy} onclick={() => remove(picked)}><i class="ti ti-trash"></i> {t('wb.delete')}</button>
        {:else}
          <span class="tip"><i class="ti ti-info-circle"></i> {t('wm.inv.hint')}</span>
          <span class="trash" class:over={over === 'trash'} data-slot="trash"><i class="ti ti-trash"></i> {t('wm.inv.trash')}</span>
        {/if}
      </div>
      {#if view.other}<p class="note">{t('wm.inv.other', { n: view.other })}</p>{/if}
    </div>

    {#if changed}
      <div class="save"><i class="ti ti-pencil"></i><span>{removed ? t('wm.inv.unsavedDel', { n: removed }) : t('wm.inv.unsaved')}</span>
        <button class="btn btn-ghost btn-sm" onclick={() => reset(view)}>{t('wm.discard')}</button>
        <button class="btn btn-primary btn-sm" disabled={busy} onclick={() => (saving = true)}><i class="ti ti-device-floppy"></i> {t('wm.save')}</button></div>
    {/if}
  {/if}
</div>

{#if ghost && at(ghost.from)}
  <div class="ghost" style="left:{ghost.x}px;top:{ghost.y}px">{@render face(at(ghost.from)!)}</div>
{/if}

{#if saving}
  <EditDialog {kind} {id} {world} {played} title={t('wm.saveTitle')} message={removed ? `${name}. ${t('wm.inv.unsavedDel', { n: removed })}` : name} icon="ti-device-floppy" danger={removed > 0} confirmLabel={t('wm.save')} run={save} onclose={() => (saving = false)} />
{/if}

<style>
  .inv { position: relative; flex: 1; min-height: 0; display: flex; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); }
  .inv.dragging, .inv.dragging * { cursor: grabbing !important; }
  .scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 16px 18px 76px; }
  .state { flex: 1; padding: 50px 20px; text-align: center; color: var(--text-mute); font-size: 13px; }
  .boxes { display: flex; flex-wrap: wrap; gap: 22px 28px; }
  h5 { margin: 0 0 10px; display: flex; align-items: center; gap: 7px; font: 700 12.5px var(--font-ui); color: var(--text-mute); }
  .boxes > section { min-width: 0; }
  .body { display: flex; gap: 12px; }
  .body > :last-child { min-width: 0; }
  .worn { display: flex; flex-direction: column; gap: 4px; }
  .grid { display: grid; grid-template-columns: repeat(9, minmax(24px, 42px)); gap: 4px; }
  .grid.bar { margin-top: 10px; }
  .grid .slot { width: 100%; height: auto; aspect-ratio: 1; }
  .slot { position: relative; width: 42px; height: 42px; padding: 0; display: grid; place-items: center; border: 1px solid var(--border); border-radius: 9px; background: var(--bg-input); color: var(--text-dim); cursor: pointer; touch-action: none; }
  .slot:hover:not(:disabled) { border-color: var(--border-hi); background: var(--hover); }
  .slot:focus-visible { outline: 2px solid var(--orange); outline-offset: 1px; }
  .slot.moved { border-color: color-mix(in srgb, var(--orange) 45%, transparent); }
  .slot.on, .slot.over { border-color: var(--orange); background: color-mix(in srgb, var(--orange) 16%, transparent); }
  .slot.missing { border-style: dashed; border-color: var(--red); }
  .slot.gone > :global(*) { opacity: .25; }
  .slot > i { font-size: 18px; opacity: .45; }
  img { width: 76%; max-width: 32px; aspect-ratio: 1; object-fit: contain; image-rendering: pixelated; pointer-events: none; }
  .magic img { filter: drop-shadow(0 0 3px #b06cff); }
  .noimg { font: 700 12px var(--font-ui); color: var(--text-mute); text-transform: uppercase; pointer-events: none; }
  .n { position: absolute; right: 3px; bottom: 1px; font: 700 11.5px var(--font-mono); color: #fff; text-shadow: 1px 1px 0 #000, 0 0 3px #000; pointer-events: none; }
  .about { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; min-height: 66px; margin-top: 18px; padding: 10px 14px; border: 1px solid var(--border); border-radius: 12px; }
  .pic { position: relative; width: 42px; height: 42px; display: grid; place-items: center; }
  .tx { flex: 1; min-width: 180px; display: flex; flex-direction: column; gap: 3px; }
  .tx b { font-size: 13.5px; }
  .tx small { font-size: 11.5px; color: var(--text-dim); overflow-wrap: anywhere; }
  .tx .bad { color: var(--red); }
  .tx .ench { color: #b88cff; }
  .tip { flex: 1; min-width: 220px; font-size: 12.5px; line-height: 1.45; color: var(--text-mute); }
  .trash { display: inline-flex; align-items: center; gap: 8px; padding: 11px 16px; border: 1px dashed var(--border-hi); border-radius: 10px; font-size: 12.5px; color: var(--text-mute); }
  .trash.over { border-color: var(--red); color: var(--red); background: color-mix(in srgb, var(--red) 12%, transparent); }
  .note { margin: 12px 2px 0; font-size: 12px; color: var(--text-dim); }
  .ghost { position: fixed; z-index: 1000; width: 42px; height: 42px; translate: -50% -50%; display: grid; place-items: center; pointer-events: none; }
  .save { position: absolute; left: 50%; bottom: 14px; translate: -50% 0; display: flex; align-items: center; gap: 12px; padding: 9px 10px 9px 16px; border-radius: 14px; font-size: 13px; white-space: nowrap; background: var(--bg-panel); border: 1px solid var(--border-hi); box-shadow: 0 14px 36px rgba(0,0,0,.45); }
  .save > i { color: var(--orange); }
</style>
