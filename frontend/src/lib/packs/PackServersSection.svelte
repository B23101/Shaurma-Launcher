<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { recallCount, rememberCount } from '../ui/listMemory'
  import { tip as launcherTip } from '../friends/tooltip'

  import { t } from '../i18n.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import ServerAddressPicker from '../servers/ServerAddressPicker.svelte'
  import { flip } from 'svelte/animate'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { App } from '../wails'
  import { packAsset } from './packAssets.svelte'
  import { parseMotdSegments, stripMotdCodes } from '../servers/motd'
  import { windowVisibility } from '../ui/visible.svelte'
  import type { InstanceServer, ServerPing, BuildView, BuildKind } from '../types'
  import UiModal from '../ui/UiModal.svelte'
  import PackPicker from './PackPicker.svelte'
  import SelectField from '../ui/SelectField.svelte'
  import { tip } from '../friends/tooltip'
  import type { PackRow, PackFolderRow, PackPickerItem } from './PackPicker.svelte'
  import SearchField from '../ui/SearchField.svelte'

  let { packId, packName = '', disabled = false, allBuilds, packPicker = null, onServersChanged = () => {}, activeAccountId = '', stickyTop = 0, onPlay } = $props<{
    packId: string
    packName?: string
    disabled?: boolean
    allBuilds?: BuildView[]
    packPicker?: {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    } | null
    onServersChanged?: () => void
    stickyTop?: number
    activeAccountId?: string
    onPlay: (packId: string, address: string) => void
  }>()

  let servers = $state<InstanceServer[]>([])
  let loading = $state(true)
  let loadError = $state('')
  let query = $state('')
  let pings = $state<Record<string, ServerPing | null>>({})

  // Адреси серверів приховані за замовчуванням (стрім, скріншоти); показ — перемикачем, запам'ятовується.
  const ADDR_KEY = 'packServers.showAddresses'
  let showAddresses = $state(typeof localStorage !== 'undefined' && localStorage.getItem(ADDR_KEY) === '1')
  function toggleAddresses() {
    showAddresses = !showAddresses
    try { localStorage.setItem(ADDR_KEY, showAddresses ? '1' : '0') } catch {}
  }
  const P2P_SUFFIX = '.play.shaurma-launcher.org'
  function hostOf(addr: string): string {
    let h = (addr || '').trim().toLowerCase()
    if (h.startsWith('[')) return h.slice(1, h.indexOf(']') > 0 ? h.indexOf(']') : undefined)
    const i = h.lastIndexOf(':')
    if (i > 0 && h.indexOf(':') === i) h = h.slice(0, i)
    return h.replace(/\.$/, '')
  }
  function serverKind(s: { address: string }, pr?: ServerPing | null): 'p2p' | 'local' | 'remote' {
    const h = hostOf(s.address)
    if (pr?.p2p || h.endsWith(P2P_SUFFIX)) return 'p2p'
    if (h === 'localhost' || h === '::1' || h.startsWith('127.') || h.startsWith('192.168.') || h.startsWith('10.') || /^172\.(1[6-9]|2\d|3[01])\./.test(h)) return 'local'
    return 'remote'
  }
  /** Назва без адреси: якщо назви немає або вона і є адресою — тип сервера. */
  function displayName(s: { name?: string; address: string }, pr?: ServerPing | null): string {
    const n = (s.name || '').trim()
    if (n && (showAddresses || n.toLowerCase() !== s.address.trim().toLowerCase())) return n
    if (showAddresses) return s.address
    const k = serverKind(s, pr)
    return k === 'p2p' ? t('pack.servers.kindP2P') : k === 'local' ? t('pack.servers.kindLocal') : t('pack.servers.kindRemote')
  }
  /** Причина офлайну зрозумілою мовою. */
  function offlineReason(pr: ServerPing): string {
    if (pr.state && pr.state !== 'offline' && pr.state !== 'online') {
      const key = 'p2p.rej.' + pr.state
      const txt = t(key)
      return txt && txt !== key ? txt : (pr.error || t('pack.servers.noResponse'))
    }
    return t('pack.servers.noResponse')
  }
  let pingingAll = $state(false)
  let selected = $state<Set<string>>(new Set())

  const onlineCount = $derived(servers.filter(s => pings[s.address]?.online).length)
  const checkedCount = $derived(servers.filter(s => pings[s.address] != null).length)

  function dedupeServers(list: InstanceServer[]): InstanceServer[] {
    const seen = new Set<string>()
    const out: InstanceServer[] = []
    for (const s of list) {
      if (!s.address || seen.has(s.address)) continue
      seen.add(s.address)
      out.push(s)
    }
    return out
  }

  async function load() {
    loading = true
    loadError = ''
    try {
      servers = dedupeServers((await App.ListPackServers(packId)) ?? [])
      rememberCount('servers:' + packId, servers.length)
    } catch (e) {
      loadError = String(e)
    }
    selected = new Set([...selected].filter(a => servers.some(s => s.address === a)))
    loading = false
    pingVisible()
  }

  let lastPackId = ''
  let refreshTimer: ReturnType<typeof setInterval> | undefined
  async function refreshFromDisk() {
    if (!windowVisibility.visible) return
    if (!packId) return
    try {
      const fresh = dedupeServers(await App.ListPackServers(packId))
      const cur = JSON.stringify(servers.map(s => ({ a: s.address, n: s.name })))
      const next = JSON.stringify(fresh.map(s => ({ a: s.address, n: s.name })))
      if (cur !== next) {
        servers = fresh
        selected = new Set([...selected].filter(a => fresh.some(s => s.address === a)))
        pingVisible()
      }
    } catch { }
  }
  $effect(() => {
    if (packId && packId !== lastPackId) {
      lastPackId = packId
      load()
      clearInterval(refreshTimer)
      refreshTimer = setInterval(refreshFromDisk, 5000)
    }
  })
  $effect(() => () => clearInterval(refreshTimer))

  let statusFilter = $state<'all' | 'online' | 'offline'>('all')
  let sortBy = $state<'order' | 'name' | 'status' | 'players'>('order')
  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase()
    let list = q
      ? servers.filter(s => (s.name || '').toLowerCase().includes(q) || (s.address || '').toLowerCase().includes(q))
      : servers.slice()
    list = dedupeServers(list)
    if (statusFilter === 'online') list = list.filter(s => pings[s.address]?.online === true)
    else if (statusFilter === 'offline') list = list.filter(s => !(pings[s.address]?.online === true))
    if (sortBy === 'name') {
      return list.sort((a, b) => (a.name || a.address).localeCompare(b.name || b.address, undefined, { sensitivity: 'base' }))
    }
    if (sortBy === 'status') {
      return list.sort((a, b) => Number(pings[b.address]?.online === true) - Number(pings[a.address]?.online === true) || (a.name || a.address).localeCompare(b.name || b.address))
    }
    if (sortBy === 'players') {
      return list.sort((a, b) => (pings[b.address]?.players ?? 0) - (pings[a.address]?.players ?? 0))
    }
    return list
  })

  async function pingVisible() {
    if (!servers.length) return
    const addrs = servers.map(s => s.address)
    for (const a of addrs) pings = { ...pings, [a]: null }
    try {
      const result = await App.PingServers(addrs)
      pings = { ...pings, ...result }
    } catch {
      const fallback: Record<string, ServerPing> = {}
      for (const a of addrs) fallback[a] = { online: false, error: t('pack.game.pingError') }
      pings = { ...pings, ...fallback }
    }
  }

  async function pingAll() {
    if (!servers.length || pingingAll) return
    pingingAll = true
    await pingVisible()
    toast(t('pack.servers.pingedAll'), 'success')
    pingingAll = false
  }

  let dragAddress = $state<string | null>(null)
  let dragOverAddress = $state<string | null>(null)
  let dragOverPos = $state<'before' | 'after' | null>(null)

  function onDragStart(e: DragEvent, address: string) {
    dragAddress = address
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move'
      e.dataTransfer.setData('text/plain', address)
    }
  }

  function onDragOverCard(e: DragEvent, address: string) {
    if (!dragAddress || dragAddress === address) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const pos = (e.clientY - rect.top) / (rect.height || 1) < 0.5 ? 'before' : 'after'
    dragOverAddress = address
    dragOverPos = pos
  }

  async function onDrop(e: DragEvent) {
    e.preventDefault()
    const from = dragAddress
    const to = dragOverAddress
    const pos = dragOverPos
    dragAddress = null
    dragOverAddress = null
    dragOverPos = null
    if (!from || !to || from === to) return

    const order = servers.map(s => s.address)
    const fromIdx = order.indexOf(from)
    const toIdx = order.indexOf(to)
    if (fromIdx < 0 || toIdx < 0) return

    order.splice(fromIdx, 1)
    const newToIdx = order.indexOf(to)
    order.splice(pos === 'before' ? newToIdx : newToIdx + 1, 0, from)

    const byAddr = new Map(servers.map(s => [s.address, s]))
    servers = order.map(a => byAddr.get(a)!).filter(Boolean)

    try {
      await App.ReorderPackServers(packId, order)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      load()
    }
  }

  function onDragEnd() {
    dragAddress = null
    dragOverAddress = null
    dragOverPos = null
  }

  // Закріплення.
  async function togglePin(s: InstanceServer) {
    servers = servers.map(x => x.address === s.address ? { ...x, pinned: !x.pinned } : x)
    try {
      await App.TogglePinPackServer(packId, s.address)
      onServersChanged()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      load()
    }
  }

  // Видалення.
  async function removeServer(s: InstanceServer) {
    const ok = await confirmDialog(t('pack.servers.remove'), s.name || s.address, {
      confirmLabel: t('pack.servers.remove'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    try {
      await App.RemovePackServer(packId, s.address)
      servers = servers.filter(x => x.address !== s.address)
      toast(t('pack.servers.removed'), 'success')
      onServersChanged()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function playOn(s: InstanceServer) {
    await onPlay(packId, s.address)
  }

  // Версія гри цієї збірки — для фільтра «лише сумісні» у виборі сервера.
  const packMcVersion = $derived((allBuilds ?? []).find((b: BuildView) => b.build.id === packId)?.build.mcVersion ?? '')

  let editorOpen = $state(false)
  let editingAddress = $state<string | null>(null)
  let formName = $state('')
  let formAddress = $state('')
  let formResourcePolicy = $state<'ask' | 'accept' | 'reject'>('ask')

  function openAddModal() {
    editingAddress = null; formName = ''; formAddress = ''; formResourcePolicy = 'ask'; editorOpen = true
  }
  function openEditModal(s: InstanceServer) {
    editingAddress = s.address; formName = s.name; formAddress = s.address; formResourcePolicy = 'ask'; editorOpen = true
  }
  function closeEditor() { editorOpen = false }

  async function submitEditor() {
    const address = formAddress.trim()
    if (!address) { toast(t('pack.servers.nameRequired'), 'error'); return }
    try {
      if (editingAddress) {
        await App.UpdatePackServer(packId, editingAddress, formName.trim(), address)
        toast(t('pack.servers.updated'), 'success')
      } else {
        await App.AddPackServer(packId, formName.trim(), address)
        toast(t('pack.servers.added'), 'success')
      }
      editorOpen = false; await load(); onServersChanged()
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }

  let copyModalOpen = $state(false)
  let copySources = $state<InstanceServer[]>([])
  let copyTargetId = $state('')
  let copyQuery = $state('')
  let copyExisting = $state<Set<string>>(new Set())
  let copyChecking = $state(false)

  interface CopyTarget {
    id: string; name: string; color: string; icon?: string; iconUrl?: string
    kind: BuildKind; loaderType: string; mcVersion: string
  }

  const copyTargets = $derived.by((): CopyTarget[] =>
    (allBuilds ?? [])
      .filter((b: BuildView) => b.build.id !== packId)
      .map((b: BuildView) => ({
        id: b.build.id, name: b.build.name, color: b.build.color || 'var(--orange)',
        icon: b.build.icon, iconUrl: b.build.iconUrl, kind: b.build.kind,
        loaderType: b.build.loaderType, mcVersion: b.build.mcVersion,
      }))
  )

  const filteredCopyTargets = $derived.by((): CopyTarget[] => {
    const q = copyQuery.trim().toLowerCase()
    return q ? copyTargets.filter(c => c.name.toLowerCase().includes(q)) : copyTargets
  })

  const copyAllowedIds = $derived.by(() => {
    const s = new Set<string>()
    for (const b of allBuilds ?? []) { if (b.build.id !== packId) s.add(b.build.id) }
    return s
  })

  function toggleSelected(address: string) {
    const next = new Set(selected)
    if (next.has(address)) next.delete(address); else next.add(address)
    selected = next
  }

  function openBatchCopy() {
    const list = servers.filter(s => selected.has(s.address))
    if (!list.length) { toast(t('pack.servers.copySelectFirst'), 'error'); return }
    openCopyModal(list)
  }

  function openCopyModal(list: InstanceServer[]) {
    copySources = list; copyTargetId = ''; copyQuery = ''; copyExisting = new Set(); copyModalOpen = true
  }

  async function selectCopyTarget(id: string) {
    copyTargetId = id; copyChecking = true
    try {
      const list = await App.ListPackServers(id)
      copyExisting = new Set(list.map(s => s.address))
    } catch { copyExisting = new Set() }
    copyChecking = false
  }

  const copyCount = $derived(copySources.length)

  async function submitCopy() {
    const addrs = copySources.map(s => s.address)
    if (!addrs.length || !copyTargetId) return
    const target = copyTargets.find(p => p.id === copyTargetId)
    const targetName = target?.name ?? copyTargetId
    try {
      const results = await App.CopyServersToPack(packId, addrs, copyTargetId)
      const copied = results.filter(r => r.copied)
      const errs = results.filter(r => !r.copied)
      const fresh = copied.filter(r => !r.exists).length
      const ex = copied.length - fresh
      copyModalOpen = false; selected = new Set(); await load()
      if (errs.length) {
        toast(t('pack.servers.copyDoneMany', { name: targetName, ok: fresh, ex }) + ' — ' + errs[0].error, 'error')
      } else {
        toast(t('pack.servers.copyDoneMany', { name: targetName, ok: fresh, ex }), 'success')
      }
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }
</script>

<section class="server-section" aria-label={t('pack.tab.servers')}>
<div class="mods-toolbar server-toolbar" style={`--mt-top:${stickyTop}px`}>
  <div class="mt-group mt-group-main">
    <SearchField bind:value={query} ariaLabel={t('pack.servers.search')} placeholder={t('pack.servers.search')} />
    <SelectField
      value={statusFilter}
      options={[
        { value: 'all',     label: `${t('pack.servers.filterAll')} · ${servers.length}` },
        { value: 'online',  label: checkedCount ? `${t('pack.servers.filterOnline')} · ${onlineCount}` : t('pack.servers.filterOnline') },
        { value: 'offline', label: checkedCount ? `${t('pack.servers.filterOffline')} · ${checkedCount - onlineCount}` : t('pack.servers.filterOffline') },
      ]}
      onchange={(v: string) => statusFilter = v as 'all' | 'online' | 'offline'}
      minWidth="130px"
      ariaLabel={t('pack.servers.filterAll')}
    />
    <SelectField
      value={sortBy}
      options={[
        { value: 'order',   label: t('pack.servers.sortOrder') },
        { value: 'name',    label: t('pack.servers.sortName') },
        { value: 'status',  label: t('pack.servers.sortStatus') },
        { value: 'players', label: t('pack.servers.sortPlayers') },
      ]}
      onchange={(v: string) => sortBy = v as 'order' | 'name' | 'status' | 'players'}
      minWidth="130px"
      ariaLabel={t('pack.servers.sortOrder')}
    />
  </div>
  <div class="mt-group mt-group-actions">
    <div class="tool-cluster" role="toolbar" aria-label={t('pack.tab.servers')}>
      <button onclick={toggleAddresses} class:active={showAddresses} aria-pressed={showAddresses}
              use:tip={showAddresses ? t('pack.servers.hideAddr') : t('pack.servers.showAddr')}
              aria-label={showAddresses ? t('pack.servers.hideAddr') : t('pack.servers.showAddr')}>
        <i class="ti {showAddresses ? 'ti-eye' : 'ti-eye-off'}"></i>
      </button>
      <button onclick={pingAll} disabled={pingingAll || !servers.length} use:tip={pingingAll ? t('pack.servers.pinging') : t('pack.servers.pingAll')} aria-label={t('pack.servers.pingAll')}>
        <i class="ti {pingingAll ? 'ti-loader spin' : 'ti-refresh'}"></i>
      </button>
      <button class="tc-copy" onclick={openBatchCopy} disabled={!servers.length} use:tip={t('pack.servers.copyTo')} aria-label={t('pack.servers.copyTo')}>
        <i class="ti ti-copy"></i>
        {#if selected.size}<span class="srv-sel-count">{selected.size}</span>{/if}
      </button>
    </div>
    <button class="btn btn-primary btn-sm" onclick={openAddModal}><i class="ti ti-plus"></i> {t('pack.servers.add')}</button>
  </div>
</div>

<div class="server-list" aria-busy={loading}>
{#if loading}
  <SkeletonRows count={recallCount('servers:' + packId, 3)} height={74} />
{:else if loadError}
  <EmptyState icon="ti-alert-circle" color="var(--red)" title={loadError}>
    {#snippet actions()}<button class="btn btn-secondary" onclick={load}>{t('pack.servers.retry')}</button>{/snippet}
  </EmptyState>
{:else if !servers.length}
  <EmptyState icon="ti-server-2" title={t('pack.servers.empty')}>
    {#snippet actions()}<button class="btn btn-primary" onclick={openAddModal}><i class="ti ti-plus"></i>{t('pack.servers.add')}</button>{/snippet}
  </EmptyState>
{:else if !filtered.length}
  <EmptyState icon="ti-search-off" title={t('pack.servers.noResultsFor', { query })}>
    {#snippet actions()}<button class="btn btn-secondary" onclick={() => { query = ''; statusFilter = 'all' }}>{t('pack.servers.clearFilters')}</button>{/snippet}
  </EmptyState>
{:else}
  {#each filtered as s, i (s.address)}
    {@const pr = pings[s.address]}
    {@const isDragging = dragAddress === s.address}
    {@const isDropTarget = dragOverAddress === s.address && dragAddress !== s.address}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="srv-card"
      class:online={pr?.online === true}
      class:dragging={isDragging}
      class:drop-before={isDropTarget && dragOverPos === 'before'}
      class:drop-after={isDropTarget && dragOverPos === 'after'}
      class:sel={selected.has(s.address)}
      style="--drop-c:var(--orange);animation-delay:{Math.min(i,10)*22}ms"
      draggable="true"
      ondragstart={(e) => onDragStart(e, s.address)}
      ondragover={(e) => onDragOverCard(e, s.address)}
      ondrop={onDrop}
      ondragend={onDragEnd}
      animate:flip={{ duration: 220 }}
    >
      <div class="srv-card-accent"></div>

      <button
        type="button"
        role="checkbox"
        aria-checked={selected.has(s.address)}
        class="srv-check"
        class:checked={selected.has(s.address)}
        onclick={(e: any) => { e.stopPropagation(); toggleSelected(s.address) }}
        aria-label={t('pack.servers.selectForCopy') + ': ' + (s.name || s.address)} use:launcherTip={t('pack.servers.selectForCopy')}
      >
        <i class="ti ti-check"></i>
      </button>

      <div class="srv-fav">
        {#if s.icon}
          <img src={s.icon} alt="" />
        {:else if pr?.favicon}
          <img src={pr.favicon} alt="" />
        {:else}
          <i class="ti ti-server-2"></i>
        {/if}
      </div>

      <div class="srv-info">
        <div class="srv-name">
          <span class="srv-name-text" use:launcherTip={displayName(s, pr)}>{displayName(s, pr)}</span>
          {#if serverKind(s, pr) === 'p2p'}<span class="chip p2p" use:launcherTip={t('pack.servers.p2pHint')}><i class="ti ti-affiliate"></i> P2P</span>{/if}
          {#if s.official}<span class="chip on">{t('pack.servers.official')}</span>{/if}
          {#if s.temp}
            <span class="chip temp" use:launcherTip={t('servers.tempServer.hint')}>
              <i class="ti ti-clock-play"></i> {t('servers.tempServer.badge')}
            </span>
          {/if}
          {#if s.pinned}<span class="chip pin"><i class="ti ti-pin"></i></span>{/if}
        </div>
        {#if showAddresses}
          <div class="srv-addr" use:launcherTip={s.address}>{s.address}</div>
        {:else}
          <div class="srv-addr hidden-addr"><i class="ti ti-eye-off"></i> {t('pack.servers.addrHidden')}</div>
        {/if}
        {#if pr && pr.online === false}
          <div class="srv-reason" class:p2p={serverKind(s, pr) === 'p2p'}>{offlineReason(pr)}</div>
        {:else if pr?.online && pr.motd}
          <div class="srv-motd" use:launcherTip={stripMotdCodes(pr.motd)}>{#each parseMotdSegments(pr.motd) as seg}<span style="color:{seg.color ?? 'inherit'}; font-weight:{seg.bold ? 700 : 'inherit'}; font-style:{seg.italic ? 'italic' : 'normal'}; text-decoration:{[seg.underline && 'underline', seg.strikethrough && 'line-through'].filter(Boolean).join(' ') || 'none'}">{seg.text}</span>{/each}</div>
        {/if}
      </div>

      <div class="srv-ping">
        {#if pr === null}
          <div class="srv-ping-off"><i class="ti ti-loader spin srv-ping-spin"></i><span>{t('pack.servers.checking')}</span></div>
        {:else if pr?.online}
          <div class="srv-ping-on">
            <span class="dot on"></span><span class="srv-status-label">{t('pack.servers.filterOnline')}</span>
            <span class="srv-ping-count">{pr.players ?? 0}<span class="srv-ping-max">/{pr.maxPlayers ?? 0}</span></span>
            {#if pr.latencyMs}<span class="srv-ping-ms" class:slow={pr.latencyMs > 250}>{t('pack.servers.latency', { ms: pr.latencyMs })}</span>{/if}
          </div>
        {:else if pr}
          <div class="srv-ping-off"><span class="dot off"></span><span>{t('pack.servers.offline')}</span></div>
        {/if}
      </div>

      <div class="srv-actions">
        <button class="srv-action-btn primary" onclick={() => playOn(s)} disabled={disabled} use:launcherTip={t('pack.servers.join')}>
          <i class="ti ti-player-play" aria-hidden="true"></i><span>{t('pack.servers.join')}</span>
        </button>
        <button class="srv-action-btn" onclick={() => openEditModal(s)} aria-label={t('pack.servers.edit')} use:launcherTip={t('pack.servers.edit')}>
          <i class="ti ti-pencil"></i>
        </button>
        <button class="srv-action-btn" onclick={() => openCopyModal([s])} aria-label={t('pack.servers.copyTo')} use:launcherTip={t('pack.servers.copyTo')}>
          <i class="ti ti-copy"></i>
        </button>
        <button class="srv-action-btn" class:pin-on={s.pinned} onclick={() => togglePin(s)} aria-label={s.pinned ? t('pack.servers.unpin') : t('pack.servers.pin')} use:launcherTip={s.pinned ? t('pack.servers.unpin') : t('pack.servers.pin')}>
          <i class="ti ti-pin"></i>
        </button>
        <button class="srv-action-btn danger" onclick={() => removeServer(s)} aria-label={t('pack.servers.remove')} use:launcherTip={t('pack.servers.remove')}>
          <i class="ti ti-trash"></i>
        </button>
      </div>

      <i class="ti ti-grip-vertical srv-grip"></i>
    </div>
  {/each}
{/if}

</div>
</section>

{#if editorOpen}
  <UiModal
    open={true}
    size="sm"
    title={editingAddress ? t('pack.servers.editTitle') : t('pack.servers.addTitle')}
    icon="ti-server-2"
    color="var(--orange)"
    onclose={closeEditor}
  >
        <div class="field">
          <label for="srv-name">{t('pack.servers.name')}</label>
          <input id="srv-name" class="input" bind:value={formName} placeholder={t('pack.servers.namePlaceholder')} />
        </div>
        <div class="field" style="margin-top:12px">
          <label for="srv-addr">{t('pack.servers.address')}</label>
          <div class="srv-addr-pick">
            <ServerAddressPicker value={formAddress} minWidth="100%" mcVersion={packMcVersion}
                                 placeholder={t('pack.servers.addressPlaceholder')} ariaLabel={t('pack.servers.address')}
                                 onchange={(v) => formAddress = v}
                                 onpick={(_a, name) => { if (!formName.trim()) formName = name }} />
          </div>
        </div>

        <div class="divider"></div>
        <div class="field">
          <!-- svelte-ignore a11y_label_has_associated_control -->
          <label>{t('pack.servers.resourcePacks')}</label>
          <div class="rl-sub" style="margin-bottom:8px">{t('pack.servers.resourcePacksHint')}</div>
          <div class="seg">
            <button class:active={formResourcePolicy === 'ask'} onclick={() => formResourcePolicy = 'ask'}>{t('pack.servers.resourceAsk')}</button>
            <button class:active={formResourcePolicy === 'accept'} onclick={() => formResourcePolicy = 'accept'}>{t('pack.servers.resourceAccept')}</button>
            <button class:active={formResourcePolicy === 'reject'} onclick={() => formResourcePolicy = 'reject'}>{t('pack.servers.resourceReject')}</button>
          </div>
        </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={closeEditor}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={submitEditor}><i class="ti ti-device-floppy"></i> {t('pack.servers.save')}</button>
    {/snippet}
  </UiModal>
{/if}

{#if copyModalOpen}
  <UiModal
    open={true}
    size="lg"
    title={t('pack.servers.copyToTitle')}
    icon="ti-copy"
    color="var(--violet)"
    onclose={() => copyModalOpen = false}
  >
        <div class="cp-src-list">
          {#each copySources as s (s.address)}
            <div class="cp-src-row">
              <div class="cp-src-ic">
                {#if s.icon}<img src={s.icon} alt="" />{:else}<i class="ti ti-server-2"></i>{/if}
              </div>
              <div class="cp-src-name">{displayName(s, pings[s.address])}</div>
              {#if showAddresses}<div class="cp-src-addr mono muted" use:launcherTip={s.address}>{s.address}</div>{/if}
              {#if copyChecking}
                <i class="ti ti-loader spin" style="flex-shrink:0"></i>
              {:else if copyExisting.has(s.address)}
                <span class="chip ex">{t('pack.servers.copyExists')}</span>
              {/if}
            </div>
          {/each}
        </div>
        <div class="rl-sub" style="margin-bottom:10px">{t('pack.servers.copyToHintMany', { n: copyCount })}</div>
        <div class="cp-search"><i class="ti ti-search"></i><input bind:value={copyQuery} placeholder={t('pack.servers.search')} /></div>
        <div class="cp-list">
          {#if packPicker && packPicker.items.length > 0}
            <PackPicker
              items={packPicker.items}
              rowById={packPicker.rowById}
              folderById={packPicker.folderById}
              selected={copyTargetId}
              onselect={(id) => selectCopyTarget(id)}
              query={copyQuery}
              allowedIds={copyAllowedIds}
              subtitle={(r) => `${r.loader ?? ''} · ${r.mcVersion ?? ''}`}
              class="cp-pp"
            />
          {:else}
            {#each filteredCopyTargets as cp (cp.id)}
              {@const icon = packAsset(cp.iconUrl)}
              <button class="cp-item" class:sel={copyTargetId === cp.id} onclick={() => selectCopyTarget(cp.id)}>
                <div class="cp-ic" style="--pcol:{cp.color}">
                  {#if icon}
                    <img src={icon} alt="" loading="lazy" />
                  {:else}
                    <i class="ti {cp.icon || 'ti-puzzle'}"></i>
                  {/if}
                </div>
                <div class="cp-info">
                  <div class="cp-name">
                    <span>{cp.name}</span>
                    <span class="chip {cp.kind === 'shaurma' ? 'on' : 'g'}">{cp.kind === 'shaurma' ? t('shaurma') : t('custom')}</span>
                  </div>
                  <div class="cp-sub">{cp.loaderType} · {cp.mcVersion}</div>
                </div>
                <i class="ti ti-check cp-check"></i>
              </button>
            {:else}
              <div class="srv-empty"><i class="ti ti-search-off"></i><div>{t('pack.servers.noResultsFor', { query: copyQuery })}</div></div>
            {/each}
          {/if}
        </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => copyModalOpen = false}>{t('cancel')}</button>
      <button class="btn btn-primary" disabled={!copyTargetId || copyChecking} onclick={submitCopy}><i class="ti ti-copy"></i> {t('pack.servers.copyToConfirmMany', { n: copyCount })}</button>
    {/snippet}
  </UiModal>
{/if}

<style>
  .mods-toolbar {
    display: flex; align-items: center; flex-wrap: wrap; gap: 8px 10px;
    position: sticky; top: var(--mt-top, 0px); z-index: 18;
    margin: -4px -4px 8px; padding: 8px 4px 10px;
    background: linear-gradient(180deg,
      color-mix(in srgb, var(--bg-page) 92%, transparent) 0%,
      color-mix(in srgb, var(--bg-page) 78%, transparent) 100%);
    backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
    border-radius: 0 0 var(--r-lg) var(--r-lg);
  }
  .mt-group { display: flex; align-items: center; gap: 8px; }
  .mt-group-main { flex: 1 1 360px; min-width: 0; }
  .mt-group-actions { flex: 0 1 auto; margin-left: auto; justify-content: flex-end; flex-wrap: wrap; }
  .mt-group-actions .btn { height: 36px; white-space: nowrap; }
  .tool-cluster > .tc-copy { position: relative; }
  .tc-copy .srv-sel-count { position: absolute; top: -5px; right: -5px; padding: 0 5px; }

  .srv-card.drop-before::before,
  .srv-card.drop-after::after {
    content: '';
    position: absolute;
    left: 6px; right: 6px;
    height: 3px;
    border-radius: 3px;
    background: var(--drop-c, var(--orange));
    box-shadow: 0 0 10px color-mix(in srgb, var(--drop-c, var(--orange)) 65%, transparent);
    z-index: 6;
    pointer-events: none;
    animation: srv-drop-line-in .13s ease both;
  }
  .srv-card.drop-before::before { top: -5px; }
  .srv-card.drop-after::after { bottom: -5px; }
  @keyframes srv-drop-line-in {
    from { opacity: 0; transform: scaleX(.6); }
    to   { opacity: 1; transform: scaleX(1); }
  }
  .srv-card.drop-before, .srv-card.drop-after {
    box-shadow: 0 0 0 2px var(--drop-c, var(--orange)), 0 8px 24px color-mix(in srgb, var(--drop-c, var(--orange)) 26%, transparent);
    transform: translateY(-1px);
  }

  .srv-card {
    position: relative;
    display: flex; align-items: center; gap: 12px;
    padding: 9px 14px; margin-bottom: 6px;
    border-radius: 12px;
    background: linear-gradient(
      135deg,
      color-mix(in srgb, var(--bg-card) 95%, transparent),
      color-mix(in srgb, var(--bg-card) 85%, transparent)
    );
    border: 1px solid var(--border);
    overflow: visible;
    transition:
      transform .2s cubic-bezier(.22,1.2,.36,1),
      border-color .15s,
      box-shadow .2s,
      background .15s,
      opacity .15s,
      margin .14s ease;
    cursor: grab;
    animation: srv-rise .3s cubic-bezier(.2,0,0,1) backwards;
  }
  @keyframes srv-rise {
    from { opacity: 0; transform: translateY(6px) scale(.99); }
    to   { opacity: 1; transform: translateY(0) scale(1); }
  }
  .srv-card:hover {
    transform: translateY(-1px);
    border-color: var(--border-hi);
    box-shadow: 0 6px 20px rgba(0,0,0,.22);
  }
  .srv-card:hover .srv-card-accent { opacity: 1; }
  .srv-card.dragging {
    opacity: .35;
    cursor: grabbing;
    border-style: solid;
    transform: scale(.98);
  }
  .srv-card.sel {
    border-color: rgba(var(--orange-rgb), .55);
    background: linear-gradient(135deg,
      color-mix(in srgb, var(--orange) 6%, var(--bg-card)),
      var(--bg-card)
    );
  }

  .srv-card-accent {
    position: absolute;
    left: 4px; top: 10px; bottom: 10px;
    width: 3px;
    border-radius: 999px;
    background: var(--orange);
    opacity: 0;
    transition: opacity .2s;
    box-shadow: 0 0 8px rgba(var(--orange-rgb), .6);
  }

  .srv-fav {
    width: 40px; height: 40px; min-width: 40px; border-radius: 10px;
    background: var(--bg-input-hi); display: flex; align-items: center; justify-content: center;
    font-size: 16px; overflow: hidden; color: var(--text-mute);
    border: 1px solid var(--border); flex-shrink: 0;
    transition: border-color .15s, box-shadow .2s;
  }
  .srv-card:hover .srv-fav {
    border-color: var(--border-hi);
    box-shadow: 0 2px 10px rgba(0,0,0,.2);
  }
  .srv-fav img { width: 100%; height: 100%; object-fit: cover; image-rendering: pixelated; }

  .srv-info { flex: 1; min-width: 0; }
  .srv-name { display: flex; align-items: center; gap: 7px; margin-bottom: 1px; }
  .srv-name-text { font-size: 13.5px; font-weight: 750; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .srv-addr { font-size: 12px; color: var(--text-mute); font-family: var(--font-mono); overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .srv-motd {
    margin-top: 3px; font-size: var(--fs-min); color: var(--text-mute); line-height: 1.3;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 420px;
    opacity: .85;
  }

  .srv-ping { display: flex; align-items: center; flex-shrink: 0; font-size: 11px; font-weight: 600; color: var(--text-mute); }
  .srv-ping-spin { color: var(--text-dim); font-size: 14px; }
  .srv-ping-on, .srv-ping-off { display: flex; align-items: center; gap: 6px; }
  .srv-ping-count { font-size: 11.5px; font-weight: 700; color: var(--text); }
  .srv-ping-max { font-weight: 400; color: var(--text-mute); }
  .dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; }
  .dot.on { background: var(--green); box-shadow: 0 0 8px var(--green); }
  .dot.off { background: var(--red); }

  .srv-check {
    width: 20px; height: 20px; flex-shrink: 0; margin: 0; padding: 0;
    border-radius: 6px; border: 1.5px solid var(--border-hi);
    background: var(--bg-input);
    display: flex; align-items: center; justify-content: center;
    color: transparent; cursor: pointer;
    transition: border-color .15s, background .15s, color .12s, transform .12s;
  }
  .srv-check i { font-size: 13px; line-height: 1; }
  .srv-check:hover { border-color: var(--orange); transform: scale(1.08); }
  .srv-check.checked {
    background: var(--orange); border-color: var(--orange); color: #fff;
  }
  .srv-check.checked:hover { background: color-mix(in srgb, var(--orange) 85%, #fff); }

  .srv-actions {
    display: flex; align-items: center; gap: 4px; flex-shrink: 0;
    margin-left: auto;
  }

  .srv-action-btn {
    width: 32px; height: 32px; border-radius: 9px; border: 1px solid var(--border);
    background: var(--bg-input); color: var(--text-mute); cursor: pointer;
    display: flex; align-items: center; justify-content: center; font-size: 13px;
    transition: background .12s, color .12s, border-color .12s, transform .12s;
    flex-shrink: 0;
  }
  .srv-action-btn:hover { background: var(--bg-input-hi); color: var(--text); border-color: var(--border-hi); transform: scale(1.08); }
  .srv-action-btn.primary { width:auto; padding:0 12px; gap:7px; font:700 12px var(--font-ui); background: var(--orange); color: #fff; border-color: transparent; }
  .srv-action-btn.primary:hover { background: color-mix(in srgb, var(--orange) 85%, #fff); box-shadow: 0 4px 14px rgba(var(--orange-rgb),.45); }
  .srv-action-btn.primary:disabled { opacity: .5; cursor: not-allowed; transform: none; }
  .srv-action-btn.danger:hover { background: rgba(239,68,68,.15); color: var(--red); border-color: rgba(239,68,68,.4); }
  .srv-action-btn.pin-on { color: var(--orange); border-color: rgba(var(--orange-rgb),.4); }
  .srv-action-btn.pin-on i.ti-pin { transform: rotate(45deg); }

  .srv-grip {
    color: var(--text-dim); font-size: 14px; opacity: 0; cursor: grab;
    transition: opacity .15s; flex-shrink: 0; margin-left: -4px;
  }
  .srv-card:hover .srv-grip { opacity: .6; }
  .srv-card:active .srv-grip { cursor: grabbing; }

  .srv-addr-pick, .srv-addr-pick :global(.sts) { width: 100%; display: block; }
  .chip.p2p { padding: 2px 6px; font-size: var(--fs-min); color: var(--blue, #6ea8ff); background: rgba(110,168,255,.12); border-color: rgba(110,168,255,.3); }
  .srv-addr.hidden-addr { font-family: inherit; display: flex; align-items: center; gap: 4px; opacity: .75; }
  .srv-reason { font-size: 12px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .srv-reason.p2p::before { content: '●'; color: var(--red, #e5484d); margin-right: 5px; font-size: 10px; }
  .srv-ping-ms { font-size: 11px; color: var(--text-mute); font-family: var(--font-mono); font-variant-numeric: tabular-nums; }
  .srv-ping-ms.slow { color: var(--orange); }
  .chip.pin { padding: 2px 6px; font-size: var(--fs-min); color: var(--orange); background: rgba(var(--orange-rgb),.12); border-color: rgba(var(--orange-rgb),.3); }
  .chip.temp { display: inline-flex; align-items: center; gap: 4px; padding: 2px 7px; font-size: var(--fs-min); color: #60a5fa; background: rgba(59, 130, 246, .13); border-color: rgba(59, 130, 246, .35); }


  .srv-empty { display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 50px 20px; color: var(--text-mute); font-size: 12.5px; text-align: center; }
  .srv-empty i { font-size: 28px; opacity: .5; }

  .srv-sel-count {
    background: var(--orange); color: #fff; border-radius: 999px;
    font-size: var(--fs-min); font-weight: 700; padding: 1px 7px; line-height: 1.5;
  }

  .field label { font-size: 12px; font-weight: 700; display: block; margin-bottom: 6px; }
  .rl-sub { font-size: 11px; color: var(--text-mute); line-height: 1.5; }
  .seg { display: flex; gap: 6px; }
  .seg button {
    flex: 1; padding: 8px 10px; border-radius: var(--r-sm); border: 1px solid var(--border);
    background: var(--bg-panel); color: var(--text-mute); font-family: inherit; font-size: 11.5px;
    font-weight: 700; cursor: pointer; transition: .15s;
  }
  .seg button.active { background: var(--orange); color: #fff; border-color: var(--orange); }
  .divider { height: 1px; background: var(--border); margin: 14px 0; }

  .cp-src-list {
    display: flex; flex-direction: column; gap: 6px; margin-bottom: 12px;
    max-height: 132px; overflow-y: auto; padding: 2px;
  }
  .cp-src-row {
    display: flex; align-items: center; gap: 10px; padding: 8px 12px;
    border-radius: var(--r-md); background: var(--bg-input); border: 1px solid var(--border);
    flex-shrink: 0; min-width: 0;
  }
  .cp-src-ic {
    width: 30px; height: 30px; min-width: 30px; border-radius: 8px; overflow: hidden;
    background: var(--bg-panel); display: flex; align-items: center; justify-content: center;
    font-size: 14px; color: var(--text-mute);
  }
  .cp-src-ic img { width: 100%; height: 100%; object-fit: cover; image-rendering: pixelated; }
  .cp-src-name { flex: 1; min-width: 0; font-size: 12.5px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .cp-src-addr { font-size: 11px; flex-shrink: 1; min-width: 0; max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chip.ex {
    padding: 2px 8px; font-size: var(--fs-min); font-weight: 700; border-radius: 6px;
    background: rgba(251,191,36,.12); border: 1px solid rgba(251,191,36,.35); color: rgb(251,191,36);
    flex-shrink: 0;
  }
  .cp-search {
    display: flex; align-items: center; gap: 8px;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-md);
    padding: 8px 12px; color: var(--text-mute); font-size: 12.5px; margin-bottom: 10px; flex-shrink: 0;
  }
  .cp-search input { flex: 1; background: transparent; border: none; color: var(--text); font-family: inherit; font-size: 12.5px; outline: none; }
  .cp-list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 6px; padding: 2px; }
  .cp-item {
    display: flex; align-items: center; gap: 12px; width: 100%;
    padding: 8px 10px; border: 1px solid var(--border); border-radius: var(--r-md);
    background: var(--bg-card); color: var(--text); font-family: inherit; text-align: left;
    cursor: pointer; transition: border-color .15s, background .15s;
  }
  .cp-item:hover { border-color: var(--border-hi); background: var(--hover); }
  .cp-item.sel { border-color: var(--orange); background: rgba(var(--orange-rgb),.08); }
  .cp-ic {
    width: 36px; height: 36px; min-width: 36px; border-radius: 10px;
    background: color-mix(in srgb, var(--pcol) 16%, var(--bg-input-hi));
    display: flex; align-items: center; justify-content: center; font-size: 17px;
    overflow: hidden; color: var(--pcol);
  }
  .cp-ic img { width: 100%; height: 100%; object-fit: cover; }
  .cp-info { flex: 1; min-width: 0; }
  .cp-name { display: flex; align-items: center; gap: 8px; font-size: 12.5px; font-weight: 700; white-space: nowrap; overflow: hidden; }
  .cp-name > span:first-child { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .cp-name .chip { padding: 2px 8px; font-size: var(--fs-min); flex-shrink: 0; }
  .cp-sub { font-size: var(--fs-min); color: var(--text-mute); font-family: var(--font-mono); margin-top: 2px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .cp-check { font-size: 16px; color: var(--text-dim); opacity: 0; flex-shrink: 0; transition: opacity .15s, color .15s; }
  .cp-item.sel .cp-check { opacity: 1; color: var(--orange); }

  .server-section { container-type:inline-size; min-width:0; }
  .server-toolbar { margin-bottom:12px; }
  .server-list { min-width:0; }
  .srv-card.online { border-color:color-mix(in srgb,var(--green) 22%,var(--border)); }
  .srv-card.online .srv-card-accent { background:var(--green); opacity:.75; box-shadow:none; }
  .srv-ping { padding:5px 9px; border-radius:8px; background:var(--bg-input); }
  .srv-status-label { font-size:11px; color:var(--green); }
  .srv-name { flex-wrap:wrap; }
  .srv-actions { flex-wrap:wrap; }
  .srv-empty { border:1px solid var(--border); border-radius:16px; background:var(--bg-card); }
  .srv-action-btn:focus-visible, .srv-check:focus-visible { outline:2px solid var(--orange); outline-offset:3px; }
  @container (max-width:820px) {
    .srv-card { flex-wrap:wrap; }
    .srv-info { flex-basis:calc(100% - 120px); }
    .srv-actions { margin-left:auto; }
    .srv-grip { display:none; }
      }
  @container (max-width:440px) {
    .srv-card { padding:9px 10px; gap:8px; }
    .srv-actions { width:100%; justify-content:flex-end; }
    .srv-action-btn.primary { margin-right:auto; }
    .srv-status-label { display:none; }
    }
  @media (prefers-reduced-motion:reduce) {
    .srv-card { animation:none !important; transition:none; }
    .srv-card:hover, .srv-action-btn:hover, .srv-check:hover { transform:none; }
  }
  @media (prefers-reduced-motion:no-preference) {
    .srv-action-btn:not(:disabled):active { transform:scale(.96); }
  }
  :global(html[data-animations="off"]) .srv-card,
  :global(html[data-performance-mode="on"]) .srv-card { animation:none; }
  :global(html[data-animations="off"]) .srv-card:hover,
  :global(html[data-performance-mode="on"]) .srv-card:hover,
  :global(html[data-animations="off"]) .srv-action-btn,
  :global(html[data-performance-mode="on"]) .srv-action-btn { transform:none !important; }


</style>
