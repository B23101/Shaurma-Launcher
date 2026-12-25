<script lang="ts">
  import Self from './NbtNode.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { errText } from './worldStore.svelte'
  import type { NbtNodeData } from './types'

  let { session, node, path, busy, depth = 0, ontouch, onremove, onadd, open = false }: {
    session: string
    node: NbtNodeData
    path: string[]
    busy: boolean
    depth?: number
    ontouch: () => void
    onremove: () => void
    onadd: (path: string[], node: NbtNodeData, done: () => void) => void
    open?: boolean
  } = $props()

  const icons: Record<string, string> = { compound: 'ti-braces', list: 'ti-brackets', string: 'ti-letter-t', 'byte[]': 'ti-binary', 'int[]': 'ti-binary', 'long[]': 'ti-binary' }
  const box = $derived(node.type === 'compound' || node.type === 'list')
  // svelte-ignore state_referenced_locally
  let expanded = $state(open)
  let children = $state.raw<NbtNodeData[] | null>(null)
  let total = $state(0)
  let editing = $state(false)
  let draft = $state('')

  async function load(reset = true) {
    try {
      const list = await App.WorldNBTChildren(session, path, reset ? 0 : children?.length ?? 0)
      children = reset ? list : [...(children ?? []), ...list]
    } catch (e) { toast(errText(e), 'error', 6000) }
  }
  $effect(() => { total = node.count ?? 0 })
  $effect(() => { if (expanded && box && children === null) void load() })

  function start() { if (busy || box) return; draft = node.value ?? ''; editing = true }
  async function commit() {
    if (!editing) return
    editing = false
    if (draft === (node.value ?? '')) return
    try { const n = await App.SetWorldNBT(session, path, draft); node.value = n.value ?? ''; ontouch() }
    catch (e) { toast(errText(e), 'error', 6000) }
  }
  async function removeChild(name: string) {
    try { await App.RemoveWorldNBT(session, [...path, name]); total--; ontouch(); await load() }
    catch (e) { toast(errText(e), 'error', 6000) }
  }
  function focus(el: HTMLInputElement) { el.focus(); el.select() }
</script>

<div class="n" style="--d:{depth}">
  <div class="r" class:box>
    <button class="tw" onclick={() => (box ? (expanded = !expanded) : start())} aria-expanded={box ? expanded : undefined} aria-label={node.name || '/'}>
      {#if box}<i class="ti ti-chevron-right" class:down={expanded}></i>{/if}
      <i class="ti {icons[node.type] ?? 'ti-hash'} ic" data-t={node.type}></i>
      <b>{node.name || t('wm.root')}</b>
    </button>
    {#if box}<span class="cnt">{t(node.type === 'list' ? 'wm.items' : 'wm.fields', { n: total })}</span>
    {:else if editing}
      <input class="ed" bind:value={draft} use:focus onblur={commit} onkeydown={(e) => { if (e.key === 'Enter') void commit(); if (e.key === 'Escape') { e.stopPropagation(); editing = false } }} aria-label={node.name} spellcheck="false" />
    {:else}
      <button class="v" onclick={start} disabled={busy} use:launcherTip={busy ? '' : t('wm.editValue')}>{node.value === '' ? '""' : node.value}</button>
    {/if}
    <span class="ty">{node.type}</span>
    {#if !busy}
      {#if box}<button class="act" onclick={() => onadd(path, node, () => { total++; expanded = true; ontouch(); void load() })} aria-label={t('wm.addField')} use:launcherTip={t('wm.addField')}><i class="ti ti-plus"></i></button>
      {:else}<button class="act" onclick={start} aria-label={t('wm.editValue')} use:launcherTip={t('wm.editValue')}><i class="ti ti-pencil"></i></button>{/if}
      {#if depth > 0}<button class="act red" onclick={onremove} aria-label={t('wm.removeField')} use:launcherTip={t('wm.removeField')}><i class="ti ti-trash"></i></button>{/if}
    {/if}
  </div>
  {#if box && expanded && children}
    {#each children as c (c.name)}
      <Self {session} node={c} path={[...path, c.name]} {busy} depth={depth + 1} {ontouch} {onadd} onremove={() => removeChild(c.name)} open={depth === 0 && children.length <= 2} />
    {/each}
    {#if children.length < total}<button class="more" style="--d:{depth + 1}" onclick={() => load(false)}>{t('wm.more', { n: total - children.length })}</button>{/if}
  {/if}
</div>

<style>
  .r { display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 8px 0 calc(8px + var(--d) * 20px); border-radius: 9px; }
  .r:hover { background: var(--hover); }
  .tw { display: flex; align-items: center; gap: 7px; flex: none; max-width: 46%; padding: 5px 0; border: 0; background: none; color: var(--text); font: 600 12.5px var(--font-ui); cursor: pointer; }
  .tw b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .r:not(.box) .tw { padding-left: 21px; }
  .tw .ti-chevron-right { font-size: 14px; color: var(--text-dim); transition: transform .15s; }
  .down { transform: rotate(90deg); }
  .ic { font-size: 15px; color: #60a5fa; }
  .ic[data-t='compound'], .ic[data-t='list'] { color: var(--orange); }
  .ic[data-t='string'] { color: #4ade80; }
  .v { flex: 1; min-width: 0; padding: 4px 8px; border: 0; border-radius: 7px; background: none; color: var(--text-mute); font: 500 12.5px var(--font-mono); text-align: left; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; cursor: text; }
  .v:hover:not(:disabled) { background: var(--hover-strong); color: var(--text); }
  .ed { flex: 1; min-width: 0; padding: 4px 8px; border-radius: 7px; border: 1px solid var(--orange); outline: none; background: var(--bg-input); color: var(--text); font: 500 12.5px var(--font-mono); }
  .cnt { flex: 1; font-size: 12px; color: var(--text-dim); }
  .ty { font: 500 11px var(--font-mono); color: var(--text-dim); }
  .act { width: 26px; height: 26px; flex: none; display: grid; place-items: center; border: 0; border-radius: 8px; background: none; color: var(--text-dim); font-size: 14px; cursor: pointer; }
  .act:hover { background: var(--hover-strong); color: var(--text); }
  .act.red:hover { color: var(--red); }
  .more { margin-left: calc(28px + var(--d) * 20px); padding: 6px 10px; border: 0; background: none; color: var(--orange); font: 600 12px var(--font-ui); cursor: pointer; }
</style>
