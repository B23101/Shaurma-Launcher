<script lang="ts">
  import { cloudJob, cloudJobIcon, cloudJobText } from '../cloud/cloudStore.svelte'
  import { onDestroy } from 'svelte'
  import { createIceLogo } from '../winter/iceLogo'
  import { tip as launcherTip } from '../friends/tooltip'

  import { onMount } from 'svelte'
  import { fly, scale, fade, slide } from 'svelte/transition'
  import { flip } from 'svelte/animate'
  import { cubicOut } from 'svelte/easing'
  import { t } from '../i18n.svelte'
  import { accountPrefs } from '../account/accountPrefs.svelte'
  import { launchStageLabel, launchStageColor, launchStagePct, downloadStageLabel, downloadStageColor } from '../launch/launchStages'
  import { packAsset } from '../packs/packAssets.svelte'
  import AnimatedIcon from '../ui/AnimatedIcon.svelte'
  import FriendAvatar from '../friends/FriendAvatar.svelte'
  import { serverIcon } from '../servers/utils'
  import ProfileModal from '../account/ProfileModal.svelte'
  import { safeFolderIcon } from '../packs/folderMeta'
  import { App, on } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { aiBusyLabel } from '../aiagent/aiAgentEdit.svelte'
  import type { Account, BuildView, ServerView, LaunchProgress, PackFolder, SocialConn, SocialFriend, SocialPresenceEvent, SocialState } from '../types'
  import appIcon from '../../assets/images/appicon.png'
  import { theft } from '../mascot/theft.svelte'

  let logoPuffs = $state<{ id: string; dx: number; dy: number; hue: number }[]>([])
  let logoBoxEl = $state<HTMLDivElement | undefined>()

  const iceLogo = createIceLogo()
  onDestroy(iceLogo.destroy)
  const BESHANGA_CLICKS = 10
  const BESHANGA_MS = 3000
  let logoClickCount = 0
  let logoClickResetTimer: ReturnType<typeof setTimeout> | null = null
  let beshangaTimer: ReturnType<typeof setTimeout> | null = null
  let beshangaOn = $state(false)

  function triggerBeshanga() {
    document.documentElement.classList.add('beshanga')
    beshangaOn = true
    if (beshangaTimer) clearTimeout(beshangaTimer)
    beshangaTimer = setTimeout(() => {
      document.documentElement.classList.remove('beshanga')
      beshangaOn = false
    }, BESHANGA_MS)
  }

  function logoParty() {
    const el = logoBoxEl
    // Зимою замість веселки й beshanga — лід.
    const winter = document.documentElement.hasAttribute('data-winter')
    if (el) {
      el.classList.remove('sb-logo-pop')
      void el.offsetWidth
      el.classList.add('sb-logo-pop')
    }
    const n = winter ? 0 : 6
    const base = Date.now()
    logoPuffs = Array.from({ length: n }, (_, i) => ({
      id: base + '-' + i,
      dx: Math.round(Math.cos((i * Math.PI * 2) / n - Math.PI / 2) * 56),
      dy: Math.round(Math.sin((i * Math.PI * 2) / n - Math.PI / 2) * 56),
      hue: Math.round((i / n) * 360),
    }))

    logoClickCount++
    if (logoClickResetTimer) clearTimeout(logoClickResetTimer)
    logoClickResetTimer = setTimeout(() => { logoClickCount = 0 }, 2500)
    if (logoClickCount >= BESHANGA_CLICKS) {
      if (!winter) triggerBeshanga()
      else if (el) iceLogo.click(el, logoClickCount, BESHANGA_CLICKS)
      logoClickCount = 0
    } else if (winter && el) {
      iceLogo.click(el, logoClickCount, BESHANGA_CLICKS)
    }
  }

  let {
    instanceTab = $bindable('shaurma'),
    openFolderIds = $bindable<string[]>([]),
    accDropdownOpen = $bindable(false),
    sidebarCollapsed,
    sidebarWidth,
    sidebarScale,
    sbResizing,
    currentPage,
    deactivatedNavPage,
    deactivatedPackId,
    wardrobeVisible,
    isShaurmaEdition,
    builds,
    autoPackIds = new Set<string>(),
    tabPinned,
    tabUnpinned,
    sidebarOnlyPinned,
    sidebarHideCreate = '',
    sidebarHideSwitch = '',
    folderViews,
    layoutItems,
    launchProgress,
    migrateByPack,
    dragSrcId,
    dropTargetId,
    dropPos,
    dragPackColor,
    dragFolderId,
    dragFolderTarget,
    openPackId,
    suppressPackClick,
    accounts,
    activeAccountId,
    shaurmaFriendsVisible = false,
    friendsBadge = 0,
    networkOnline = true,
    pageIcons,
    pageTitles,
    navigate,
    openCreatePack,
    openImportPack,
    openCreateFolderModal,
    openPacksFolder,
    toggleSidebar,
    startSidebarResize,
    toggleAccDropdown,
    switchAccount,
    removeAccount,
    openRenameAccount,
    openCtxMenu,
    openFolderCtxMenu,
    packPointerDown,
    packPointerMove,
    folderPointerDown,
    folderPointerMove,
    pointerDragEnd,
    cancelGameInstall,
    packBtnAction,
    openPackPage,
    packIconSrc,
    shouldPauseIcon,
    loaderImgFor,
    glowClass,
    syncStageIcon,
    launchStageIcon,
    spBtnClass,
    spBtnTitle,
    packSubText,
    otherRunningAccounts,
    isPinned,
    headFor,
    activeAccount,
    onaddaccount,
  }: {
    instanceTab?: string
    openFolderIds?: string[]
    accDropdownOpen?: boolean
    sidebarCollapsed: boolean
    sidebarWidth: number
    sidebarScale: number
    sbResizing: boolean
    currentPage: string
    deactivatedNavPage: string | null
    deactivatedPackId: string | null
    wardrobeVisible: boolean
    isShaurmaEdition: boolean
    builds: BuildView[]
    autoPackIds?: Set<string>
    tabPinned: BuildView[]
    tabUnpinned: BuildView[]
    sidebarOnlyPinned: boolean
    sidebarHideCreate?: string
    sidebarHideSwitch?: string
    folderViews: { folder: PackFolder; packs: BuildView[] }[]
    layoutItems: { kind: 'pack' | 'folder'; id: string }[]
    launchProgress: Record<string, LaunchProgress>
    migrateByPack: Record<string, { done: number; total: number; currentFile: string; name: string; iconUrl: string; status: string }>
    dragSrcId: string | null
    dropTargetId: string | null
    dropPos: 'before' | 'after' | null
    dragPackColor: string
    dragFolderId: string | null
    dragFolderTarget: string | null
    openPackId: string | null
    suppressPackClick: boolean
    accounts: Account[]
    activeAccountId: string
    shaurmaFriendsVisible?: boolean
    friendsBadge?: number
    networkOnline?: boolean
    pageIcons: Record<string, string>
    pageTitles: Record<string, string>
    navigate: (page: string, resetBrowser?: boolean) => void
    openCreatePack: () => void
    openImportPack: () => void
    openCreateFolderModal: () => void
    openPacksFolder: () => void
    toggleSidebar: () => void
    startSidebarResize: (e: MouseEvent) => void
    toggleAccDropdown: () => void
    switchAccount: (id: string) => void
    removeAccount: (id: string) => void
    openRenameAccount: (acc: Account) => void
    openCtxMenu: (e: MouseEvent, id: string) => void
    openFolderCtxMenu: (e: MouseEvent, id: string) => void
    packPointerDown: (e: PointerEvent, id: string, color: string, fromFolder?: boolean) => void
    packPointerMove: (e: PointerEvent) => void
    folderPointerDown: (e: PointerEvent, id: string) => void
    folderPointerMove: (e: PointerEvent) => void
    pointerDragEnd: (e?: MouseEvent) => void
    cancelGameInstall: (instanceId: string) => void
    packBtnAction: (bv: BuildView) => void
    openPackPage: (id: string) => void
    packIconSrc: (icon: string | undefined) => string
    shouldPauseIcon: (icon: string | undefined, scope: 'sidebar' | 'grid' | 'folder', isSelected: boolean) => boolean
    loaderImgFor: (loaderType?: string) => string | undefined
    glowClass: (bv: BuildView, lp?: LaunchProgress | null) => string
    syncStageIcon: (bv: BuildView) => { icon: string; cls: string } | null
    launchStageIcon: (stage?: string) => { icon: string; cls: string } | null
    spBtnClass: (bv: BuildView) => string
    spBtnTitle: (bv: BuildView) => string
    packSubText: (bv: BuildView, lp?: LaunchProgress | null) => string
    otherRunningAccounts: (bv: BuildView | null | undefined) => Account[]
    isPinned: (id: string) => boolean
    headFor: (uuid?: string) => string
    activeAccount: () => Account | undefined
    onaddaccount: () => void
  } = $props()

  const friendsNavVisible = $derived(shaurmaFriendsVisible)

  const HEADS_MAX = 4
  let social = $state<SocialState | null>(null)
  let socialLoaded = false
  let dnd = $state(false)
  let presenceMode = $state('')
  let statusMenu = $state(false)
  let statusBusy = $state(false)
  let stRowEl: HTMLElement | undefined = $state()
  let stPos = $state({ left: 0, bottom: 0 })

  // джерело правди для статусу — реальний стан, а не припущення: • не ввійшли / немає з'єднання → «не в мережі» (або «підключення…»).
  type MyStatus = 'offline' | 'connecting' | 'in_game' | 'away' | 'dnd' | 'invisible' | 'online'
  const rawStatus = $derived.by<MyStatus>(() => {
    if (!social?.loggedIn) return 'offline'
    if (social.conn === 'connecting') return 'connecting'
    if (social.conn !== 'online') return 'offline'
    if (dnd) return 'dnd'
    if (presenceMode === 'invisible' || (social.meStatus as string) === 'invisible') return 'invisible'
    if (social.meStatus === 'in_game') return 'in_game'
    if (presenceMode === 'away' || social.meStatus === 'away') return 'away'
    return 'online'
  })
  const SOFT: MyStatus[] = ['online', 'in_game', 'away']
  let myStatus = $state<MyStatus>('offline')
  let profileOpen = $state(false)
  let profileTab = $state<'profile' | 'privacy' | 'look'>('profile')
  $effect(() => {
    const h = (e: Event) => { profileTab = (e as CustomEvent).detail?.tab ?? 'profile'; profileOpen = true }
    window.addEventListener('open-account-modal', h)
    return () => window.removeEventListener('open-account-modal', h)
  })
  let settleTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    const next = rawStatus
    clearTimeout(settleTimer)
    if (next === myStatus) return
    if (SOFT.includes(next) && SOFT.includes(myStatus)) {
      settleTimer = setTimeout(() => { myStatus = next }, 1200)
    } else {
      myStatus = next
    }
    return () => clearTimeout(settleTimer)
  })
  const myStatusText = $derived(
    myStatus === 'offline' ? t('social.me.offline')
    : myStatus === 'connecting' ? t('social.me.connecting')
    : myStatus === 'dnd' ? t('social.me.dnd')
    : myStatus === 'invisible' ? t('social.me.invisible')
    : myStatus === 'in_game' ? t('social.me.inGame')
    : myStatus === 'away' ? t('social.me.away')
    : t('social.me.online'))
  const canPickStatus = $derived(myStatus !== 'offline' && myStatus !== 'connecting')
  const avDot = $derived(!networkOnline ? 'off' : myStatus)
  const accTypeLabel = $derived.by(() => {
    const a = activeAccount()
    if (!a) return t('offline')
    if (a.isLicensed) return t('account.type.' + a.type)
    if (a.isShaurmaSkinAccount) return t('shaurmaAccount')
    return t('account.type.' + a.type)
  })

  const onlineFriends = $derived(
    (social?.loggedIn && Array.isArray(social.friends) ? (social.friends as SocialFriend[]) : [])
      .filter((f) => !!f.presence?.status && f.presence!.status !== 'offline')
      .sort((a, b) => (a.presence!.status === 'in_game' ? 0 : 1) - (b.presence!.status === 'in_game' ? 0 : 1)),
  )
  const heads = $derived(onlineFriends.slice(0, HEADS_MAX))
  const headsExtra = $derived(Math.max(0, onlineFriends.length - HEADS_MAX))

  let runningServers = $state<ServerView[]>([])
  let srvReloadTimer: ReturnType<typeof setTimeout> | null = null
  async function loadRunningServers() {
    try {
      const list = ((await App.ListServers()) ?? []) as ServerView[]
      runningServers = list.filter((sv) => sv.status === 'running')
    } catch { }
  }
  function scheduleRunningServersReload() {
    if (srvReloadTimer) clearTimeout(srvReloadTimer)
    srvReloadTimer = setTimeout(() => { srvReloadTimer = null; loadRunningServers() }, 300)
  }
  const srvHeads = $derived(runningServers.slice(0, HEADS_MAX))
  const srvTitle = $derived(`${t('servers.status.running')}: ${runningServers.map((sv) => sv.name).join(', ')}`)
  const srvExtra = $derived(Math.max(0, runningServers.length - HEADS_MAX))
  // svelte-ignore state_referenced_locally
  let prevNavPage = currentPage
  $effect(() => {
    const p = currentPage
    if (p !== prevNavPage) {
      const was = prevNavPage
      prevNavPage = p
      if (was === 'servers') scheduleRunningServersReload()
    }
  })

  async function loadDnd() {
    try {
      const st = await App.GetSettings()
      dnd = !!st?.notifyDnd
      presenceMode = st?.presenceMode ?? ''
    } catch { }
  }
  // Вибір статусу: «В мережі» / «Відійшов» / «Не турбувати» / «Невидимий».
  async function pickStatus(mode: 'online' | 'away' | 'dnd' | 'invisible') {
    if (statusBusy) return
    statusBusy = true
    try {
      const saved = await App.SetPresenceMode(mode)
      dnd = saved === 'dnd'
      presenceMode = saved === 'away' || saved === 'invisible' ? saved : ''
      statusMenu = false
    } catch (e: any) { toast(String(e?.message ?? e), 'error') }
    finally { statusBusy = false }
  }
  function openStatusMenu() {
    if (!canPickStatus) return
    if (stRowEl) {
      const r = stRowEl.getBoundingClientRect()
      stPos = { left: r.right + 6, bottom: Math.max(8, window.innerHeight - r.bottom - 2) }
    }
    statusMenu = true
  }
  $effect(() => { if (!accDropdownOpen) statusMenu = false })

  onMount(() => {
    loadDnd()
    loadRunningServers()
    const offs = [
      on('server:status', () => scheduleRunningServersReload()),
      on('friends:update', (s: SocialState) => { social = s ?? null }),
      on('friends:conn', (c: SocialConn) => { if (social) social = { ...social, conn: c } }),
      on('friends:presence', (e: SocialPresenceEvent) => {
        if (!e?.accountId || !social) return
        social = { ...social, friends: (social.friends as SocialFriend[]).map((f) => (f.accountId === e.accountId ? { ...f, presence: e.presence } : f)) }
      }),
      on('settings:saved', () => { loadDnd() }),
    ]
    const close = (ev: MouseEvent) => {
      if (statusMenu && !(ev.target as HTMLElement)?.closest?.('.acc-st-row, .acc-st-sub')) statusMenu = false
    }
    window.addEventListener('click', close)
    return () => {
      offs.forEach((o) => o()); window.removeEventListener('click', close)
      if (srvReloadTimer) clearTimeout(srvReloadTimer)
    }
  })

  $effect(() => {
    if (socialLoaded) return
    socialLoaded = true
    App.GetFriendsState().then((s) => { social = s ?? null }).catch(() => {})
  })

  let emptyMenu = $state<{ x: number; y: number } | null>(null)

  function onPacksEmptyClick(e: MouseEvent) {
    if (e.target !== e.currentTarget) return
    if (sidebarCollapsed) return
    e.preventDefault()
    emptyMenu = { x: e.clientX, y: e.clientY }
  }

  function closeEmptyMenu() { emptyMenu = null }

  // Чи сховано елемент панелі: '' — показувати, 'collapsed' / 'expanded' — ховати у цьому стані, 'all' — завжди.
  function sbHidden(mode: string, collapsed: boolean): boolean {
    return mode === 'all' || (mode === 'collapsed' && collapsed) || (mode === 'expanded' && !collapsed)
  }

  // Розгорнути/згорнути папку в sidebar.
  function toggleFolder(id: string) {
    openFolderIds = openFolderIds.includes(id)
      ? openFolderIds.filter((x) => x !== id)
      : [...openFolderIds, id]
  }

  const buildById = $derived(new Map(builds.map(b => [b.build.id, b])))
  const folderById = $derived(new Map(folderViews.map(f => [f.folder.id, f])))
