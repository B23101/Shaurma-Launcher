<script lang="ts" module>
  import type { WorldBackupWorld as KnownWorld } from '../types'

  // Останній показаний список: повторне відкриття вкладки не починається з порожнього місця.
  const lastWorlds = new Map<string, KnownWorld[]>()
</script>

<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { fileDrop } from '../ui/fileDrop'
  import { recallCount, rememberCount } from '../ui/listMemory'
  import { tick, untrack } from 'svelte'
  import type { Snippet } from 'svelte'
  import { slide } from 'svelte/transition'
  import { App, on } from '../wails'
  import { toast, confirmDialog, confirmChoice } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatAgo, formatDateTime, formatMegabytes } from '../ui/format'
  import { hasCloudAccount } from '../cloud/cloudStore.svelte'
  import WorldBackupSettingsModal from './WorldBackupSettingsModal.svelte'
  import WorldRestoreModal from './WorldRestoreModal.svelte'
  import ImportWorldModal from './ImportWorldModal.svelte'
  import DeleteWorldModal from './DeleteWorldModal.svelte'
  import ShortcutDialog from '../launch/ShortcutDialog.svelte'
  import { openWorld, type WorldTab, worldNav } from './worldStore.svelte'
  import type { DeletedWorld } from './types'
  import WorldFromVariant from './WorldFromVariant.svelte'
  import type { Account, BackupInfo, CloudKind, CloudWorldCopy, VariantInfo, WorldBackupWorld } from '../types'

  let {
    kind, id, owner = '', running = false, onPlay = undefined, actions, worldActions, above,
  }: {
    kind: CloudKind
    id: string
    /** Назва збірки чи сервера. */
    owner?: string
    running?: boolean
    /** Запустити збірку одразу в цей світ. */
    onPlay?: (world: string) => void
    /** Кнопки в шапці (напр. «Імпорт світу» сервера). */
    actions?: Snippet
    /** Кнопки біля конкретного світу (напр. «Активувати»). */
    worldActions?: Snippet<[WorldBackupWorld]>
    above?: Snippet
  } = $props()

  // svelte-ignore state_referenced_locally
  let worlds = $state<WorldBackupWorld[]>(lastWorlds.get(kind + id) ?? [])
  let loading = $state(true)
  let importOpen = $state(false)
  let dropped = $state<string[]>([]) // zip і теки, що чекають на імпорт
  let deleting = $state.raw<WorldBackupWorld | null>(null)
  let gone = $state.raw<DeletedWorld[]>([])
  let query = $state('')
  let variants = $state<VariantInfo[]>([])
  let variantOpen = $state(false)
  let open = $state<Record<string, boolean>>({})
  let copies = $state<Record<string, BackupInfo[]>>({})
  let remote = $state<Record<string, CloudWorldCopy[] | 'loading'>>({})
  let progress = $state<Record<string, number>>({})
  let sending = $state<Record<string, boolean>>({})
  let settingsOf = $state<string | null>(null)
  let restoring = $state<{ world: string; copy: BackupInfo } | null>(null)
  let focused = $state('')
  let listed = $state('')
  let rootEl = $state<HTMLElement | null>(null)

  const settingsWorld = $derived(worlds.find((w) => w.name === settingsOf) ?? null)
  const fail = (e: any) => toast(String(e?.message ?? e), 'error', 6000)

  export async function reload() {
    try {
      const k = kind, i = id
      const view = await App.GetWorldBackups(k, i)
      if (i !== id || k !== kind) return
      // Поки розмір рахується, лишається попередній.
      const sizes = new Map(worlds.map((w) => [w.name, w.sizeMB]))
      worlds = (view.worlds ?? []).map((w) => (w.measuring && sizes.get(w.name) ? { ...w, sizeMB: sizes.get(w.name)!, measuring: false } : w))
      for (const [name, size] of early) setSize(name, size)
      early.clear()
      lastWorlds.set(k + i, $state.snapshot(worlds) as WorldBackupWorld[])
      rememberCount('worlds:' + k + i, worlds.length)
    } catch (e) { fail(e); worlds = [] }
    finally { loading = false }
    const owner = id
    App.ListDeletedWorlds(kind, owner).then((l) => (gone = l ?? [])).catch(() => (gone = [])).finally(() => (listed = owner))
    for (const w of worlds) if (open[w.name]) { void loadCopies(w.name); if (hasCloudAccount()) void showRemote(w.name) }
  }

  async function loadCopies(world: string) {
    try { copies[world] = (await App.ListWorldCopies(kind, id, world)) ?? [] }
    catch (e) { fail(e); copies[world] = [] }
  }

  // Розмір великого світу приходить окремо; якщо раніше за сам список — чекає на нього.
  const early = new Map<string, number>()
  function setSize(name: string, size: number) {
    const w = worlds.find((x) => x.name === name)
    if (w) { w.sizeMB = size; w.measuring = false }
  }
  $effect(() => on('world:measured', (e: any) => {
    if (e?.id !== id || e?.kind !== kind) return
    if (loading || worlds.every((w) => w.name !== e.world)) early.set(e.world, e.sizeMB)
    setSize(e.world, e.sizeMB)
    lastWorlds.set(kind + id, $state.snapshot(worlds) as WorldBackupWorld[])
  }))

  // Гра чи сервер щойно зупинились — з'явились нові копії, тож список перечитується і тоді.
  $effect(() => {
    const known = lastWorlds.get(kind + id)
    void running
    untrack(() => {
      early.clear()
      worlds = known ?? []
      loading = !known
      void reload()
    })
  })

  $effect(() => {
    const owner = id
    variants = []
    variantOpen = false
    if (kind !== 'pack') return
    App.GetMultiBuild(owner).then((v) => { if (id === owner) variants = v.variants.filter((x) => x.id !== owner) }).catch(() => {})
  })

  // У якому світі зараз грають: гра заходить у світ пізніше, ніж запускається.
  let inside = $state.raw<string[]>([])
  $effect(() => {
    const k = kind, i = id
    const check = () => App.WorldsInUse(k, i).then((l) => (inside = l ?? [])).catch(() => {})
    void check()
    const timer = setInterval(check, 4000)
    return () => clearInterval(timer)
  })

  $effect(() => {
    const owner = id
    const handle = (p: any) => {
      if (!p || (p.packId ?? p.serverId) !== owner) return
      if (p.stage === 'packing' || p.stage === 'preparing') { progress[p.world] = p.percent ?? -1; return }
      delete progress[p.world]
      if (p.stage === 'error') toast(t('wb.failed', { world: p.world, error: p.error ?? '' }), 'error', 6000)
      void reload()
    }
    return on(kind === 'server' ? 'server:backup-progress' : 'world:backup-progress', handle)
  })

  // Перехід із «Хмари»: прокручуємо до світу й підсвічуємо його.
  $effect(() => {
    const want = worldNav.focus
    if (!want || want.id !== id || loading || listed !== id) return
    const found = worlds.some((w) => w.name === want.world) || gone.some((d) => d.name === want.world)
    worldNav.focus = null
    if (!found) { toast(t('wb.worldMissing', { world: want.world }), 'info', 6000); return }
    query = ''
    focused = want.world
    void tick().then(() => rootEl?.querySelector(`[data-world="${CSS.escape(want.world)}"]`)?.scrollIntoView({ behavior: 'smooth', block: 'center' }))
  })

  function toggle(world: string) {
    open[world] = !open[world]
    if (open[world]) { void loadCopies(world); if (hasCloudAccount()) void showRemote(world) }
  }

  async function backupNow(world: string) {
    progress[world] = -1
    try {
      const queued = await App.BackupWorldNow(kind, id, world)
      toast(t(queued ? 'wb.queued' : 'wb.created', { world }), 'success')
      open[world] = true
    } catch (e) { fail(e) }
    finally { delete progress[world]; void reload() }
  }

  type Row = { key: string; at: string; local?: BackupInfo; localIds: string[]; cloud?: CloudWorldCopy }

  // Один список: копія, що є і на ПК, і на Диску, — один рядок із двома позначками.
  function rows(world: string): Row[] {
    const locals = copies[world] ?? []
    const list = remote[world]
    const used = new Set<string>()
    const out: Row[] = []
    for (const c of Array.isArray(list) ? list : []) {
      const same = locals.filter((l) => c.copyIds?.includes(l.id))
      same.forEach((l) => used.add(l.id))
      out.push({ key: c.cloudId + c.snapshot, at: same[0]?.created ?? c.at, local: same[0], localIds: same.map((l) => l.id), cloud: c })
    }
    for (const l of locals) if (!used.has(l.id)) out.push({ key: l.id, at: l.created, local: l, localIds: [l.id] })
    return out.sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
  }

  const choose = (title: string, message: string) =>
    confirmChoice(title, message, { confirmLabel: t('wb.fromPc'), cancelLabel: t('wb.fromDrive'), danger: false })

  async function restore(world: string, row: Row) {
    let local = row.local
    if (row.cloud) {
      const pc = local ? await choose(t('wb.restoreTitle'), t('wb.restoreMsg')) : false
      if (pc === null) return
      if (!pc) local = (await download(world, row.cloud)) ?? undefined
    }
    if (local) restoring = { world, copy: local }
  }

  async function removeRow(world: string, row: Row) {
    if (row.local && row.cloud) {
      const pc = await choose(t('wb.deleteTitle'), t('wb.deleteWhere'))
      if (pc === null) return
      if (!pc) return removeRemote(world, row.cloud)
    } else if (row.cloud) return removeRemote(world, row.cloud)
    else {
      const ok = await confirmDialog(t('wb.deleteTitle'), t('wb.deleteMsg', { date: formatDateTime(row.at) }),
        { confirmLabel: t('wb.delete'), cancelLabel: t('cancel'), danger: true })
      if (!ok) return
    }
    try {
      for (const copyId of row.localIds) await App.DeleteWorldCopy(kind, id, world, copyId)
      await reload()
    } catch (e) { fail(e) }
  }

  async function saveAs(world: string, copy: BackupInfo) {
    try {
      const path = await App.ExportWorldCopy(kind, id, world, copy.id)
      if (path) toast(t('wb.saved', { path }), 'success', 6000)
    } catch (e) { fail(e) }
  }

  async function send(world: string) {
    sending[world] = true
    try {
      await App.CloudWorldSend(kind, id, world)
      toast(t('wb.sent', { world }), 'success')
      await reload()
    } catch (e) { fail(e) }
    finally { delete sending[world] }
  }

  async function showRemote(world: string) {
    // Оновлення не ховає вже показаний список.
    if (!Array.isArray(remote[world])) remote[world] = 'loading'
    try { remote[world] = (await App.CloudWorldCopies(kind, id, world)) ?? [] }
    catch (e) { delete remote[world]; fail(e) }
  }

  async function download(world: string, c: CloudWorldCopy) {
    sending[world] = true
    try {
      const copy = await App.CloudWorldDownload(kind, id, world, c.cloudId, c.snapshot)
      await reload()
      return copy
    } catch (e) { fail(e) }
    finally { delete sending[world] }
  }

  async function removeRemote(world: string, c: CloudWorldCopy) {
    const ok = await confirmDialog(t('wb.cloudDeleteTitle', { date: formatDateTime(c.at) }), t('wb.cloudDeleteMsg'),
      { confirmLabel: t('wb.cloudDelete'), cancelLabel: t('cancel') })
    if (!ok) return
    sending[world] = true
    try {
      await App.CloudWorldDelete(kind, id, world, c.cloudId, c.snapshot)
      toast(t('wb.cloudDeleted'), 'success')
      await reload()
    } catch (e) { fail(e) }
    finally { delete sending[world] }
  }

  function autoText(w: WorldBackupWorld): string {
    const c = w.config
    const parts: string[] = []
    if (!c.enabled) return t('wb.autoOff')
    if (c.onExit) parts.push(t(kind === 'server' ? 'wb.sumStop' : 'wb.sumExit'))
    if (c.onStart) parts.push(t('wb.sumStart'))
    if (kind === 'server' && c.intervalMin > 0) parts.push(every(c.intervalMin))
    return parts.length ? t('wb.autoOn', { when: parts.join(', ') }) : t('wb.autoOff')
  }

  const every = (min: number) => min === 1440 ? t('wb.daily') : min >= 60 && min % 60 === 0 ? t('wb.everyHour', { n: min / 60 }) : t('wb.everyMin', { n: min })

  const titleOf = (w: WorldBackupWorld) => w.info?.levelName || w.name
  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return q ? worlds.filter((w) => titleOf(w).toLowerCase().includes(q) || w.name.toLowerCase().includes(q)) : worlds
  })
  const modes = ['survival', 'creative', 'adventure', 'spectator']
  function visit(w: WorldBackupWorld, tab: WorldTab) {
    openWorld({ kind, id, owner, world: w.name, title: titleOf(w), icon: w.icon, tab })
  }
  const tiles: { tab: WorldTab; icon: string }[] = [
    { tab: 'map', icon: 'ti-map-2' }, { tab: 'blocks', icon: 'ti-cube' }, { tab: 'settings', icon: 'ti-adjustments' }, { tab: 'data', icon: 'ti-braces' },
  ]

  async function restoreGone(d: DeletedWorld) {
    sending[d.name] = true
    try {
      await App.RestoreWorldCopy(kind, id, d.name, d.copyId, '')
      toast(t('wb.restored', { world: d.title || d.name }), 'success')
      await reload()
    } catch (e) { fail(e) }
    finally { delete sending[d.name] }
  }

  async function copyLink(w: WorldBackupWorld) {
    try { await App.CopyToClipboard(await App.GetWorldLaunchLink(id, w.name)); toast(t('wm.linkCopied'), 'success') } catch (e) { fail(e) }
  }
  let linking = $state.raw<{ world: WorldBackupWorld; accounts: Account[] } | null>(null)
  async function shortcut(w: WorldBackupWorld) {
    linking = { world: w, accounts: (await App.GetAccounts().catch(() => [])) ?? [] }
  }

  const kindLabel = (c: BackupInfo) => t('wb.kind.' + (c.kind || (c.auto ? 'auto' : 'manual')))
