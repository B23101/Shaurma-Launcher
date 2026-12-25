<script lang="ts">
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { formatDateTime } from '../ui/format'
  import { slideTabs } from '../ui/slideTabs'
  import { tip as launcherTip } from '../friends/tooltip'
  import { errText, worldNav, type WorldRoute, type WorldTab } from './worldStore.svelte'
  import WorldMap from './WorldMap.svelte'
  import WorldBlocks from './WorldBlocks.svelte'
  import WorldSettings from './WorldSettings.svelte'
  import WorldNbt from './WorldNbt.svelte'
  import WorldHistory from './WorldHistory.svelte'
  import type { WorldInfoDat } from './types'

  let { route, onback }: { route: WorldRoute; onback: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let tab = $state<WorldTab>(route.tab)
  let info = $state.raw<WorldInfoDat | null>(null)
  let busy = $state(false)
  let dirty = $state(false)
  let opened = $state(false)
  let inside = $state(false) // у світі зараз гравець
  let rev = $state(0) // після Ctrl+Z вкладка перечитує світ
  let undoing = false

  const tabs: { id: WorldTab; icon: string }[] = [
    { id: 'map', icon: 'ti-map-2' }, { id: 'blocks', icon: 'ti-cube' }, { id: 'settings', icon: 'ti-adjustments' }, { id: 'data', icon: 'ti-braces' }, { id: 'history', icon: 'ti-history' },
  ]
  const title = $derived(info?.levelName || route.title || route.world)

  async function refresh() {
    try { const v = await App.OpenWorldMap(route.kind, route.id, route.world, ''); info = v.info; busy = v.busy } catch { /* вкладки покажуть причину самі */ }
    await poll()
    opened = true
  }
  async function poll() {
    try { const s = await App.GetWorldState(route.kind, route.id, route.world); busy = s.busy; inside = s.inside } catch { /* лишається попередній стан */ }
  }
  async function undo() {
    if (undoing || dirty) return
    undoing = true
    try {
      const last = (await App.WorldUndoList(route.kind, route.id, route.world))?.[0]
      if (!last) { toast(t('wm.noEdits'), 'info'); return }
      if (last.played && !(await confirmDialog(t('wm.undoTitle'), t('wm.undoPlayed', { date: formatDateTime(last.at) }), { confirmLabel: t('wm.undoGo'), cancelLabel: t('cancel'), danger: true }))) return
      await App.WorldUndo(route.kind, route.id, route.world, last.id, last.played)
      toast(t('wm.undone'), 'success')
      await refresh()
      rev++
    } catch (e) { toast(errText(e), 'error', 8000) }
    finally { undoing = false }
  }
  // e.code, а не e.key: в українській розкладці на цій клавіші «я».
  function keys(e: KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || e.code !== 'KeyZ' || e.repeat) return
    if ((e.target as HTMLElement | null)?.closest('input, textarea, [contenteditable]') || document.querySelector('[role="dialog"]')) return
    e.preventDefault()
    void undo()
  }
  onMount(() => {
    void refresh()
    // Гру могли запустити або закрити, поки вікно було позаду.
    const f = () => void refresh()
    window.addEventListener('focus', f)
    window.addEventListener('keydown', keys)
    const timer = setInterval(() => void poll(), 4000)
    return () => { window.removeEventListener('focus', f); window.removeEventListener('keydown', keys); clearInterval(timer) }
  })

  async function leave(): Promise<boolean> {
    if (!dirty) return true
    return confirmDialog(t('wm.discardTitle'), t('wm.discardMsg'), { confirmLabel: t('wm.discard'), cancelLabel: t('cancel') })
  }
  async function go(x: WorldTab) { if (x !== tab && (await leave())) { dirty = false; tab = x } }
  async function back() { if (await leave()) onback() }
  function show(block: string) { worldNav.highlight = block; tab = 'map' }
</script>

<div class="wp">
  <header>
    <button class="back" onclick={back} aria-label={t('wm.back')} use:launcherTip={t('wm.back')}><i class="ti ti-arrow-left"></i></button>
    {#if route.icon}<img src={route.icon} alt="" />{:else}<span class="ic"><i class="ti ti-world"></i></span>{/if}
    <div class="tt">
      <h2>{title}</h2>
      <p>
        <i class="ti {route.kind === 'server' ? 'ti-server' : 'ti-box'}"></i> {route.owner}
        {#if info?.version}<span>·</span> {info.version}{/if}
        {#if route.world !== title}<span>·</span> <code>{route.world}</code>{/if}
      </p>
    </div>
    <div class="tabbar tb-slide" use:slideTabs role="tablist" aria-label={title}>
      {#each tabs as x (x.id)}
        <button class="tab-btn" class:active={tab === x.id} role="tab" aria-selected={tab === x.id} onclick={() => go(x.id)}><i class="ti {x.icon}"></i><span>{t('wm.tab.' + x.id)}</span></button>
      {/each}
    </div>
  </header>

  {#if inside}<div class="lock" role="status"><i class="ti ti-user-filled"></i> {t(route.kind === 'server' ? 'wm.insideServer' : 'wm.inside')}</div>
  {:else if busy && tab !== 'map'}<div class="lock" role="status"><i class="ti ti-lock"></i> {t(route.kind === 'server' ? 'wm.busyServer' : 'wm.busyPack')}</div>{/if}

  {#if opened}
    {#if tab === 'map'}<WorldMap kind={route.kind} id={route.id} world={route.world} {busy} onedited={refresh} />
    {:else}{#key rev}{#if tab === 'blocks'}<WorldBlocks kind={route.kind} id={route.id} world={route.world} played={info?.lastPlayed ?? 0} onedited={refresh} onshow={show} />
    {:else if tab === 'settings'}<WorldSettings kind={route.kind} id={route.id} world={route.world} {busy} onedited={refresh} bind:dirty />
    {:else if tab === 'data'}<WorldNbt kind={route.kind} id={route.id} world={route.world} {busy} played={info?.lastPlayed ?? 0} onedited={refresh} bind:dirty />
    {:else}<WorldHistory kind={route.kind} id={route.id} world={route.world} {busy} onedited={refresh} />{/if}{/key}{/if}
  {/if}
</div>

<style>
  .wp { display: flex; flex-direction: column; gap: 12px; height: 100%; min-height: 0; }
  header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
  .back { width: 38px; height: 38px; flex: none; display: grid; place-items: center; border-radius: 12px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text-mute); font-size: 18px; cursor: pointer; }
  .back:hover { color: var(--text); background: var(--hover); }
  img, .ic { width: 44px; height: 44px; flex: none; border-radius: 11px; image-rendering: pixelated; }
  .ic { display: grid; place-items: center; font-size: 22px; color: var(--orange); background: color-mix(in srgb, var(--orange) 13%, transparent); }
  .tt { flex: 1; min-width: 160px; }
  h2 { margin: 0; font: 800 18px/1.2 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  p { margin: 4px 0 0; font-size: 12.5px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  p span { margin: 0 3px; }
  code { font-family: var(--font-mono); font-size: 11.5px; }
  .tabbar { margin: 0 !important; }
  .lock { display: flex; align-items: center; gap: 9px; padding: 10px 14px; border-radius: 12px; font-size: 12.5px; background: rgba(245, 158, 11, .1); border: 1px solid rgba(245, 158, 11, .28); }
  .lock i { color: var(--yellow); }
</style>
