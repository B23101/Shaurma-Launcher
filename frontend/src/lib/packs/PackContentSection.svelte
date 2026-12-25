<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { fileDrop } from '../ui/fileDrop'
  import { recallCount, recallList, rememberList } from '../ui/listMemory'
  import { tip as launcherTip } from '../friends/tooltip'

  import { t } from '../i18n.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import { App } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import PackPicker from './PackPicker.svelte'
  import PackModsSection from './PackModsSection.svelte'
  import SelectField from '../ui/SelectField.svelte'
  import { slideTabs, smoothTabsWheel } from '../ui/slideTabs'
  import modrinthIcon from '../../assets/images/Modrinth_icon.png'
  import curseforgeIcon from '../../assets/images/curseforge_icon.png'
  import { getPackUI, setPackUI, readContentScroll, restoreContentScroll } from '../layout/uiState'
  import type { PackPickerItem, PackRow, PackFolderRow } from './PackPicker.svelte'
  import type { ContentFileEntry, ModVersionOption, BuildView } from '../types'
  import SearchField from '../ui/SearchField.svelte'

  let {
    packId,
    packName = '',
    mcVersion = '',
    loader = '',
    canMods = true,
    onSearchContent = null as null | ((projectType: string, text?: string) => void),
    onOpenModPage = null as null | ((source: string, projectId: string) => void),
    dupFocusSignal = 0,
    allBuilds = [] as BuildView[],
    running = false,
    packPicker = null as null | {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    },
    stickyTop = 0
  } = $props<{
    packId: string
    packName?: string
    mcVersion?: string
    loader?: string
    canMods?: boolean
    onSearchContent?: null | ((projectType: string, text?: string) => void)
    onOpenModPage?: null | ((source: string, projectId: string) => void)
    dupFocusSignal?: number
    allBuilds?: BuildView[]
    running?: boolean
    packPicker?: {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    } | null
    stickyTop?: number
  }>()

  const subTabs = [
    { id: 'mods',         contentDir: 'mods',         projectType: 'mod',         label: () => t('content.tab.mods'),         icon: 'ti-puzzle',   color: 'var(--green)',   mods: true },
    { id: 'resourcepacks',contentDir: 'resourcepacks', projectType: 'resourcepack',label: () => t('content.tab.resourcepacks'),icon: 'ti-photo',    color: 'var(--violet)',  mods: false },
    { id: 'datapacks',    contentDir: 'datapacks',     projectType: 'datapack',    label: () => t('content.tab.datapacks'),    icon: 'ti-database', color: 'var(--blue)',    mods: false },
    { id: 'shaderpacks',  contentDir: 'shaderpacks',   projectType: 'shader',      label: () => t('content.tab.shaders'),      icon: 'ti-brush',    color: '#ff6b9d',        mods: false },
  ]
  // svelte-ignore state_referenced_locally
  let sub = $state<string>(canMods ? 'mods' : 'resourcepacks')

  let entries    = $state<ContentFileEntry[]>([])
  let scanning   = $state(false)
  let expected   = $state(5) // рядків, поки список читається
  let shownKey   = ''
  let loadRun    = 0
  let importing  = $state(false)
  let err        = $state('')
  let search     = $state('')
  let filter     = $state<'all' | 'enabled' | 'disabled'>('all')

  let selected    = $state<Set<string>>(new Set())
  let bulkWorking = $state(false)
  const selectMode = $derived(selected.size > 0)

  function toggleSelect(fileName: string, e: MouseEvent) {
    e.stopPropagation()
    const next = new Set(selected)
    if (next.has(fileName)) next.delete(fileName)
    else next.add(fileName)
    selected = next
  }
  function clearSelection() { selected = new Set() }
  function selectAllVisible() { selected = new Set(visibleEntries.map(e => e.fileName)) }

  const selectedPreview = $derived.by(() => {
    if (selected.size === 0) return []
    const res: ContentFileEntry[] = []
    for (const f of selected) {
      const e = entries.find(en => en.fileName === f)
      if (e) res.push(e)
      if (res.length >= 3) break
    }
    return res
  })

  const visibleEntries = $derived(
    entries.filter(e => {
      if (filter === 'enabled'  && !e.enabled) return false
      if (filter === 'disabled' &&  e.enabled) return false
      const q = search.trim().toLowerCase()
      return !q || e.name.toLowerCase().includes(q) || e.fileName.toLowerCase().includes(q)
    })
  )

  const activeTab = $derived(subTabs.find(s => s.id === sub) ?? subTabs[0])

  const currentBuild = $derived(allBuilds.find((bv: BuildView) => bv.build.id === packId))
  const currentIconUrl = $derived(currentBuild?.build.iconUrl ?? '')
  const currentIcon = $derived(currentBuild?.build.icon ?? '')
  const currentColor = $derived(currentBuild?.build.color ?? '')

  let runningLocked = $state(false)
  function guardNotRunning(): boolean {
    if (!running) return true
    runningLocked = true
    return false
  }

  let lastSub = ''
  function currentSubScrollKey() { return 'content:' + sub }

  $effect(() => {
    if (sub !== lastSub) {
      if (lastSub) {
        const prev = getPackUI(packId)
        const prevKeys = prev?.scrolls ?? {}
        prevKeys['content:' + lastSub] = readContentScroll()
        setPackUI(packId, { tab: prev?.tab ?? 'content', scroll: prevKeys['content:' + lastSub], scrolls: { ...prevKeys } })
      }
      lastSub = sub
      search = ''
      selected = new Set()
      loadEntries()
      const cur = getPackUI(packId)
      restoreContentScroll(cur?.scrolls?.['content:' + sub] ?? 0)
    }
  })

  $effect(() => {
    const el = document.querySelector('.content') as HTMLElement | null
    if (!el) return
    const onScr = () => {
      const cur = getPackUI(packId)
      const keys = { ...(cur?.scrolls ?? {}) }
      keys[currentSubScrollKey()] = readContentScroll()
      setPackUI(packId, { tab: cur?.tab ?? 'content', scroll: readContentScroll(), scrolls: keys })
    }
    el.addEventListener('scroll', onScr, { passive: true })
    return () => el.removeEventListener('scroll', onScr)
  })

  $effect(() => {
    if (dupFocusSignal > 0 && sub !== 'mods' && canMods) sub = 'mods'
  })

  // Завантаження списку.
  async function loadEntries() {
    const run = ++loadRun
    if (activeTab.mods) return
    const id = packId, dir = activeTab.contentDir, key = dir + ':' + id
    const current = () => run === loadRun && id === packId
    if (key !== shownKey) {
      shownKey = key
      const known = recallList<ContentFileEntry>(key)
      entries = known ?? []
      if (!known) {
        expected = recallCount(key)
        App.CountContent(id, dir).then((n) => { if (current()) expected = n }).catch(() => {})
      }
    }
    scanning = true
    err = ''
    try {
      // Файли на диску видно одразу, а перевірка оновлень у мережі доповнює вже показаний список.
      if (!entries.length) {
        const local = (await App.ScanContentFiles(id, dir)) ?? []
        if (!current()) return
        entries = local
      }
      if (entries.length) scanning = false
      const list = (await App.RefreshContentUpdates(id, dir, mcVersion)) ?? []
      if (!current()) return
      entries = list
      rememberList(key, list)
    } catch (e: any) {
      if (!current()) return
      err = String(e)
      entries = []
    } finally {
      if (current()) scanning = false
    }
  }
	  async function checkUpdates() {
	    if (activeTab.mods) return
	    await loadEntries()
	    toast(t('content.updatesChecked'), 'success')
	  }

	  const updatableCount = $derived(entries.filter(e => !e.isDir && e.hasUpdate).length)
	  let updatingAll = $state(false)
	  let updateAllDone = $state(0)

	  function pickBestUpdateOption(opts: ModVersionOption[]): ModVersionOption | null {
	    const candidates = opts.filter(o => !o.isCurrent && o.url && o.filename)
	    if (candidates.length === 0) return null
	    for (const o of candidates) if (!o.versionType || o.versionType === 'release') return o
	    return candidates[0]
	  }

	  // Оновити один файл одразу до найкращої версії (кнопка-стрілка на рядку з бейджем оновлення).
	  async function updateEntry(e: ContentFileEntry): Promise<string | null> {
	    if (!guardNotRunning()) return null
	    const opts = (await App.GetContentVersions(packId, activeTab.contentDir, e.fileName, mcVersion)) ?? []
	    const best = pickBestUpdateOption(opts)
	    if (!best) return null
	    await App.InstallContentVersion(packId, activeTab.contentDir, e.fileName, best)
	    return best.versionNumber
	  }

	  async function updateOne(e: ContentFileEntry) {
	    if (updatingAll) return
	    try {
	      const v = await updateEntry(e)
	      if (v) {
	        await loadEntries()
	        toast(t('content.versionInstalled', { name: e.name, version: v }), 'success')
	      }
	    } catch (ex: any) {
	      toast(t('content.updateFail', { name: e.name, error: ex }), 'error')
	    }
	  }

	  // Послідовно оновлює всі файли з бейджем «оновлення» (як «Оновити всі» у модах): стабільні спершу, лічильник — у статус-рядку тулбара.
	  async function updateAllNow() {
	    if (updatingAll || updatableCount === 0) return
	    if (!guardNotRunning()) return
	    const targets = entries.filter(e => !e.isDir && e.hasUpdate)
	    updatingAll = true
	    updateAllDone = 0
	    let failed = 0
	    try {
	      for (const e of targets) {
	        try {
	          await updateEntry(e)
	        } catch {
	          failed++
	        }
	        updateAllDone++
	      }
	      await loadEntries()
	      const ok = targets.length - failed
	      if (failed === 0) {
	        toast(t('content.updateDone', { n: ok }), 'success')
	      } else {
	        toast(t('content.updatePartial', { ok, failed }), ok > 0 ? 'warn' : 'error')
	      }
	    } finally {
	      updatingAll = false
	    }
	  }


  // Дії з одним записом.
  async function toggleEntry(e: ContentFileEntry) {
    try {
      await App.ToggleContentFile(packId, activeTab.contentDir, e.fileName, !e.enabled)
      await loadEntries()
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    }
  }

  async function deleteEntry(e: ContentFileEntry) {
    if (!guardNotRunning()) return
    const ok = await confirmDialog(
      t('content.deleteConfirm', { name: e.name }),
      t('content.deleteConfirmHint'),
      { confirmLabel: t('delete'), cancelLabel: t('cancel'), danger: true }
    )
    if (!ok) return
    try {
      await App.DeleteContentFile(packId, activeTab.contentDir, e.fileName)
      selected.delete(e.fileName)
      selected = new Set(selected)
      await loadEntries()
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    }
  }

  async function openFolder() {
    try { await App.OpenContentFolder(packId, activeTab.contentDir) }
    catch (ex: any) { toast(t('error.withMessage', { message: ex }), 'error') }
  }

  // Відкрити сторінку проєкту (якщо є projectId та source).
  // Файл ще не розпізнано фоновою перевіркою — шукаємо проєкт у момент кліку.
  function isPageClickable(e: ContentFileEntry) {
    return !!onOpenModPage && !e.isDir
  }
  let openingPage = $state('')
  async function openProjectPage(e: ContentFileEntry) {
    if (!onOpenModPage || openingPage) return
    if (e.projectId && e.source && e.source !== 'unknown') {
      onOpenModPage(e.source, e.projectId)
      return
    }
    openingPage = e.fileName
    try {
      const ref = await App.GetContentProjectRef(packId, activeTab.contentDir, e.fileName, mcVersion)
      if (ref?.projectId && ref.source) onOpenModPage(ref.source, ref.projectId)
      else toast(t('content.noLink'), 'info', 7000, onSearchContent ? { label: t('mods.findByName'), onClick: () => onSearchContent?.(activeTab.projectType, e.fileName.replace(/\.(zip|jar)(\.disabled)?$/i, '').replace(/[-_ ]+v?\d.*$/, '')) } : undefined)
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    } finally {
      openingPage = ''
    }
  }

  // Імпорт файлів (діалог + drag&drop).
  async function pickAndImportFiles() {
    if (importing) return
    if (!guardNotRunning()) return
    try {
      const paths = await App.PickContentFiles(activeTab.contentDir)
      if (!paths || paths.length === 0) return
      await importFiles(paths)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function importFiles(paths: string[]) {
    if (!guardNotRunning()) return
    importing = true
    try {
      const res = await App.ImportContentFiles(packId, activeTab.contentDir, paths)
      const imported = res?.imported ?? []
      const skipped  = res?.skipped  ?? []
      const failed   = res?.failed   ?? []
      if (imported.length > 0) toast(t('content.importedCount', { n: imported.length }), 'success')
      if (skipped.length  > 0) toast(t('content.importSkipped',  { n: skipped.length  }), 'info')
      if (failed.length   > 0) toast(t('content.importFailed',   { n: failed.length   }), 'error')
      await loadEntries()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      importing = false
    }
  }

  // Масові дії.
  async function bulkToggle(enable: boolean) {
    if (bulkWorking || selected.size === 0) return
    bulkWorking = true
    try {
      const files = [...selected]
      for (const f of files) {
        const e = entries.find(en => en.fileName === f)
        if (e && e.enabled !== enable)
          await App.ToggleContentFile(packId, activeTab.contentDir, f, enable)
      }
      await loadEntries()
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    } finally {
      bulkWorking = false
    }
  }

  async function bulkDelete() {
    if (bulkWorking || selected.size === 0) return
    if (!guardNotRunning()) return
    const ok = await confirmDialog(
      t('content.bulkDeleteConfirm', { n: selected.size }),
      t('content.bulkDeleteHint'),
      { confirmLabel: t('delete'), cancelLabel: t('cancel'), danger: true }
    )
    if (!ok) return
    bulkWorking = true
    try {
      for (const f of [...selected])
        await App.DeleteContentFile(packId, activeTab.contentDir, f)
      clearSelection()
      await loadEntries()
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    } finally {
      bulkWorking = false
    }
  }

  let copyEntry       = $state<ContentFileEntry | null>(null)
  let copyOpen        = $state(false)
  let copyQuery       = $state('')
  let copyTarget      = $state('')
  let copying         = $state(false)
  let copyPresence    = $state<Record<string, boolean>>({})
  let copyChecking    = $state(false)

  const copyCandidates = $derived<BuildView[]>(
    allBuilds.filter((b: BuildView) => b.build.id !== packId)
  )
  const copyAllowedIds = $derived<Set<string>>(new Set(copyCandidates.map(c => c.build.id)))

  async function openCopy(e: ContentFileEntry) {
    if (!guardNotRunning()) return
    copyEntry     = e
    copyQuery     = ''
    copyTarget    = ''
    copyPresence  = {}
    copyOpen      = true
    copyChecking  = true
    try {
      copyPresence = await App.CheckContentInBuilds(e.fileName, activeTab.contentDir) ?? {}
    } catch { }
    finally { copyChecking = false }
  }

  async function doCopy() {
    const entry = copyEntry
    if (!entry || !copyTarget || copying) return
    const tgt = copyCandidates.find(c => c.build.id === copyTarget)
    copying = true
    try {
      await App.SmartCopyContentFile(packId, activeTab.contentDir, entry.fileName, copyTarget, tgt?.build.mcVersion ?? mcVersion)
      toast(t('content.copyDone', { name: entry.name, pack: tgt?.build.name ?? copyTarget }), 'success')
      copyOpen = false
      copyEntry = null
    } catch (e: any) {
      const conflict = String(e).includes('уже є')
      if (conflict) {
        const ok = await confirmDialog(
          t('content.transferOverwrite', { name: entry.name, pack: tgt?.build.name ?? copyTarget }),
          t('content.transferOverwriteHint'),
          { confirmLabel: t('replace'), cancelLabel: t('cancel'), danger: true }
        )
        if (ok) {
          try {
            await App.TransferContentFile(packId, activeTab.contentDir, entry.fileName, copyTarget, true)
            toast(t('content.copyDone', { name: entry.name, pack: tgt?.build.name ?? copyTarget }), 'success')
            copyOpen = false
            copyEntry = null
          } catch (ex: any) {
            toast(t('error.withMessage', { message: ex }), 'error')
          }
        }
      } else {
        toast(t('error.withMessage', { message: e }), 'error')
      }
    } finally {
      copying = false
    }
  }

  let verEntry      = $state<ContentFileEntry | null>(null)
  let verOpen       = $state(false)
  let verLoading    = $state(false)
  let verVersions   = $state<ModVersionOption[]>([])
  let verErr        = $state('')
  let verInstalling = $state(false)

  async function openVersions(e: ContentFileEntry) {
    if (!guardNotRunning()) return
    verEntry   = e
    verOpen    = true
    verVersions = []
    verErr     = ''
    verLoading  = true
    try {
      verVersions = (await App.GetContentVersions(packId, activeTab.contentDir, e.fileName, mcVersion)) ?? []
    } catch (ex: any) {
      verErr = String(ex)
    } finally {
      verLoading = false
    }
  }

  async function installVersion(opt: ModVersionOption) {
    const e = verEntry
    if (!e || verInstalling) return
    if (!guardNotRunning()) return
    verInstalling = true
    try {
      await App.InstallContentVersion(packId, activeTab.contentDir, e.fileName, opt)
      await loadEntries()
      verOpen  = false
      verEntry = null
      toast(t('content.versionInstalled', { name: e.name, version: opt.versionNumber }), 'success')
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    } finally {
      verInstalling = false
    }
  }

  async function copyLink(e: ContentFileEntry) {
    try {
      const link = await App.GetContentFileLink(packId, activeTab.contentDir, e.fileName, mcVersion)
      if (!link) { toast(t('content.noLink'), 'info'); return }
      await navigator.clipboard.writeText(link)
      toast(t('content.linkCopied'), 'success')
    } catch (ex: any) {
      toast(t('error.withMessage', { message: ex }), 'error')
    }
  }
</script>

<div class="content-section">
  <div class="tabbar tb-slide ct-subtabs" role="tablist" use:slideTabs use:smoothTabsWheel style="--tb-acc:{activeTab.color}">
    {#each subTabs.filter(s => !s.mods || canMods) as st (st.id)}
      <button
        class="tab-btn ct-subtab"
        class:active={sub === st.id}
        role="tab"
        aria-selected={sub === st.id}
        onclick={() => sub = st.id}
      >
        <i class="ti {st.icon}"></i> {st.label()}
      </button>
    {/each}
  </div>

  {#if activeTab.mods}
    <PackModsSection
      {packId}
      {packName}
      {mcVersion}
      {loader}
      iconUrl={currentIconUrl}
      icon={currentIcon}
      color={currentColor}
      onSearchMods={onSearchContent ? (text?: string) => onSearchContent('mod', text) : null}
      {onOpenModPage}
      {dupFocusSignal}
      {running}
      {stickyTop}
      {packPicker}
    />
  {:else}
	    <div class="ct-toolbar" style={`--mt-top:${stickyTop}px`}>
	      <div class="ct-toolbar-main">
	        <SearchField bind:value={search} placeholder={t('content.search')} />
	        <SelectField
	          value={filter}
	          options={[
	            { value: 'all',      label: t('content.filterAll')      },
	            { value: 'enabled',  label: t('content.filterEnabled')  },
	            { value: 'disabled', label: t('content.filterDisabled') },
	          ]}
	          onchange={(v: string) => filter = v as 'all' | 'enabled' | 'disabled'}
	          minWidth="130px"
	          ariaLabel={t('content.search')}
	        />
	      </div>
	      <div class="ct-toolbar-actions">
	        {#if onSearchContent}
	          <button class="btn btn-ghost btn-sm" onclick={() => onSearchContent(activeTab.projectType)} use:launcherTip={t('content.addFromBrowser')}>
	            <i class="ti ti-world-search"></i> {t('content.addFromBrowser')}
	          </button>
	        {/if}
	        <button class="btn btn-ghost btn-sm" onclick={pickAndImportFiles} disabled={importing} use:launcherTip={t('content.addFile')}>
	          {#if importing}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-file-plus"></i>{/if} {t('content.addFile')}
	        </button>
	        <span class="ct-spacer"></span>
	        <button class="btn btn-ghost btn-sm" onclick={openFolder}>
	          <i class="ti ti-folder-open"></i> {t('content.openFolder')}
	        </button>
	        <button class="btn btn-ghost btn-sm" onclick={checkUpdates} disabled={scanning}>
	          <i class="ti {scanning ? 'ti-loader spin' : 'ti-refresh'}"></i> {t('content.checkUpdates')}
	        </button>
	        <button class="btn btn-primary btn-sm" onclick={updateAllNow}
	                disabled={updatingAll || updatableCount === 0 || scanning}
	                use:launcherTip={updatableCount > 0 ? t('content.updateAll') : t('content.updateAllNone')}>
	          {#if updatingAll}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-refresh"></i>{/if} {t('content.updateAll')}
	          {#if updatableCount > 0}<span class="upd-badge">{updatableCount}</span>{/if}
	        </button>
	      </div>
	    </div>

	    <div class="ct-status">
	      {#if scanning}
	        <span class="cs-item"><i class="ti ti-loader spin"></i> {t('content.loading')}</span>
	      {:else}
	        <span class="cs-item">{t('content.filesCount', { n: entries.length })}</span>
	        {#if updatableCount > 0}
	          <span class="cs-item acc"><i class="ti ti-arrow-up"></i> {t('content.updatesFound', { n: updatableCount })}</span>
	        {/if}
	        {#if err}<span class="cs-item err">{err}</span>{/if}
	      {/if}
	      {#if updatingAll}
	        <span class="cs-item acc"><i class="ti ti-loader spin"></i> {t('content.updateProgress', { done: updateAllDone, total: updatableCount })}</span>
	      {/if}
	    </div>


    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="ct-dropzone"
      style="--ct-c:{activeTab.color}"
      use:fileDrop={{ onfiles: importFiles }}
    >
      {#if scanning && entries.length === 0}
        <SkeletonRows count={expected} label={t('content.loading')} />

      {:else if err}
        <EmptyState icon="ti-alert-triangle" color="var(--red)" title={err} />

      {:else if entries.length === 0}
        <EmptyState icon={activeTab.icon} color={activeTab.color} title={t('content.emptyFolderTitle')} hint={t('content.emptyFolderHint')}>
          {#snippet actions()}
            <button class="btn btn-primary" onclick={pickAndImportFiles} disabled={importing}>
              {#if importing}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-file-plus"></i>{/if}
              {t('content.addFile')}
            </button>
            <button class="btn btn-ghost" onclick={openFolder}>
              <i class="ti ti-folder"></i> {t('content.openFolder')}
            </button>
            {#if onSearchContent}
              <button class="btn btn-ghost" onclick={() => onSearchContent(activeTab.projectType)}>
                <i class="ti ti-world-search"></i> {t('content.addFromBrowser')}
              </button>
            {/if}
          {/snippet}
          {#snippet footnote()}<i class="ti ti-download"></i> {t('content.emptyDropHint')}{/snippet}
        </EmptyState>

      {:else if visibleEntries.length === 0}
        <EmptyState icon="ti-search-off" color={activeTab.color} title={t('content.empty')} hint={t('content.emptyHint', { dir: activeTab.contentDir })} />

      {:else}
        <div class="ct-list">
          {#each visibleEntries as e, i (e.fileName)}
            {@const clickable = isPageClickable(e)}
            <div
              class="ct-row rise-in"
              class:off={!e.enabled}
              class:upd={e.hasUpdate}
              class:selected={selected.has(e.fileName)}
              style="animation-delay:{Math.min(i,14)*24}ms; --ct-c:{activeTab.color}"
            >
              <button
                type="button"
                role="checkbox"
                aria-checked={selected.has(e.fileName)}
                class="ct-check"
                class:checked={selected.has(e.fileName)}
                onclick={(ev: MouseEvent) => toggleSelect(e.fileName, ev)}
                aria-label={t('content.select')}
              >
                <i class="ti ti-check"></i>
              </button>

              {#if clickable}
                <button
                  type="button"
                  class="ct-ic clickable"
                  use:launcherTip={t('content.openPage')}
                  onclick={(ev: MouseEvent) => { ev.stopPropagation(); openProjectPage(e) }}
                >
                  {#if e.isDir}
                    <i class="ti ti-folder"></i>
                  {:else if e.iconUrl}
                    <img src={e.iconUrl} alt="" loading="lazy" />
                  {:else}
                    <i class="ti {activeTab.icon}"></i>
                  {/if}
                  {#if e.source === 'modrinth'}
                    <span class="ct-src" use:launcherTip={"Modrinth"}><img src={modrinthIcon} alt="Modrinth" loading="lazy" /></span>
                  {:else if e.source === 'curseforge'}
                    <span class="ct-src" use:launcherTip={"CurseForge"}><img src={curseforgeIcon} alt="CurseForge" loading="lazy" /></span>
                  {/if}
                </button>
              {:else}
                <div class="ct-ic">
                  {#if e.isDir}
                    <i class="ti ti-folder"></i>
                  {:else if e.iconUrl}
                    <img src={e.iconUrl} alt="" loading="lazy" />
                  {:else}
                    <i class="ti {activeTab.icon}"></i>
                  {/if}
                  {#if e.source === 'modrinth'}
                    <span class="ct-src" use:launcherTip={"Modrinth"}><img src={modrinthIcon} alt="Modrinth" loading="lazy" /></span>
                  {:else if e.source === 'curseforge'}
                    <span class="ct-src" use:launcherTip={"CurseForge"}><img src={curseforgeIcon} alt="CurseForge" loading="lazy" /></span>
                  {/if}
                </div>
              {/if}

              <div class="ct-info">
                <div class="ct-name">
                  {#if clickable}
                    <button
                      type="button"
                      class="ct-name-btn"
                      use:launcherTip={t('content.openPage')}
                      onclick={(ev: MouseEvent) => { ev.stopPropagation(); openProjectPage(e) }}
                    >{e.name}</button>
                  {:else}
                    <span>{e.name}</span>
                  {/if}
                  {#if e.hasUpdate}
                    <span class="badge upd" use:launcherTip={t('content.hasUpdate', { ver: e.latestVersion ?? '' })}>
                      <i class="ti ti-arrow-up"></i>{e.version ? e.version + ' → ' : ''}{e.latestVersion}
                    </span>
                  {/if}
                  {#if !e.enabled}
                    <span class="badge off">{t('content.off')}</span>
                  {/if}
                </div>
                <div class="ct-meta">
                  {#if e.version}{e.version}{/if}
                  {#if e.author} · {e.author}{/if}
                  {#if e.fileName} · {e.fileName}{/if}
                </div>
              </div>
	              <div class="ct-acts">
	                {#if !e.isDir}
	                  {#if e.hasUpdate}
	                    <button aria-label={t('content.updateOne')} class="icon-btn upd" onclick={() => updateOne(e)} use:launcherTip={t('content.updateOne')} disabled={updatingAll}>
	                      <i class="ti ti-arrow-up"></i>
	                    </button>
	                  {/if}
	                  <button aria-label={t('content.changeVersion')} class="icon-btn" onclick={() => openVersions(e)} use:launcherTip={t('content.changeVersion')}>
	                    <i class="ti ti-replace"></i>
	                  </button>
                  <button aria-label={t('content.copyLink')} class="icon-btn" onclick={() => copyLink(e)} use:launcherTip={t('content.copyLink')}>
                    <i class="ti ti-link"></i>
                  </button>
                {/if}
                <button aria-label={t('content.copyToPack')} class="icon-btn" onclick={() => openCopy(e)} use:launcherTip={t('content.copyToPack')}>
                  <i class="ti ti-copy"></i>
                </button>
                <button aria-label={t('content.delete')} class="icon-btn del" onclick={() => deleteEntry(e)} use:launcherTip={t('content.delete')}>
                  <i class="ti ti-trash"></i>
                </button>
                <button
                  class="ct-toggle"
                  class:on={e.enabled}
                  onclick={() => toggleEntry(e)}
                  use:launcherTip={e.enabled ? t('content.disable') : t('content.enable')}
                  aria-label={e.enabled ? t('content.disable') : t('content.enable')}
                >
                  <span class="ct-knob"></span>
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    {#if selectMode}
      <div class="ct-bulk-bar">
        <div class="ct-bulk-icons">
          {#each selectedPreview as e (e.fileName)}
            <div class="ct-bulk-ic">
              {#if e.iconUrl}<img src={e.iconUrl} alt="" />{:else}<i class="ti {activeTab.icon}"></i>{/if}
            </div>
          {/each}
        </div>
        <span class="ct-bulk-count">{t('content.selectedCount', { n: selected.size })}</span>
        <div class="ct-bulk-spacer"></div>
        <button class="btn btn-ghost btn-sm" onclick={() => bulkToggle(true)} disabled={bulkWorking}>
          <i class="ti ti-power"></i> {t('content.bulkEnable')}
        </button>
        <button class="btn btn-ghost btn-sm" onclick={() => bulkToggle(false)} disabled={bulkWorking}>
          <i class="ti ti-power-off"></i> {t('content.bulkDisable')}
        </button>
        <button class="btn btn-ghost btn-sm" onclick={selectAllVisible} disabled={bulkWorking} use:launcherTip={t('content.selectAll')}>
          <i class="ti ti-square-check"></i> {t('content.selectAll')}
        </button>
        <button class="btn btn-ghost btn-sm ct-bulk-del" onclick={bulkDelete} disabled={bulkWorking}>
          <i class="ti ti-trash"></i> {t('content.bulkDelete')}
        </button>
        <button aria-label={t('content.clearSelection')} class="ct-bulk-clear" onclick={clearSelection} use:launcherTip={t('content.clearSelection')}>
          <i class="ti ti-x"></i>
        </button>
      </div>
    {/if}
  {/if}
</div>

{#if copyOpen && copyEntry}
  {@const entry = copyEntry}
  <UiModal
    open={true}
    size="lg"
    title={t('content.copyToPackTitle', { name: entry.name })}
    icon="ti-copy"
    onclose={() => { copyOpen = false; copyEntry = null }}
  >
    <p class="ct-modal-hint">{t('content.copyToPackHint', { name: entry.name })}</p>
    <p class="ct-modal-compat">{t('content.copyCompatNote')}</p>

    <div class="ct-modal-search">
      <i class="ti ti-search"></i>
      <input bind:value={copyQuery} placeholder={t('content.search')} />
    </div>

    {#if copyChecking}
      <div class="ct-modal-checking">
        <i class="ti ti-loader spin"></i> {t('content.copyChecking')}
      </div>
    {:else}
      <div class="ct-modal-list">
        {#if packPicker && packPicker.items.length > 0}
          <PackPicker
            items={packPicker.items}
            rowById={packPicker.rowById}
            folderById={packPicker.folderById}
            selected={copyTarget}
            onselect={(id: string) => copyTarget = id}
            query={copyQuery}
            allowedIds={copyAllowedIds}
            subtitle={(r, id) => {
              const already = copyPresence[id]
              return (already ? '✓ ' + t('content.alreadyIn') + '  ·  ' : '') + (r.loader ?? '') + ' · ' + (r.mcVersion ?? '')
            }}
          />
        {:else}
          {#each copyCandidates.filter((c: BuildView) => !copyQuery || c.build.name.toLowerCase().includes(copyQuery.toLowerCase())) as cp (cp.build.id)}
            <button
              class="ct-pack-item"
              class:sel={copyTarget === cp.build.id}
              onclick={() => copyTarget = cp.build.id}
            >
              <div class="ct-pack-ic" style="--pcol:{cp.build.color}">
                <i class="ti {cp.build.icon || 'ti-puzzle'}"></i>
              </div>
              <div class="ct-pack-info">
                <div class="ct-pack-name">{cp.build.name}</div>
                <div class="ct-pack-sub">{cp.build.loaderType} · {cp.build.mcVersion}</div>
              </div>
              {#if copyPresence[cp.build.id]}
                <span class="ct-presence-badge already">{t('content.alreadyIn')}</span>
              {:else}
                <span class="ct-presence-badge can">{t('content.canInstall')}</span>
              {/if}
              <i class="ti ti-check ct-pack-check"></i>
            </button>
          {:else}
            <div class="ct-modal-empty"><i class="ti ti-search-off"></i> —</div>
          {/each}
        {/if}
      </div>
    {/if}

    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => { copyOpen = false; copyEntry = null }}>{t('cancel')}</button>
      <button class="btn btn-primary" disabled={!copyTarget || copying} onclick={doCopy}>
        {#if copying}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-copy"></i>{/if}
        {t('content.copyBtn')}
      </button>
    {/snippet}
  </UiModal>
{/if}

{#if verOpen && verEntry}
  <UiModal
    open={true}
    size="lg"
    title={t('content.changeVersionTitle', { name: verEntry.name })}
    icon="ti-replace"
    color="var(--violet)"
    onclose={() => { verOpen = false; verEntry = null }}
  >
    <div class="ct-modal-hint" style="margin-bottom:10px">{t('content.changeVersionHint', { name: verEntry.name })}</div>
    <div class="ct-verlist">
      {#if verLoading}
        <SkeletonRows count={6} height={56} icon={0} label={t('content.loadingVersions')} />
      {:else if verErr}
        <div class="ct-ver-note" style="color:var(--red)">{verErr}</div>
      {:else if verVersions.length === 0}
        <div class="ct-ver-note">{t('content.noVersions')}</div>
      {:else}
        {#each verVersions as v (v.id)}
          <button
            class="ct-ver-row"
            class:cur={v.isCurrent}
            disabled={v.isCurrent || verInstalling}
            onclick={() => installVersion(v)}
          >
            <i class="ti {v.isCurrent ? 'ti-check' : 'ti-download'}"></i>
            <span class="ct-ver-name">{v.versionNumber}</span>
            <span class="ct-ver-type">{v.versionType ?? v.gameVersion ?? ''}</span>
            <span class="ct-ver-date">{v.datePublished ? new Date(v.datePublished).toLocaleDateString() : ''}</span>
          </button>
        {/each}
      {/if}
    </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => { verOpen = false; verEntry = null }}>{t('close')}</button>
    {/snippet}
  </UiModal>
{/if}

{#if runningLocked}
  <UiModal
    open={true}
    size="sm"
    title={t('content.lockedWhileRunning')}
    subtitle={t('content.lockedWhileRunningHint')}
    icon="ti-lock"
    color="var(--orange)"
    onclose={() => runningLocked = false}
  >
    <p class="ct-modal-hint">{t('content.lockedWhileRunningBody')}</p>
    {#snippet footer()}
      <button class="btn btn-primary" onclick={() => runningLocked = false}>{t('content.lockedOk')}</button>
    {/snippet}
  </UiModal>
{/if}

<style>
  .content-section { display: flex; flex-direction: column; gap: 12px; }

  .ct-subtabs.tabbar { margin: 0; align-self: center; justify-content: center; max-width: 100%; padding: 4px; border-radius: 13px; }
  .ct-subtabs.tabbar::before { top: 4px; bottom: 4px; border-radius: 10px; }
  .ct-subtabs.tabbar::after { bottom: 4px; }
  .ct-subtabs .ct-subtab.tab-btn { padding: 7px 14px; font-size: 12.5px; }

	  /* Рядок пошуку й під ним рядок кнопок. */
	  .ct-toolbar {
	    display: flex; flex-direction: column; gap: 8px;
	    position: sticky; top: var(--mt-top, 0px); z-index: 18;
	    margin: -4px -4px 4px; padding: 8px 4px 10px;
	    background: linear-gradient(180deg,
	      color-mix(in srgb, var(--bg-page) 92%, transparent) 0%,
	      color-mix(in srgb, var(--bg-page) 78%, transparent) 100%);
	    backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
	    border-radius: 0 0 var(--r-lg) var(--r-lg);
	  }
	  .ct-toolbar-main    { display: flex; align-items: center; gap: 8px; min-width: 0; }
	  .ct-toolbar-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
	  .ct-spacer { flex: 1; }
	  .ct-toolbar-actions .btn { height: 36px; white-space: nowrap; }
	  .ct-toolbar-actions .btn:has(.upd-badge) { overflow: visible; }
	  /* Лежить на куті кнопки й не міняє її ширини. */
	  .ct-toolbar-actions .upd-badge {
	    position: absolute; top: -7px; right: -5px; box-sizing: border-box;
	    display: inline-flex; align-items: center; justify-content: center;
	    min-width: 20px; height: 20px; padding: 0 5px; border-radius: 999px; border: 2px solid var(--orange);
	    background: var(--bg-card); color: var(--orange); font-size: var(--fs-min); font-weight: 800;
	  }
	  .ct-addbtn { white-space: nowrap; }


	  .ct-status { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; font-size: 11.5px; color: var(--text-mute); min-height: 16px; margin: 0 2px 6px; }
	  .cs-item { display: inline-flex; align-items: center; gap: 5px; }
	  .cs-item.acc { color: var(--orange); font-weight: 600; }
	  .cs-item.err { color: var(--red); }


  .ct-dropzone { position: relative; border-radius: var(--r-md); transition: background .15s; }

  .ct-list { display: flex; flex-direction: column; gap: 8px; }

  .ct-row {
    display: flex; align-items: center; gap: 14px;
    padding: 12px 16px; border-radius: var(--r-md);
    background: var(--bg-panel); border: 1px solid var(--border);
    transition: border-color .15s;
    position: relative; z-index: 0;
    content-visibility: auto; contain-intrinsic-size: auto 64px;
  }
  .ct-row:hover { border-color: var(--border-hi, rgba(255,255,255,.16)); }
  .ct-row.upd  { border-color: rgba(var(--orange-rgb, 255,160,0), .4); }
  .ct-row.off  { opacity: .55; }
  .ct-row.selected { border-color: rgba(255,138,0,.5); background: rgba(255,138,0,.05); }

  .ct-check {
    width: 18px; height: 18px; flex-shrink: 0; margin: 0; padding: 0;
    border-radius: 6px; border: 1.5px solid var(--border-hi);
    background: var(--bg-input);
    display: flex; align-items: center; justify-content: center;
    color: transparent; cursor: pointer; font-size: 13px; line-height: 1;
    transition: border-color .15s, background .15s, color .12s, transform .12s;
  }
  .ct-check:hover { border-color: var(--orange); transform: scale(1.08); }
  .ct-check.checked { background: var(--orange); border-color: var(--orange); color: #fff; }
  .ct-check.checked:hover { background: color-mix(in srgb, var(--orange) 85%, #fff); }

  .ct-ic {
    position: relative; width: 40px; height: 40px; min-width: 40px; border-radius: 10px;
    background: color-mix(in srgb, var(--ct-c) 14%, var(--bg-input));
    border: 1px solid color-mix(in srgb, var(--ct-c) 28%, var(--border));
    display: flex; align-items: center; justify-content: center;
    color: var(--ct-c); font-size: 18px; overflow: visible;
  }
  .ct-ic img { width: 100%; height: 100%; object-fit: cover; border-radius: 9px; }
  button.ct-ic {
    padding: 0; cursor: pointer; font-family: inherit;
    transition: border-color .15s, transform .1s;
  }
  button.ct-ic:hover { border-color: var(--ct-c); }
  button.ct-ic:active { transform: scale(.96); }

  .ct-src {
    position: absolute; right: -6px; bottom: -6px; width: 17px; height: 17px; border-radius: 50%;
    overflow: hidden; display: flex; align-items: center; justify-content: center;
    border: 2px solid var(--bg-panel); background: var(--bg-panel);
  }
  .ct-src img { width: 100%; height: 100%; object-fit: cover; display: block; }

  .ct-info { flex: 1; min-width: 0; }
  .ct-name {
    font-size: 13px; font-weight: 700; color: var(--text, #eee);
    display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
  }
  .ct-name-btn {
    padding: 0; margin: 0; border: none; background: transparent; cursor: pointer;
    font: inherit; font-weight: 700; color: var(--text); text-align: left;
  }
  .ct-name-btn:hover { color: var(--violet-l, #c4b5fd); text-decoration: underline; }
  .ct-meta {
    font-size: var(--fs-min); color: var(--text-mute, #999); margin-top: 2px;
    font-family: var(--font-mono);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }

  .badge { font-size: var(--fs-min); font-weight: 700; padding: 2px 7px; border-radius: 5px; font-family: var(--font-mono); letter-spacing: .3px; }
  .badge.upd { background: rgba(16,185,129,.15); color: var(--green, #3ddc84); display: inline-flex; align-items: center; gap: 3px; }
  .badge.upd .ti-arrow-up { font-size: 9px; }
  .badge.off { background: var(--bg-input); color: var(--text-mute, #999); border: 1px solid var(--border); }

  .ct-acts { display: flex; align-items: center; gap: 2px; flex-shrink: 0; }
  .icon-btn {
    width: 30px; height: 30px; border-radius: 7px; background: transparent; border: none; cursor: pointer;
    display: flex; align-items: center; justify-content: center; color: var(--text-mute); font-size: 15px;
    transition: background .15s, color .15s;
  }	  .icon-btn:hover { background: rgba(255,255,255,.08); color: var(--text); }
	  .icon-btn.del:hover { background: rgba(239,68,68,.12); color: var(--red, #ff5c5c); }
	  .icon-btn.upd { color: var(--green, #3ddc84); }
	  .icon-btn.upd:hover { background: rgba(16,185,129,.14); color: var(--green, #3ddc84); }
	  .icon-btn:disabled { opacity: .5; cursor: default; }

  .ct-toggle {
    position: relative; width: 42px; height: 24px; min-width: 42px;
    background: var(--bg-input); border-radius: 14px; cursor: pointer;
    transition: background .2s; border: 1px solid var(--border);
    padding: 0; flex-shrink: 0;
  }
  .ct-toggle::after {
    content: ''; position: absolute; top: 2px; left: 3px; width: 18px; height: 18px;
    border-radius: 50%; background: var(--text-mute); transition: transform .22s, background .22s;
    box-shadow: 0 2px 4px rgba(0,0,0,.4);
  }
  .ct-toggle.on { background: rgba(255,138,0,.25); border-color: rgba(255,138,0,.4); }
  .ct-toggle.on::after { transform: translateX(18px); background: var(--orange); box-shadow: 0 2px 8px rgba(255,138,0,.5); }
  .ct-knob { display: none; }

  .ct-bulk-bar {
    position: sticky; bottom: 8px; z-index: 15;
    display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
    padding: 8px 12px; background: var(--bg-panel);
    border: 1px solid rgba(255,138,0,.4); border-radius: var(--r-md);
    box-shadow: 0 6px 20px rgba(0,0,0,.35);
  }
  .ct-bulk-icons { display: flex; align-items: center; flex-shrink: 0; }
  .ct-bulk-ic {
    width: 26px; height: 26px; border-radius: 7px; overflow: hidden;
    background: var(--bg-input); border: 2px solid var(--bg-panel);
    display: flex; align-items: center; justify-content: center;
    font-size: 12px; color: var(--text-dim);
    margin-left: -8px;
  }
  .ct-bulk-ic:first-child { margin-left: 0; }
  .ct-bulk-ic img { width: 100%; height: 100%; object-fit: cover; }
  .ct-bulk-count { font-size: 12.5px; font-weight: 700; color: var(--text); white-space: nowrap; }
  .ct-bulk-spacer { flex: 1; }
  .ct-bulk-del:hover { background: rgba(239,68,68,.12); color: var(--red); }
  .ct-bulk-clear {
    width: 24px; height: 24px; border-radius: 6px; background: transparent; border: none; cursor: pointer;
    display: flex; align-items: center; justify-content: center; color: var(--text-mute); flex-shrink: 0;
  }
  .ct-bulk-clear:hover { background: rgba(255,255,255,.08); color: var(--text); }

  .ct-modal-hint {
    font-size: 12.5px; color: var(--text-mute); margin: 0 0 4px;
  }
  .ct-modal-compat {
    font-size: 11px; color: var(--text-dim); margin: 0 0 12px;
    padding: 6px 10px; background: rgba(255,255,255,.04); border-radius: 7px;
    border: 1px solid var(--border);
  }
  .ct-modal-search {
    display: flex; align-items: center; gap: 8px;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-sm);
    padding: 0 11px; height: 32px; margin-bottom: 10px;
  }
  .ct-modal-search i { color: var(--text-dim); font-size: 14px; }
  .ct-modal-search input { flex: 1; background: none; border: none; outline: none; color: var(--text); font-size: 12.5px; }
  .ct-modal-checking {
    padding: 20px; text-align: center; color: var(--text-mute); font-size: 12px;
    display: flex; align-items: center; justify-content: center; gap: 8px;
  }
  .ct-modal-list { display: flex; flex-direction: column; gap: 6px; max-height: 45vh; overflow-y: auto; }
  .ct-modal-empty { padding: 20px; text-align: center; color: var(--text-mute); font-size: 12px; }

  .ct-pack-item {
    display: flex; align-items: center; gap: 12px;
    padding: 10px 14px; border-radius: var(--r-md);
    background: var(--bg-input); border: 1px solid var(--border);
    color: var(--text); cursor: pointer; text-align: left; width: 100%;
    transition: border-color .15s, background .15s;
  }
  .ct-pack-item:hover { border-color: var(--border-hi); background: rgba(255,255,255,.04); }
  .ct-pack-item.sel { border-color: var(--violet, #a78bfa); background: rgba(167,139,250,.08); }
  .ct-pack-ic {
    width: 36px; height: 36px; min-width: 36px; border-radius: 9px;
    display: flex; align-items: center; justify-content: center; font-size: 16px;
    background: color-mix(in srgb, var(--pcol) 16%, transparent);
    border: 1px solid color-mix(in srgb, var(--pcol) 28%, transparent);
    color: var(--pcol);
  }
  .ct-pack-info { flex: 1; min-width: 0; }
  .ct-pack-name { font-size: 13px; font-weight: 600; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ct-pack-sub  { font-size: var(--fs-min); color: var(--text-mute); font-family: var(--font-mono); }
  .ct-pack-check { color: var(--violet, #a78bfa); opacity: 0; transition: opacity .12s; }
  .ct-pack-item.sel .ct-pack-check { opacity: 1; }

  .ct-presence-badge {
    font-size: var(--fs-min); font-weight: 700; padding: 2px 7px; border-radius: 5px;
    font-family: var(--font-mono); letter-spacing: .3px; white-space: nowrap; flex-shrink: 0;
  }
  .ct-presence-badge.already { background: rgba(16,185,129,.15); color: var(--green, #3ddc84); }
  .ct-presence-badge.can     { background: rgba(167,139,250,.12); color: var(--violet, #a78bfa); }

  .ct-verlist { display: flex; flex-direction: column; gap: 4px; max-height: 45vh; overflow: auto; }
  .ct-ver-note {
    padding: 18px; text-align: center; color: var(--text-mute); font-size: 12px;
    display: flex; align-items: center; justify-content: center; gap: 6px;
  }
  .ct-ver-row {
    display: flex; align-items: center; gap: 8px; width: 100%;
    padding: 8px 12px; border-radius: 8px; text-align: left;
    background: var(--bg-input); border: 1px solid var(--border);
    color: var(--text); font-size: 12.5px; cursor: pointer;
    transition: all .15s ease;
  }
  .ct-ver-row:hover:not(:disabled) { border-color: var(--violet, #a78bfa); }
  .ct-ver-row:disabled { opacity: .7; cursor: default; }
  .ct-ver-row.cur { border-color: var(--green, #3ddc84); }
  .ct-ver-row.cur i { color: var(--green, #3ddc84); }
  .ct-ver-row i { color: var(--violet, #a78bfa); }
  .ct-ver-name { flex: 1; font-weight: 600; }
  .ct-ver-type { font-size: 11px; color: var(--text-mute); }
  .ct-ver-date { font-size: 11px; color: var(--text-mute); }
</style>