</script>

<div class="wb" bind:this={rootEl} data-drop-text={t('wm.dropHere')} use:fileDrop={{ onfiles: (paths) => { dropped = paths; importOpen = true }, disabled: importOpen }}>
  <header class="head">
    <span class="head-ic"><i class="ti ti-world"></i></span>
    <div class="head-tx">
      <h3>{t('wm.worlds')}</h3>
      <p>{t(worlds.some((w) => w.config.cloud) ? 'wb.subtitleCloud' : 'wm.worldsHint')}</p>
    </div>
    {#if worlds.length > 5}
      <label class="find"><i class="ti ti-search"></i><input bind:value={query} placeholder={t('wm.worldSearch')} aria-label={t('wm.worldSearch')} /></label>
    {/if}
    <button class="btn btn-primary btn-sm" onclick={() => (importOpen = true)}><i class="ti ti-download"></i> {t('wm.importTitle')}</button>
    {#if variants.length}
      <button class="btn btn-ghost btn-sm" onclick={() => (variantOpen = !variantOpen)} aria-expanded={variantOpen}><i class="ti ti-versions"></i> {t('multi.worldBtn')}</button>
    {/if}
    {@render actions?.()}
    <button class="btn btn-ghost btn-sm" onclick={() => App.OpenWorldsFolder(kind, id).catch(fail)}><i class="ti ti-folder-open"></i> {t('wm.openFolder')}</button>
    <button class="ibtn" onclick={reload} aria-label={t('wb.refresh')} use:launcherTip={t('wb.refresh')}><i class="ti ti-refresh"></i></button>
  </header>

  {#if running}
    <div class="banner" role="status"><i class="ti ti-player-play-filled"></i> {t(kind === 'server' ? 'wm.busyServer' : 'wm.busyPack')}</div>
  {/if}

  {@render above?.()}

  {#if variantOpen}
    <WorldFromVariant {id} {variants} {running} taken={worlds.map((w) => w.name)} ondone={() => { variantOpen = false; void reload() }} />
  {/if}

  {#if loading}
    <SkeletonRows count={recallCount('worlds:' + kind + id, 2)} height={128} gap={10} icon={52} />
  {:else if worlds.length === 0}
    <div class="state">
      <i class="ti ti-world-off big"></i>
      <b>{t('wb.noWorlds')}</b>
      <span>{t(kind === 'server' ? 'wb.noWorldsServer' : 'wb.noWorldsPack')}</span>
      <button class="btn btn-ghost btn-sm" onclick={() => (importOpen = true)}><i class="ti ti-download"></i> {t('wm.importTitle')}</button>
    </div>
  {:else}
    {#each shown as w (w.name)}
      {@const busy = w.name in progress}
      <article class="world" class:focused={focused === w.name} data-world={w.name}>
        <div class="top">
          <button class="pic" onclick={() => visit(w, 'map')} aria-label={t('wm.openMap', { world: titleOf(w) })} use:launcherTip={t('wm.tab.map')}>
            {#if w.icon}<img class="ic" src={w.icon} alt="" />{:else}<span class="ic"><i class="ti ti-world"></i></span>{/if}
          </button>
          <div class="info">
            <span class="name">{titleOf(w)}{#if inside.includes(w.name)}<span class="chip ok"><i class="ti ti-user-filled"></i> {t(kind === 'server' ? 'wm.insideServer' : 'wm.inside')}</span>{/if}{#if w.active}<span class="chip ok">{t('wb.active')}</span>{/if}{#if w.info?.hardcore}<span class="chip bad">{t('wm.f.hardcore')}</span>{/if}</span>
            <span class="meta">
              {#if w.info?.version}<span>{w.info.version}</span>{/if}
              {#if w.info && kind === 'pack'}<span>{t('wm.o.' + (modes[w.info.gameType] ?? 'survival'))}{w.info.cheats ? ', ' + t('wm.withCheats') : ''}</span>{/if}
              <span>{w.measuring ? t('wb.measuring') : formatMegabytes(w.sizeMB)}</span>
              {#if w.info?.lastPlayed}<span>{t('wb.lastPlayed', { date: formatAgo(new Date(w.info.lastPlayed).toISOString()) })}</span>{/if}
              {#if titleOf(w) !== w.name || w.parts?.length}<span class="dir" use:launcherTip={t(w.parts?.length ? 'wm.partsTip' : 'wm.folderTip')}><i class="ti ti-folder"></i> {[w.name, ...(w.parts ?? [])].join(', ')}</span>{/if}
            </span>
            <span class="meta">
              <span><i class="ti ti-shield-check" class:dim={!w.last}></i> {w.last ? t('wb.lastCopy', { ago: formatAgo(w.last) }) : t('wb.noCopies')}</span>
              {#if w.cloudAt}<span><i class="ti ti-cloud-check"></i> {t('wb.inCloud', { ago: formatAgo(w.cloudAt) })}</span>{/if}
            </span>
          </div>
          <div class="btns">
            {@render worldActions?.(w)}
            {#if onPlay}
              <button class="btn btn-primary btn-sm" onclick={() => onPlay?.(w.name)} disabled={running}><i class="ti ti-player-play"></i> {t('wm.play')}</button>
              <button class="ibtn" onclick={() => shortcut(w)} aria-label={t('wm.shortcut')} use:launcherTip={t('wm.shortcut')}><i class="ti ti-external-link"></i></button>
              <button class="ibtn" onclick={() => copyLink(w)} aria-label={t('wm.copyLink')} use:launcherTip={t('wm.copyLink')}><i class="ti ti-link"></i></button>
            {/if}
            <button class="btn btn-ghost btn-sm" onclick={() => backupNow(w.name)} disabled={busy}>
              <i class="ti {busy ? 'ti-loader spin' : 'ti-device-floppy'}"></i>
              {busy && progress[w.name] >= 0 ? `${progress[w.name]}%` : t('wb.makeCopy')}
            </button>
            <button class="ibtn danger" onclick={() => (deleting = w)} disabled={running || busy} aria-label={t('wm.deleteWorld')} use:launcherTip={t('wm.deleteWorld')}><i class="ti ti-trash"></i></button>
          </div>
        </div>
        <div class="tiles">
          {#each tiles as x (x.tab)}
            <button class="tile" onclick={() => visit(w, x.tab)}><i class="ti {x.icon}"></i> {t('wm.tab.' + x.tab)}</button>
          {/each}
          <span class="gap"></span>
          <button class="tile" class:idle={!w.config.enabled} onclick={() => (settingsOf = w.name)} use:launcherTip={t('wb.autoTip')}><i class="ti ti-clock-cog"></i> {autoText(w)}</button>
          <button class="tile" class:on={open[w.name]} onclick={() => toggle(w.name)} aria-expanded={!!open[w.name]}>
            <i class="ti ti-history"></i> {t('wb.copies', { n: w.count })} <i class="ti ti-chevron-down" class:turned={open[w.name]}></i>
          </button>
        </div>
        {#if w.offline}<p class="warn"><i class="ti ti-plug-connected-x"></i> {t('wb.offline')}</p>{/if}
        {#if w.pending}<p class="note"><i class="ti ti-hourglass"></i> {t('wb.pending')}</p>{/if}

        {#if open[w.name]}
          <div class="body" transition:slide={{ duration: 160 }}>
            {#if !copies[w.name]}
              <div class="state small"><i class="ti ti-loader spin"></i></div>
            {:else}
              {@const items = rows(w.name)}
              {#if remote[w.name] === 'loading'}
                <p class="note"><i class="ti ti-loader spin"></i> {t('wb.checkingCloud')}</p>
              {:else if items.length === 0}
                <p class="note">{t('wb.noCopiesHint')}</p>
              {/if}
              <ul class="list">
                {#each items as r (r.key)}
                  <li>
                    <div class="c-tx">
                      <b>{formatDateTime(r.at)}</b>
                      <span>{formatAgo(r.at)}{#if r.local}{' · '}{formatMegabytes(r.local.sizeMB)} · {kindLabel(r.local)}{:else if r.cloud}{' · ' + r.cloud.deviceName}{/if}</span>
                    </div>
                    {#if r.local}<span class="chip"><i class="ti ti-device-desktop"></i> {t('wb.badgePc')}</span>{/if}
                    {#if r.cloud}<span class="chip"><i class="ti ti-cloud"></i> {t('wb.badgeCloud')}</span>{/if}
                    <button class="btn btn-ghost btn-sm" onclick={() => restore(w.name, r)} disabled={running || sending[w.name]}
                            use:launcherTip={running ? t(kind === 'server' ? 'wb.serverRunning' : 'wb.gameRunning') : ''}>
                      <i class="ti ti-history"></i> {t('wb.restore')}
                    </button>
                    {#if r.local}
                      <button class="ibtn" onclick={() => saveAs(w.name, r.local!)} aria-label={t('wb.saveAs')} use:launcherTip={t('wb.saveAs')}><i class="ti ti-download"></i></button>
                    {/if}
                    {#if hasCloudAccount() && !r.cloud && r.local?.id === copies[w.name][0]?.id}
                      <button class="ibtn" onclick={() => send(w.name)} disabled={sending[w.name]} aria-label={t('wb.send')} use:launcherTip={t('wb.send')}><i class="ti {sending[w.name] ? 'ti-loader spin' : 'ti-cloud-upload'}"></i></button>
                    {/if}
                    <button class="ibtn danger" onclick={() => removeRow(w.name, r)} disabled={sending[w.name]} aria-label={t('wb.delete')} use:launcherTip={t('wb.delete')}><i class="ti ti-trash"></i></button>
                  </li>
                {/each}
              </ul>
            {/if}
          </div>
        {/if}
      </article>
    {:else}
      <div class="state">{t('wm.nothing')}</div>
    {/each}
  {/if}

  {#if gone.length}
    <section class="gone">
      <h4><i class="ti ti-trash"></i> {t('wm.goneTitle')}</h4>
      {#each gone as d (d.name)}
        <div class="g-row" class:focused={focused === d.name} data-world={d.name}>
          {#if d.icon}<img class="ic sm" src={d.icon} alt="" />{:else}<span class="ic sm"><i class="ti ti-world"></i></span>{/if}
          <div class="c-tx"><b>{d.title || d.name}</b><span use:launcherTip={t('wm.folderTip')}><i class="ti ti-folder"></i> {d.name}</span><span>{t('wb.copies', { n: d.count })} · {formatMegabytes(d.sizeMB)} · {t('wb.lastCopy', { ago: formatAgo(d.last) })}</span></div>
          <button class="btn btn-ghost btn-sm" onclick={() => restoreGone(d)} disabled={running || sending[d.name]}><i class="ti {sending[d.name] ? 'ti-loader spin' : 'ti-arrow-back-up'}"></i> {t('wb.restore')}</button>
        </div>
      {/each}
    </section>
  {/if}
</div>

{#if importOpen}
  {#key dropped}
    <ImportWorldModal {kind} {id} {owner} path={dropped[0]} taken={worlds.map((w) => w.name)} onimported={reload}
      onclose={() => { dropped = dropped.slice(1); importOpen = dropped.length > 0 }} />
  {/key}
{/if}
{#if linking}
  <ShortcutDialog open packId={id} packName={titleOf(linking.world)} world={linking.world.name} accounts={linking.accounts} onClose={() => (linking = null)}
    onCreate={(sc) => toast(t('wm.shortcutDone', { world: sc.name }), 'success')} onRemove={() => toast(t('pack.shortcutRemoved'), 'success')} />
{/if}
{#if deleting}
  <DeleteWorldModal {kind} {id} world={deleting} onclose={() => (deleting = null)} ondeleted={reload} />
{/if}

{#if settingsWorld}
  <WorldBackupSettingsModal {kind} {id} world={settingsWorld} onclose={() => (settingsOf = null)} onchanged={() => { delete remote[settingsWorld.name]; void reload() }} />
{/if}
{#if restoring}
  <WorldRestoreModal {kind} {id} world={restoring.world} copy={restoring.copy} taken={worlds.map((w) => w.name)}
                     onclose={() => (restoring = null)} onchanged={reload} />
{/if}

<style>
  .wb { display: flex; flex-direction: column; gap: 12px; flex: 1 1 0; min-height: 0; overflow-y: auto; padding: 2px 4px 8px 2px; }
  .wb > * { flex-shrink: 0; }
  .head { display: flex; align-items: center; gap: 12px; }
  .head-ic {
    width: 38px; height: 38px; border-radius: 12px; flex: none; display: grid; place-items: center; font-size: 19px;
    color: var(--pcol, var(--orange)); background: color-mix(in srgb, var(--pcol, var(--orange)) 14%, transparent);
  }
  .head-tx { flex: 1; min-width: 0; }
  .head-tx h3 { margin: 0; font: 800 16px/1.2 var(--font-ui); color: var(--text); }
  .head-tx p { margin: 3px 0 0; font: 500 12px/1.3 var(--font-ui); color: var(--text-mute); }
  .ibtn {
    width: 32px; height: 32px; border-radius: 10px; flex: none; display: grid; place-items: center; cursor: pointer;
    border: 1px solid var(--border); background: var(--bg-card); color: var(--text-mute); font-size: 15px;
  }
  .ibtn:hover { background: var(--hover); color: var(--text); }
  .ibtn:disabled { opacity: .4; cursor: default; }
  .ibtn.danger:hover:not(:disabled) { background: rgba(239, 68, 68, .12); color: var(--red, #ef4444); }
  .banner {
    display: flex; align-items: center; gap: 10px; padding: 10px 14px; border-radius: 12px; font-size: 12.5px;
    background: rgba(234, 179, 8, .08); border: 1px solid rgba(234, 179, 8, .22); color: var(--text-mute);
  }
  .banner i { color: var(--yellow, #eab308); }
  .state { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 36px 20px; text-align: center; font-size: 13px; color: var(--text-mute); }
  .state b { color: var(--text); }
  .state.small { padding: 12px; }
  .big { font-size: 32px; color: var(--text-dim); }
  .world { border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); overflow: hidden; }
  .world.focused, .g-row.focused { border-color: var(--orange); box-shadow: inset 0 0 0 2px var(--orange); animation: found .7s ease-in-out 3; }
  @keyframes found { 50% { background: color-mix(in srgb, var(--orange) 16%, var(--bg-card)); } }
  .find { display: flex; align-items: center; gap: 7px; width: 190px; height: 34px; padding: 0 11px; border-radius: 10px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text-dim); }
  .find input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); font: 500 12.5px var(--font-ui); }
  .top { display: flex; align-items: center; flex-wrap: wrap; gap: 14px; padding: 14px 14px 12px; }
  .pic { padding: 0; border: 0; background: none; border-radius: 14px; cursor: pointer; transition: transform .18s var(--ease-out); }
  .pic:hover { transform: scale(1.05); }
  .ic { display: block; width: 64px; height: 64px; border-radius: 14px; flex: none; image-rendering: pixelated; }
  .ic.sm { width: 38px; height: 38px; border-radius: 10px; }
  span.ic { display: grid; place-items: center; font-size: 28px; color: var(--pcol, var(--orange)); background: color-mix(in srgb, var(--pcol, var(--orange)) 13%, transparent); }
  span.ic.sm { font-size: 18px; }
  .info { flex: 1; min-width: 200px; display: flex; flex-direction: column; gap: 6px; }
  .name { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; font-weight: 700; font-size: 15px; color: var(--text); overflow-wrap: anywhere; }
  .meta { display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 12px; color: var(--text-mute); }
  .meta span { display: inline-flex; align-items: center; gap: 5px; }
  .meta i { font-size: 14px; color: var(--green); }
  .meta i.dim, .meta .dir i { color: var(--text-dim); }
  .dir { font-family: var(--font-mono); font-size: 11.5px; }
  .tiles { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; padding: 0 14px 14px; }
  .tile { display: inline-flex; align-items: center; gap: 7px; height: 34px; padding: 0 13px; border-radius: 10px; border: 1px solid var(--border); background: var(--hover); color: var(--text); font: 600 12.5px var(--font-ui); cursor: pointer; transition: border-color .15s, background .15s; }
  .tile i { font-size: 16px; color: var(--pcol, var(--orange)); }
  .tile:hover { border-color: color-mix(in srgb, var(--pcol, var(--orange)) 55%, transparent); background: var(--hover-strong); }
  .tile.idle { color: var(--text-mute); }
  .tile.idle i, .tile .ti-chevron-down { color: var(--text-dim); }
  .tile .ti-chevron-down { font-size: 14px; transition: transform .18s; }
  .tile .turned { transform: rotate(180deg); }
  .gap { flex: 1; }
  .gone { margin-top: 6px; }
  .gone h4 { display: flex; align-items: center; gap: 7px; margin: 0 0 8px; font: 700 12.5px var(--font-ui); color: var(--text-mute); }
  .g-row { display: flex; align-items: center; gap: 12px; padding: 9px 12px; border: 1px dashed var(--border-hi); border-radius: 13px; }
  .g-row + .g-row { margin-top: 6px; }
  .g-row .ic { opacity: .7; }
  .chip.bad { background: rgba(239, 68, 68, .13); color: var(--red); }
  .chip { font-size: var(--fs-min); padding: 2px 7px; border-radius: 999px; background: var(--hover); color: var(--text-mute); }
  .chip.ok { background: rgba(34, 197, 94, .12); color: var(--green, #22c55e); }
  .btns { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  .warn, .note { margin: 0; padding: 0 14px 10px; font-size: 12px; color: var(--text-mute); }
  .warn { color: var(--yellow, #eab308); }
  .body { border-top: 1px solid var(--border); background: var(--bg-panel); padding: 8px 14px 12px; }
  .body .note { padding: 8px 0; }
  .list { list-style: none; margin: 0; padding: 0; max-height: min(340px, 45vh); overflow-y: auto; }
  .list li { display: flex; align-items: center; gap: 8px; padding: 9px 0; }
  .list li + li { border-top: 1px solid var(--border); }
  .c-tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  .c-tx b { font-size: 13px; color: var(--text); }
  .c-tx span { font-size: 12px; color: var(--text-mute); }
  .wb :global(.spin) { animation: wb-spin 1s linear infinite; }
  @keyframes wb-spin { to { transform: rotate(360deg); } }
</style>