</script>

<aside class="sidebar" class:collapsed={sidebarCollapsed}
       class:narrow={sidebarWidth > 0 && sidebarWidth < 260}
       style="--sb-w:{sidebarWidth}px;--sb-scale:{sidebarScale}">
  <button aria-label={t('sidebar.toggle')} class="sidebar-collapse-btn" onclick={toggleSidebar} use:launcherTip={t('sidebar.toggle')}>
    <i class="ti ti-chevron-left"></i>
  </button>
  {#if !sidebarCollapsed}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="sb-resize" class:dragging={sbResizing} onmousedown={startSidebarResize} use:launcherTip={t('sidebar.resize')}></div>
  {/if}
    <div class="logo-area">
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="logo-icon-box logo-icon-img sb-puff-host" class:beshanga-logo={beshangaOn} bind:this={logoBoxEl} onclick={logoParty}>
        <img src={appIcon} alt="Shaurma Launcher"/>
        {#each logoPuffs as p (p.id)}
          <span class="sb-puff" style="--dx:{p.dx};--dy:{p.dy};--h:{p.hue}"
                onanimationend={() => { logoPuffs = logoPuffs.filter((x) => x.id !== p.id) }}></span>
        {/each}
      </div>
      <div class="logo-text">
        <span class="logo-title">Shaurma</span>
        <span class="logo-sub" aria-label="LAUNCHER">{#each 'LAUNCHER'.split('') as ch}<span aria-hidden="true">{ch}</span>{/each}</span>
      </div>
    </div>

    <div class="nav-list" style="padding-top:6px">
      {#each (wardrobeVisible ? ['instances', 'browser', 'wardrobe'] : ['instances', 'browser']).concat(friendsNavVisible ? ['friends'] : [], ['servers'], ['settings']) as page}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div class="nav-item" data-page={page} class:active={currentPage === page} class:just-deactivated={deactivatedNavPage === page} onclick={() => navigate(page, true)}>
          <i class="ti {pageIcons[page]}"></i>
          <span class="nav-label">{t(pageTitles[page])}</span>
          {#if page === 'friends' && (heads.length > 0 || friendsBadge > 0)}
            <span class="nav-aside">
              {#if heads.length > 0}
                <span class="nav-heads" use:launcherTip={`${t('social.me.friendsOnline')}: ${onlineFriends.length}`} aria-hidden="true">
                  {#each heads as f (f.accountId)}
                    <FriendAvatar nickname={f.nickname} color={f.color} status={f.presence?.status} ring="status" size={22} />
                  {/each}
                  {#if headsExtra > 0}<span class="nav-heads-more">+{headsExtra}</span>{/if}
                </span>
              {/if}
              {#if friendsBadge > 0}
                {#key friendsBadge}
                  <span class="nav-badge" use:launcherTip={t('friends.badgeHint')}>{friendsBadge > 9 ? '9+' : friendsBadge}</span>
                {/key}
              {/if}
            </span>
          {/if}
          {#if page === 'servers' && runningServers.length > 0}
            <span class="nav-aside">
              <span class="nav-heads nav-srvs" use:launcherTip={srvTitle} aria-hidden="true">
                {#each srvHeads as sv (sv.id)}
                  {@const ic = serverIcon(sv)}
                  <span class="nav-srv" style="--pcol:{ic.color}">
                    {#if ic.src}<img src={ic.src} alt="" draggable="false" />{:else}<i class="ti {ic.ti || 'ti-server-2'}"></i>{/if}
                  </span>
                {/each}
                {#if srvExtra > 0}<span class="nav-heads-more">+{srvExtra}</span>{/if}
              </span>
            </span>
            <i class="nav-live-dot" use:launcherTip={srvTitle}></i>
          {/if}
        </div>
      {/each}
    </div>

  {#if !sbHidden(sidebarHideCreate, sidebarCollapsed)}
    <button class="sb-create" onclick={openCreatePack} use:launcherTip={t('instances.create')}>
      <i class="ti ti-plus"></i> <span>{t('instances.create')}</span>
    </button>
  {/if}

  {#if isShaurmaEdition && builds.length > 0 && !sbHidden(sidebarHideSwitch, sidebarCollapsed)}
    <div class="pack-switch">
      <button class:active={instanceTab === 'shaurma'} onclick={() => instanceTab = 'shaurma'}>
        <i class="ti ti-flame"></i> <span>{t('shaurma')}</span>
      </button>
      <button class="violet" class:active={instanceTab === 'custom'} onclick={() => instanceTab = 'custom'}>
        <i class="ti ti-tools"></i> <span>{t('custom')}</span>
      </button>
    </div>
  {/if}

  {#if builds.length > 0}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="sb-packs" oncontextmenu={onPacksEmptyClick}>
      {#if tabPinned.length > 0}
        <div class="sb-pin-label"><i class="ti ti-pin"></i> {t('packs.pinned')}</div>
      {/if}
      {#each tabPinned as bv, i (bv.build.id)}
        {@const pk = bv.build}
        {@const status = bv.status}
        {@const prog = bv.progress}
        {@const pcol = pk.color || 'var(--orange)'}
        {@const othersRunning = otherRunningAccounts(bv)}
        {@const icon = packAsset(pk.iconUrl, 128)}
        {@const iconSrc = packIconSrc(icon)}
        {@const lp = launchProgress[pk.id]}
        {@const sti = lp && !lp.done ? launchStageIcon(lp.stage) : null}
        {@const dsti = !sti ? syncStageIcon(bv) : null}
        {@const glow = glowClass(bv, lp)}
        {@const mig = migrateByPack[pk.id]}
        {@const cj = cloudJob(pk.id)}
        {@const isDragSrc = dragSrcId === pk.id}
        {@const isDropTarget = dropTargetId === pk.id}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div class="sb-pack" class:stolen={theft.side.includes(pk.id)} class:active={currentPage === 'instances' && openPackId === pk.id} class:just-deactivated={deactivatedPackId === pk.id} class:sb-pinned={isPinned(pk.id)} class:running={status === 'running'} class:glow-green={glow === 'glow-green'} class:glow-orange={glow === 'glow-orange'} class:glow-red={glow === 'glow-red'} class:glow-blue={glow === 'glow-blue'} class:glow-yellow={glow === 'glow-yellow'} class:glow-mig={!!mig && !lp} class:drag-src={isDragSrc} class:drop-before={isDropTarget && dropPos === 'before'} class:drop-after={isDropTarget && dropPos === 'after'} data-pack-id={pk.id} onpointerdown={(e) => packPointerDown(e, pk.id, pcol)} onpointermove={packPointerMove} onpointerup={pointerDragEnd} oncontextmenu={(e) => openCtxMenu(e, pk.id)} onclick={(e: any) => { if (suppressPackClick) return; if (e.button === 0) openPackPage(pk.id) }} style="--pcol:{pcol};--drop-c:{dragPackColor}" use:launcherTip={sidebarCollapsed ? pk.name : undefined} in:fly={{ y: 4, duration: 140, easing: cubicOut, delay: Math.min(i, 5) * 12 }} animate:flip={{ duration: 160 }}>                <div class="sp-ic" class:has-icon={!!icon} class:blink={status === 'downloading' || status === 'updating'} style="--pcol:{pcol}">
            {#if iconSrc}
              <AnimatedIcon src={iconSrc} paused={shouldPauseIcon(icon, 'sidebar', currentPage === 'instances' && openPackId === pk.id)} alt="" />
            {:else}
              <i class="ti {pk.icon || 'ti-puzzle'}"></i>
            {/if}
          </div>
          <div class="sp-info">
            <div class="sp-name">
              <span class="sp-name-txt">{pk.name}</span>
              {#if autoPackIds.has(pk.id)}
                <span class="sp-auto-badge" use:launcherTip={t('sidebar.autoBadgeHint')}>{t('sidebar.autoBadge')}</span>
              {/if}
            </div>
            <div class="sp-sub" class:live={!!lp && !lp.done || status === 'downloading' || status === 'updating' || !!cj || !!aiBusyLabel(pk.id)}>
              {#if aiBusyLabel(pk.id)}
                <i class="ti ti-robot ai-state-ic"></i>
                <span class="ai-state-txt" use:launcherTip={t('ai.state.tip')}>{aiBusyLabel(pk.id)}</span>
              {:else if lp && !lp.done}
                <i class="ti ti-loader spin"></i>
                <span>{launchStageLabel(lp.stage)}</span>
              {:else if cj}
                <i class="ti {cloudJobIcon(cj)}"></i>
                <span>{cloudJobText(cj)}</span>
              {:else if mig && !lp}
                <span class="mig-chip" use:launcherTip={mig.currentFile}>
                  <i class="ti ti-arrows-right-left spin-slow"></i>
                  <span>{t('mods.migratingTitle')}</span>
                </span>
              {:else if status === 'downloading' || status === 'updating'}
                <i class="ti {prog?.mode === 'paused' ? 'ti-player-pause' : 'ti-download'}"></i>
                <span>{packSubText(bv, lp)}</span>
              {:else if othersRunning.length}
                <span class="sp-heads" use:launcherTip={othersRunning.map(o => o.username).join(', ')}>
                  {#each othersRunning as o (o.id)}
                    <img src={headFor(o.uuid)} alt="" />
                  {/each}
                </span>
              {:else}
                <span>{packSubText(bv, lp)}</span>
              {/if}
            </div>
            {#if lp && !lp.done}
              <div class="sp-stage-wrap" transition:slide={{ duration: 200, easing: cubicOut }}>
                <div class="sp-stage"><i class="ti ti-file"></i> {lp.message || '\u00A0'}</div>
              </div>
            {/if}
          </div>
          {#if sti}
            <button class="sp-st st-{lp.stage} sp-stop" aria-label={launchStageLabel(lp.stage) + ' — ' + t('pack.stop')} onclick={(e: any) => { e.stopPropagation(); cancelGameInstall(pk.id) }} use:launcherTip={launchStageLabel(lp.stage) + ' — ' + t('pack.stop')}>
              <i class="ti {sti.icon}"></i>
            </button>
          {:else if dsti}
            <div class="sp-st {dsti.cls}" use:launcherTip={downloadStageLabel(prog?.stage)}>
              <i class="ti {dsti.icon}"></i>
            </div>
          {:else if cj && status !== 'running'}
            <button aria-label={cloudJobText(cj)} class="sp-btn sp-mig" disabled use:launcherTip={t('cloud.job.locked')}>
              <i class="ti {cloudJobIcon(cj)}"></i>
            </button>
          {:else if mig && !lp}
            <button aria-label={t('mods.migratingTitle')} class="sp-btn sp-mig" disabled use:launcherTip={t('mods.migratingTitle')}>
              <i class="ti ti-arrows-right-left"></i>
            </button>
          {:else}
            <button class="sp-btn sp-{spBtnClass(bv)}" onclick={(e: any) => { e.stopPropagation(); packBtnAction(bv) }} use:launcherTip={spBtnTitle(bv)}>
              {#if status === 'running'}<i class="ti ti-player-stop"></i>
              {:else if status === 'ready'}<i class="ti ti-player-play"></i>
              {:else if status === 'needs-update'}<i class="ti ti-refresh"></i>
              {:else if status === 'not-installed'}<i class="ti ti-download"></i>
              {:else if prog?.mode === 'paused'}<i class="ti ti-player-pause"></i>
              {:else if status === 'downloading' || status === 'updating'}<i class="ti ti-player-pause"></i>
                  {:else}<i class="ti ti-loader spin"></i>
              {/if}
            </button>
          {/if}
          {#if lp && !lp.done}
            <div class="sp-prog" transition:fade={{ duration: 180 }}><div class="sp-prog-fill" style="width:{launchStagePct(lp)}%;background:{launchStageColor(lp.stage)}"></div></div>
          {:else if prog && (status === 'downloading' || status === 'updating')}
            <div class="sp-prog" transition:fade={{ duration: 180 }}><div class="sp-prog-fill" style="width:{prog.percent}%;background:{downloadStageColor(prog.stage)}"></div></div>
          {:else if cj && cj.percent >= 0}
            <div class="sp-prog" transition:fade={{ duration: 180 }}><div class="sp-prog-fill" style="width:{cj.percent}%;background:var(--blue)"></div></div>
          {/if}
        </div>
      {/each}
      {#each layoutItems as item, i (item.kind === 'folder' ? 'fld:' + item.id : 'pk:' + item.id)}
        {#if item.kind === 'folder'}
          {@const fv = folderById.get(item.id)}
          {#if fv}
            {@const folder = fv.folder}
            {@const fpcol = folder.color || 'var(--orange)'}
            {@const isFolderOpen = openFolderIds.includes(folder.id)}
            {@const fIsDropTarget = dragFolderTarget === folder.id}
            {@const fIcons = fv.packs.slice(0, 3).map((p: BuildView) => {
              const fic = packAsset(p.build.iconUrl, 128)
              return { src: packIconSrc(fic), paused: shouldPauseIcon(fic, 'sidebar', false), pcol: p.build.color || fpcol, preset: p.build.icon || 'ti-puzzle' }
            })}
            {@const fEmpty = fv.packs.length === 0}
            <div class="sb-folder" class:open={isFolderOpen} class:folder-drop={fIsDropTarget} style="--pcol:{fpcol}" data-folder-drop={folder.id}>
              <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
              <div class="sf-row" class:drag-src={dragFolderId === folder.id} class:drop-before={dropTargetId === folder.id && dropPos === 'before'} class:drop-after={dropTargetId === folder.id && dropPos === 'after'} data-folder-id={folder.id} onclick={() => { if (suppressPackClick) return; toggleFolder(folder.id) }} onpointerdown={(e) => folderPointerDown(e, folder.id)} onpointermove={folderPointerMove} onpointerup={pointerDragEnd} oncontextmenu={(e) => openFolderCtxMenu(e, folder.id)}>
                <div class="sf-stack">
                  {#if fEmpty}
                    <span class="sf-stack-fallback sf-stack-empty" style="--pcol:{fpcol}"><i class="ti {safeFolderIcon(folder.icon)}"></i></span>
                  {:else}
                    {#each fIcons as fic, fii (fii)}
                      {#if fic.src}
                        <AnimatedIcon src={fic.src} paused={fic.paused} alt="" />
                      {:else}
                        <span class="sf-stack-fallback" style="--pcol:{fic.pcol}"><i class="ti {fic.preset}"></i></span>
                      {/if}
                    {/each}
                  {/if}
                </div>
                <div class="sf-meta">
                  <div class="sf-name">{folder.name}</div>
                  <div class="sf-count">{fv.packs.length} {t('packs.folderCount')}</div>
                </div>
                <i class="ti ti-chevron-down sf-arrow"></i>
              </div>
              {#if isFolderOpen}
                <div class="sf-packs">
                <div class="sf-packs-inner">
                  {#each fv.packs as bv, fi (bv.build.id)}
                    {@const pk = bv.build}
                    {@const status = bv.status}
                    {@const prog = bv.progress}
                    {@const pcol = pk.color || 'var(--orange)'}
                    {@const icon = packAsset(pk.iconUrl, 128)}
                    {@const iconSrc = packIconSrc(icon)}
                    {@const lp = launchProgress[pk.id]}
                    {@const glow = glowClass(bv, lp)}
                    {@const mig = migrateByPack[pk.id]}
        {@const cj = cloudJob(pk.id)}
                    {@const isDragSrc = dragSrcId === pk.id}
                    {@const isDropTarget = dropTargetId === pk.id}
                    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                    <div class="sb-pack" class:stolen={theft.side.includes(pk.id)} class:active={currentPage === 'instances' && openPackId === pk.id} class:running={status === 'running'} class:drag-src={isDragSrc} class:drop-before={isDropTarget && dropPos === 'before'} class:drop-after={isDropTarget && dropPos === 'after'} data-pack-id={pk.id} onpointerdown={(e) => packPointerDown(e, pk.id, pcol, true)} onpointermove={packPointerMove} onpointerup={pointerDragEnd} oncontextmenu={(e) => openCtxMenu(e, pk.id)} onclick={(e: any) => { if (suppressPackClick) return; if (e.button === 0) openPackPage(pk.id) }} style="--pcol:{pcol};--drop-c:{dragPackColor}" use:launcherTip={sidebarCollapsed ? pk.name : undefined} in:fly={{ y: 4, duration: 140, easing: cubicOut, delay: Math.min(fi, 5) * 12 }} animate:flip={{ duration: 160 }}>
                      <div class="sp-ic" class:has-icon={!!iconSrc} style="--pcol:{pcol}">
                        {#if iconSrc}
                          <AnimatedIcon src={iconSrc} paused={shouldPauseIcon(icon, 'sidebar', currentPage === 'instances' && openPackId === pk.id)} alt="" />
                        {:else}
                          <i class="ti {pk.icon || 'ti-puzzle'}"></i>
                        {/if}
                      </div>
                      <div class="sp-info">
                        <div class="sp-name">
              <span class="sp-name-txt">{pk.name}</span>
              {#if autoPackIds.has(pk.id)}
                <span class="sp-auto-badge" use:launcherTip={t('sidebar.autoBadgeHint')}>{t('sidebar.autoBadge')}</span>
              {/if}
            </div>
                        <div class="sp-sub" class:live={!!lp && !lp.done || status === 'downloading' || status === 'updating' || !!cj || !!aiBusyLabel(pk.id)}>
                          {#if lp && !lp.done}<span>{launchStageLabel(lp.stage)}</span>
                          {:else if cj}<i class="ti {cloudJobIcon(cj)}"></i><span>{cloudJobText(cj)}</span>
                          {:else}<span>{packSubText(bv, lp)}</span>
                          {/if}
                        </div>
                      </div>
                    </div>
                  {/each}
                </div>
                </div>
              {/if}
            </div>
          {/if}
        {:else}
          {@const bv = buildById.get(item.id)}
          {#if bv}
        {@const pk = bv.build}
        {@const status = bv.status}
        {@const prog = bv.progress}
        {@const pcol = pk.color || 'var(--orange)'}
        {@const othersRunning = otherRunningAccounts(bv)}
        {@const icon = packAsset(pk.iconUrl, 128)}
        {@const iconSrc = packIconSrc(icon)}
        {@const lp = launchProgress[pk.id]}
        {@const sti = lp && !lp.done ? launchStageIcon(lp.stage) : null}
        {@const dsti = !sti ? syncStageIcon(bv) : null}
        {@const glow = glowClass(bv, lp)}
        {@const mig = migrateByPack[pk.id]}
        {@const cj = cloudJob(pk.id)}
        {@const isDragSrc = dragSrcId === pk.id}
        {@const isDropTarget = dropTargetId === pk.id}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div class="sb-pack" class:stolen={theft.side.includes(pk.id)} class:active={currentPage === 'instances' && openPackId === pk.id} class:just-deactivated={deactivatedPackId === pk.id} class:sb-pinned={isPinned(pk.id)} class:running={status === 'running'} class:glow-green={glow === 'glow-green'} class:glow-orange={glow === 'glow-orange'} class:glow-red={glow === 'glow-red'} class:glow-blue={glow === 'glow-blue'} class:glow-yellow={glow === 'glow-yellow'} class:glow-mig={!!mig && !lp} class:drag-src={isDragSrc} class:drop-before={isDropTarget && dropPos === 'before'} class:drop-after={isDropTarget && dropPos === 'after'} data-pack-id={pk.id} onpointerdown={(e) => packPointerDown(e, pk.id, pcol)} onpointermove={packPointerMove} onpointerup={pointerDragEnd} oncontextmenu={(e) => openCtxMenu(e, pk.id)} onclick={(e: any) => { if (suppressPackClick) return; if (e.button === 0) openPackPage(pk.id) }} style="--pcol:{pcol};--drop-c:{dragPackColor}" use:launcherTip={sidebarCollapsed ? pk.name : undefined} in:fly={{ y: 4, duration: 140, easing: cubicOut, delay: Math.min(i, 5) * 12 }}>                <div class="sp-ic" class:has-icon={!!icon} class:blink={status === 'downloading' || status === 'updating'} style="--pcol:{pcol}">
            {#if iconSrc}
              <AnimatedIcon src={iconSrc} paused={shouldPauseIcon(icon, 'sidebar', currentPage === 'instances' && openPackId === pk.id)} alt="" />
            {:else}
              <i class="ti {pk.icon || 'ti-puzzle'}"></i>
            {/if}
          </div>
          <div class="sp-info">
            <div class="sp-name">
              <span class="sp-name-txt">{pk.name}</span>
              {#if autoPackIds.has(pk.id)}
                <span class="sp-auto-badge" use:launcherTip={t('sidebar.autoBadgeHint')}>{t('sidebar.autoBadge')}</span>
              {/if}
            </div>
            <div class="sp-sub" class:live={!!lp && !lp.done || status === 'downloading' || status === 'updating' || !!cj || !!aiBusyLabel(pk.id)}>
              {#if aiBusyLabel(pk.id)}
                <i class="ti ti-robot ai-state-ic"></i>
                <span class="ai-state-txt" use:launcherTip={t('ai.state.tip')}>{aiBusyLabel(pk.id)}</span>
              {:else if lp && !lp.done}
                <i class="ti ti-loader spin"></i>
                <span>{launchStageLabel(lp.stage)}</span>
              {:else if cj}
                <i class="ti {cloudJobIcon(cj)}"></i>
                <span>{cloudJobText(cj)}</span>
              {:else if mig && !lp}
                <span class="mig-chip" use:launcherTip={mig.currentFile}>
                  <i class="ti ti-arrows-right-left spin-slow"></i>
                  <span>{t('mods.migratingTitle')}</span>
                </span>
              {:else if status === 'downloading' || status === 'updating'}
                <i class="ti {prog?.mode === 'paused' ? 'ti-player-pause' : 'ti-download'}"></i>
                <span>{packSubText(bv, lp)}</span>
              {:else if othersRunning.length}
                <span class="sp-heads" use:launcherTip={othersRunning.map(o => o.username).join(', ')}>
                  {#each othersRunning as o (o.id)}
                    <img src={headFor(o.uuid)} alt="" />
                  {/each}
                </span>
              {:else}
                <span>{packSubText(bv, lp)}</span>
              {/if}
            </div>
            {#if lp && !lp.done}
              <div class="sp-stage-wrap" transition:slide={{ duration: 200, easing: cubicOut }}>
                <div class="sp-stage"><i class="ti ti-file"></i> {lp.message || '\u00A0'}</div>
              </div>
            {/if}
          </div>
          {#if sti}
            <button class="sp-st st-{lp.stage} sp-stop" aria-label={launchStageLabel(lp.stage) + ' — ' + t('pack.stop')} onclick={(e: any) => { e.stopPropagation(); cancelGameInstall(pk.id) }} use:launcherTip={launchStageLabel(lp.stage) + ' — ' + t('pack.stop')}>
              <i class="ti {sti.icon}"></i>
            </button>
          {:else if dsti}
            <div class="sp-st {dsti.cls}" use:launcherTip={downloadStageLabel(prog?.stage)}>
              <i class="ti {dsti.icon}"></i>
            </div>
          {:else if cj && status !== 'running'}
            <button aria-label={cloudJobText(cj)} class="sp-btn sp-mig" disabled use:launcherTip={t('cloud.job.locked')}>
              <i class="ti {cloudJobIcon(cj)}"></i>
            </button>
          {:else if mig && !lp}
            <button aria-label={t('mods.migratingTitle')} class="sp-btn sp-mig" disabled use:launcherTip={t('mods.migratingTitle')}>
              <i class="ti ti-arrows-right-left"></i>
            </button>
          {:else}
            <button class="sp-btn sp-{spBtnClass(bv)}" onclick={(e: any) => { e.stopPropagation(); packBtnAction(bv) }} use:launcherTip={spBtnTitle(bv)}>
              {#if status === 'running'}<i class="ti ti-player-stop"></i>
              {:else if status === 'ready'}<i class="ti ti-player-play"></i>
              {:else if status === 'needs-update'}<i class="ti ti-refresh"></i>
              {:else if status === 'not-installed'}<i class="ti ti-download"></i>
              {:else if prog?.mode === 'paused'}<i class="ti ti-player-pause"></i>
              {:else if status === 'downloading' || status === 'updating'}<i class="ti ti-player-pause"></i>
                  {:else}<i class="ti ti-loader spin"></i>
              {/if}
            </button>
          {/if}
          {#if lp && !lp.done}
            <div class="sp-prog" transition:fade={{ duration: 180 }}><div class="sp-prog-fill" style="width:{launchStagePct(lp)}%;background:{launchStageColor(lp.stage)}"></div></div>
          {:else if prog && (status === 'downloading' || status === 'updating')}
            <div class="sp-prog" transition:fade={{ duration: 180 }}><div class="sp-prog-fill" style="width:{prog.percent}%;background:{downloadStageColor(prog.stage)}"></div></div>
          {:else if cj && cj.percent >= 0}
            <div class="sp-prog" transition:fade={{ duration: 180 }}><div class="sp-prog-fill" style="width:{cj.percent}%;background:var(--blue)"></div></div>
          {/if}
        </div>
          {/if}
        {/if}
      {/each}

      {#if sidebarOnlyPinned && tabPinned.length === 0}
        <div class="sb-empty-hint"><i class="ti ti-pin"></i> {t('sidebar.onlyPinnedEmpty')}</div>
      {:else if !(sidebarOnlyPinned && tabPinned.length > 0) && layoutItems.length === 0}
        <div class="sb-tab-empty">
          <i class="ti {instanceTab === 'shaurma' ? 'ti-flame' : 'ti-packages'}"></i>
          <span>{t(instanceTab === 'shaurma' ? 'sidebar.emptyShaurma' : 'sidebar.emptyCustom')}</span>
          <div class="sb-tab-empty-acts">
            {#if instanceTab === 'custom'}
              <button class="btn btn-primary btn-sm" onclick={openCreatePack}>
                <i class="ti ti-plus"></i> {t('instances.create')}
              </button>
              <button class="btn btn-ghost btn-sm" onclick={openImportPack}>
                <i class="ti ti-download"></i> {t('createPack.tab.import')}
              </button>
            {:else}
              <button class="btn btn-primary btn-sm" onclick={() => { navigate('browser', true) }}>
                <i class="ti ti-world-search"></i> {t('nav.browser')}
              </button>
              <button class="btn btn-ghost btn-sm" onclick={openImportPack}>
                <i class="ti ti-download"></i> {t('createPack.tab.import')}
              </button>
            {/if}
          </div>
        </div>
      {/if}
    </div>
  {/if}

  {#if emptyMenu}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="sb-empty-backdrop" onclick={closeEmptyMenu} oncontextmenu={(e) => { e.preventDefault(); closeEmptyMenu() }}></div>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="sb-empty-menu" style="left:{emptyMenu.x}px;top:{emptyMenu.y}px" role="menu" tabindex="-1"
         oncontextmenu={(e) => e.preventDefault()}
         onclick={(e: any) => e.stopPropagation()}>
      <button role="menuitem" onclick={() => { closeEmptyMenu(); openCreatePack() }}>
        <i class="ti ti-plus"></i> <span>{t('instances.create')}</span>
      </button>
      <button role="menuitem" onclick={() => { closeEmptyMenu(); openImportPack() }}>
        <i class="ti ti-download"></i> <span>{t('createPack.tab.import')}</span>
      </button>
      <div class="sb-empty-menu-sep"></div>
      {#if instanceTab === 'custom'}
        <button role="menuitem" onclick={() => { closeEmptyMenu(); openCreateFolderModal() }}>
          <i class="ti ti-folder-plus"></i> <span>{t('packs.folderCreate')}</span>
        </button>
        <div class="sb-empty-menu-sep"></div>
      {/if}
      <button role="menuitem" onclick={() => { closeEmptyMenu(); openPacksFolder() }}>
        <i class="ti ti-folder-open"></i> <span>{t('packs.openInstancesFolder')}</span>
      </button>
    </div>
  {/if}

  {#if builds.length === 0}
    <div class="sb-empty">
      <i class="ti ti-packages"></i>
      <span>{t('instances.empty')}</span>
      <div class="sb-empty-acts">
        <button class="btn btn-primary btn-sm" onclick={openCreatePack}><i class="ti ti-plus"></i> {t('instances.create')}</button>
        <button class="btn btn-ghost btn-sm" onclick={openImportPack}><i class="ti ti-download"></i> {t('createPack.tab.import')}</button>
      </div>
    </div>
  {/if}

  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="sidebar-footer" class:open={accDropdownOpen} onclick={toggleAccDropdown}>
    {#if accDropdownOpen}
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div
        class="acc-dropdown"
        onclick={(e: any) => e.stopPropagation()}
        in:scale={{ duration: 180, start: 0.94, opacity: 0, easing: cubicOut }}
        out:scale={{ duration: 130, start: 0.94, opacity: 0, easing: cubicOut }}
      >
        <button class="acc-st-row" class:open={statusMenu} bind:this={stRowEl} disabled={!canPickStatus}
                onmouseenter={openStatusMenu}
                onclick={() => (statusMenu ? (statusMenu = false) : openStatusMenu())}
                aria-haspopup="menu" aria-expanded={statusMenu}
                use:launcherTip={canPickStatus ? myStatusText : t('social.me.offlineHint')}>
          <i class="um-dot {myStatus}"></i>
          <span class="acc-st-lbl">{myStatusText}</span>
          <i class="ti ti-chevron-right acc-st-chev"></i>
        </button>
        {#if statusMenu}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_interactive_supports_focus -->
          <div class="acc-st-sub" role="menu" style="left:{stPos.left}px;bottom:{stPos.bottom}px"
               onclick={(e: any) => e.stopPropagation()}>
            <button role="menuitem" class="acc-st-it" class:sel={myStatus === 'online'} onclick={() => pickStatus('online')}>
              <i class="um-dot online"></i><span>{t('social.me.online')}</span>
            </button>
            <button role="menuitem" class="acc-st-it" class:sel={myStatus === 'away' && presenceMode === 'away'} onclick={() => pickStatus('away')}>
              <i class="um-dot away"></i><span>{t('social.me.away')}</span>
            </button>
            <button role="menuitem" class="acc-st-it" class:sel={myStatus === 'dnd'} onclick={() => pickStatus('dnd')}>
              <i class="um-dot dnd"></i><span>{t('social.me.dnd')}<small>{t('social.me.dndHint')}</small></span>
            </button>
            <button role="menuitem" class="acc-st-it" class:sel={myStatus === 'invisible'} onclick={() => pickStatus('invisible')}>
              <i class="um-dot invisible"></i><span>{t('social.me.invisible')}<small>{t('social.me.invisibleHint')}</small></span>
            </button>
          </div>
        {/if}
        <div class="acc-dd-sep"></div>
        <button class="acc-dd-profile" onclick={() => { profileOpen = true; accDropdownOpen = false }}>
          <i class="ti ti-user-circle"></i> {t('acc.modal.open')}
          <i class="ti ti-3d-cube-sphere acc-dd-profile-3d"></i>
        </button>
        <div class="acc-dd-sep"></div>
        <div class="acc-dd-label">{t('accounts')}</div>
        {#each accounts as acc}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="acc-dd-item" class:active={acc.id === activeAccountId} onclick={() => switchAccount(acc.id)}>
            <div class="adi-av"><img src={headFor(acc.uuid)} alt="" /></div>
            <div class="adi-info">
              <div class="adi-name">
                {acc.username}
                {#if !acc.isLicensed && acc.licensedNickMine}
                  <span class="adi-lock" use:launcherTip={t('licensedNickBusy')}><i class="ti ti-lock"></i></span>
                {/if}
              </div>
              <div
                class="adi-sub"
                class:licensed={acc.isLicensed}
                class:shaurma={!acc.isLicensed && acc.isShaurmaSkinAccount}
                class:pirated={!acc.isLicensed && !acc.isShaurmaSkinAccount}
              >
                <i class="ti {acc.isLicensed ? 'ti-rosette-discount-check' : acc.isShaurmaSkinAccount ? 'ti-cloud-upload' : 'ti-alert-triangle'}"></i>
                {acc.isLicensed ? t('licensed') : acc.isShaurmaSkinAccount ? t('shaurmaAccount') : t('notLicensed')}
              </div>
            </div>
            <button aria-label={t('acc.delete')} class="acc-dd-remove" onclick={(e: any) => { e.stopPropagation(); removeAccount(acc.id) }} use:launcherTip={t('acc.delete')}>
              <i class="ti ti-trash"></i>
            </button>
            {#if !acc.isLicensed}
              <button aria-label={t('acc.rename')} class="acc-dd-rename" onclick={(e: any) => { e.stopPropagation(); openRenameAccount(acc) }} use:launcherTip={t('acc.rename')}>
                <i class="ti ti-edit"></i>
              </button>
            {/if}
          </div>
        {/each}
        <div class="acc-dd-sep"></div>
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div class="acc-dd-add" onclick={onaddaccount}>
          <i class="ti ti-plus"></i> {t('addAccount')}
        </div>
      </div>
    {/if}
    <div class="user-avatar ua-v2">
      <span class="ua-face"><img src={headFor(activeAccount()?.uuid)} alt="" /></span>
      <span class="santa-hat" aria-hidden="true"></span>
      <i class="ua-net {avDot}" aria-hidden="true"></i>
    </div>
    <div class="user-meta">
      <div class="un">{activeAccount()?.username || t('notLoggedIn')}</div>
      <div class="ue-row">
        <div class="ue ue-type" use:launcherTip={accTypeLabel}>
          {#if accountPrefs.widgetLine === 'status'}
            <span class="ue-k ue-status {avDot}" data-testid="account-status">{myStatusText}</span>
          {:else}
            <span class="ue-type-badge">
              {#if activeAccount()}
                {@const a = activeAccount()!}
                {#if a.isLicensed}
                  <span class="ue-k licensed"><i class="ti ti-rosette-discount-check"></i>{t('account.type.' + a.type)}</span>
                {:else if a.isShaurmaSkinAccount}
                  <span class="ue-k shaurma"><i class="ti ti-cloud-check"></i>{t('shaurmaAccount')}</span>
                {:else}
                  <span class="ue-k offline"><i class="ti ti-user-off"></i>{t('account.type.' + a.type)}</span>
                {/if}
              {:else}
                <span class="ue-k offline">{t('offline')}</span>
              {/if}
            </span>
          {/if}
        </div>
      </div>
    </div>
    <button aria-label={t('accounts')} class="dot-btn" use:launcherTip={t('accounts')}><i class="ti ti-chevron-up"></i></button>
  </div>
</aside>

{#if profileOpen}
  <ProfileModal
    mode="self"
    account={activeAccount()}
    head={headFor(activeAccount()?.uuid)}
    {social}
    statusKind={myStatus}
    statusText={myStatusText}
    onclose={() => (profileOpen = false)}
  />
{/if}
