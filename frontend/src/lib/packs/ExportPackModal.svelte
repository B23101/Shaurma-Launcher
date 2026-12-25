<script lang="ts">
  import ExportRulesModal from './rules/ExportRulesModal.svelte'
  import { countRules } from './rules/packRules'
  let rulesOpen = $state(false)
  let rulesCount = $state(0)
  $effect(() => { if (packId) App.GetPackExportRules(packId).then((v) => { rulesCount = countRules(v?.rules) }).catch(() => {}) })
  import { formatBytes } from '../ui/format'
  import UiModal from '../ui/UiModal.svelte'
  import { onMount, onDestroy, type Snippet } from 'svelte'
  import { t } from '../i18n.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import ExportForge from './ExportForge.svelte'
  import ExportTreeNode, { type ExportTreeNodeData } from './ExportTreeNode.svelte'
  import modrinthIcon from '../../assets/images/Modrinth_icon.png'
  import curseforgeIcon from '../../assets/images/curseforge_icon.png'
  import shaurmaIcon from '../../assets/images/appicon.png'
  import type { ExportCandidate, ExportProgress, ExportPackResult, ExportShaurmpackRequest, ExportShaurmpackResult } from '../types'
  import EmptyState from '../ui/EmptyState.svelte'

  let {
    packId = '',
    packName = '',
    picker,
    onClose = () => {}
  }: {
    packId?: string
    packName?: string
    /** Рядок вибору варіанта, якщо збірка їх має. */
    picker?: Snippet
    onClose?: () => void
  } = $props()

  // svelte-ignore state_referenced_locally
  const storageKey = `shaurma.export.${packId}`

  let loadingCandidates = $state(true)
  let included = $state<string[]>([])
  let excluded = $state<string[]>([])
  // svelte-ignore state_referenced_locally
  let name = $state(packName)
  let version = $state('1.0.0')
  let summary = $state('')
  let formats = $state<string[]>(['mrpack'])
  let outDir = $state('')

  let exporting = $state(false)
  let progress = $state<ExportProgress | null>(null)
  let forge = $state<ReturnType<typeof ExportForge> | null>(null)
  let forgeBuffer: ExportProgress[] = []
  let forgeRounds = $state(1)
  let progressUnsub: (() => void) | null = null

  let tree = $state<ExportTreeNodeData[]>([])

  onMount(async () => {
    try {
      tree = makeNodes((await App.ListExportCandidates(packId)) ?? [])
      await restoreSelection()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      loadingCandidates = false
    }
  })

  onDestroy(() => {
    progressUnsub?.()
  })

  type SavedSelection = { included?: string[]; excluded?: string[]; formats?: string[]; outDir?: string; name?: string; version?: string; summary?: string }

  // restoreSelection — відновлює збережений вибір із БД (export_settings).
  async function restoreSelection() {
    let saved: SavedSelection | null = null
    try {
      const dbRaw = await App.GetExportSettings(packId)
      if (dbRaw) saved = JSON.parse(dbRaw)
    } catch { }
    if (!saved) {
      try {
        const raw = localStorage.getItem(storageKey)
        if (raw) saved = JSON.parse(raw)
      } catch { }
    }
    if (saved?.included?.length) {
      included = [...saved.included]
    } else {
      included = tree.filter(node => node.defaultSelected).map(node => node.path)
    }
    if (saved?.excluded) excluded = [...saved.excluded]
    if (saved?.formats?.length) formats = [...saved.formats].filter(f => f !== 'zip')
    if (saved?.outDir) outDir = saved.outDir
    if (saved?.name) name = saved.name
    if (saved?.version) version = saved.version
    if (saved?.summary) summary = saved.summary
    syncChecks()
  }

  // persistSelection пише в обидва місця: БД (основне джерело правди, переживає переустановлення) і localStorage.
  function persistSelection() {
    const payload = JSON.stringify({ included, excluded, formats, outDir, name, version, summary })
    try {
      localStorage.setItem(storageKey, payload)
    } catch { }
    App.SaveExportSettings(packId, payload).catch(() => { })
  }

  function makeNodes(entries: ExportCandidate[]): ExportTreeNodeData[] {
    return entries.map(entry => ({
      ...entry,
      children: [],
      state: 'unchecked',
      hasUnloadedChildren: entry.type === 'directory',
    }))
  }

  async function loadFolder(node: ExportTreeNodeData) {
    if (node.loadingChildren || !node.hasUnloadedChildren) return
    node.loadingChildren = true
    try {
      const entries = await App.ListExportFolderCandidates(packId, node.path)
      node.children = makeNodes(entries ?? [])
      node.hasUnloadedChildren = false
      syncChecks()
    } catch (e: any) {
      node.collapsed = true
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      node.loadingChildren = false
    }
  }

  function ancestorPaths(paths: string[]): Set<string> {
    const ancestors = new Set<string>()
    for (const path of paths) {
      for (let slash = path.indexOf('/'); slash !== -1; slash = path.indexOf('/', slash + 1)) {
        ancestors.add(path.slice(0, slash))
      }
    }
    return ancestors
  }

  // nodeState — стан вузла з успадкуванням, як на бекенді.
  function nodeState(n: ExportTreeNodeData, own: boolean): 'checked' | 'unchecked' | 'indeterminate' {
    if (n.type === 'file' || n.children.length === 0) return own ? 'checked' : 'unchecked'
    const childStates = n.children.map(c => c.state)
    if (childStates.every(s => s === 'checked')) return 'checked'
    if (childStates.every(s => s === 'unchecked')) return 'unchecked'
    return 'indeterminate'
  }

  // syncChecks — один прохід дерева знизу вгору (post-order): стан кожного вузла рахується рівно один раз, з уже готових n.state.
  function syncChecks() {
    const includedSet = new Set(included)
    const excludedSet = new Set(excluded)
    const foldersWithIncludes = ancestorPaths(included)
    const foldersWithExcludes = ancestorPaths(excluded)
    let files = 0
    let bytes = 0
    let uncounted = false
    const walk = (nodes: ExportTreeNodeData[], inherited: boolean) => {
      for (const n of nodes) {
        const own = excludedSet.has(n.path) ? false : includedSet.has(n.path) ? true : inherited
        walk(n.children, own)
        const mixed = n.hasUnloadedChildren && (own ? foldersWithExcludes.has(n.path) : foldersWithIncludes.has(n.path))
        n.state = mixed ? 'indeterminate' : nodeState(n, own)
        if (n.hasUnloadedChildren && n.state !== 'unchecked') uncounted = true
        if (n.type === 'file' && own) {
          files++
          bytes += n.size ?? 0
        }
      }
    }
    walk(tree, false)
    selectedFiles = files
    selectedBytes = bytes
    hasUncountedFiles = uncounted
  }


  // toggleNode ставить правило на вузол і прибирає правила нащадків: папка покриває весь свій вміст.
  function toggleNode(n: ExportTreeNodeData) {
    const nowChecked = n.state !== 'checked'
    const outsideNode = (path: string) => path !== n.path && !path.startsWith(n.path + '/')
    included = included.filter(outsideNode)
    excluded = excluded.filter(outsideNode)
    if (nowChecked) included = [...included, n.path]
    else excluded = [...excluded, n.path]
    syncChecks()
  }

  function selectAll() {
    included = tree.map(n => n.path)
    excluded = []
    syncChecks()
  }

  function clearAll() {
    included = []
    excluded = tree.map(n => n.path)
    syncChecks()
  }


  let selectedFiles = $state(0)
  let selectedBytes = $state(0)
  let hasUncountedFiles = $state(false)
  const hasSelection = $derived(selectedFiles > 0 || hasUncountedFiles)
  const canExport = $derived(!exporting && name.trim() !== '' && formats.length > 0 && outDir.trim() !== '' && hasSelection)

  function toggleFormat(f: string, on2: boolean) {
    formats = on2 ? [...new Set([...formats, f])] : formats.filter(x => x !== f)
  }

  async function startExport(force = false) {
    if (exporting) return
    if (name.trim() === '') { toast(t('export.needName'), 'error'); return }
    if (formats.length === 0) { toast(t('export.needFormat'), 'error'); return }
    persistSelection()

    exporting = true
    progress = null
    forgeBuffer = []
    subscribeProgress()

    const regularFormats = formats.filter(f => f !== 'shaurmpack') as ('mrpack' | 'curseforge')[]
    const wantShaurmpack = formats.includes('shaurmpack')
    const doneFiles: string[] = []
    forgeRounds = (regularFormats.length > 0 ? 1 : 0) + (wantShaurmpack ? 1 : 0)

    try {
      if (regularFormats.length > 0) {
        const res: ExportPackResult = await App.ExportPack({
          packId,
          name: name.trim(),
          version: version.trim() || '1.0.0',
          summary,
          formats: regularFormats,
          outDir,
          included,
          excluded,
          force
        })
        if (res.conflicts && res.conflicts.length > 0) {
          const files = res.conflicts.map(f => f.split(/[\\/]/).pop() ?? f).join('\n')
          const ok = await confirmDialog(t('export.conflictTitle'), t('export.conflictMsg', { files }), {
            confirmLabel: t('export.conflictDelete'),
            cancelLabel: t('export.cancelBtn'),
            danger: true
          })
          if (ok) {
            exporting = false
            progressUnsub?.()
            progressUnsub = null
            await startExport(true)
            return
          }
          exporting = false
          return
        }
        doneFiles.push(...(res.files ?? []))
      }

      if (wantShaurmpack) {
        const req: ExportShaurmpackRequest = {
          packId,
          name: name.trim(),
          version: version.trim() || '1.0.0',
          description: summary,
          outDir,
          included,
          excluded,
          force
        }
        const sres: ExportShaurmpackResult = await App.ExportShaurmpack(req)
        if (sres.conflict) {
          const fileLabel = sres.outPath.split(/[\\/]/).pop() ?? sres.outPath
          const ok = await confirmDialog(t('export.conflictTitle'), t('export.conflictMsg', { files: fileLabel }), {
            confirmLabel: t('export.conflictDelete'),
            cancelLabel: t('export.cancelBtn'),
            danger: true
          })
          if (ok) {
            const sres2 = await App.ExportShaurmpack({ ...req, force: true })
            doneFiles.push(sres2.outPath)
          } else if (doneFiles.length === 0) {
            exporting = false
            return
          }
        } else {
          doneFiles.push(sres.outPath)
        }
      }

      const files = doneFiles.map(f => f.split(/[\\/]/).pop() ?? f).join(', ')
      await forge?.finish()
      toast(t('export.done', { files }), 'success')
      onClose()
    } catch (e: any) {
      toast(t('export.error', { message: e }), 'error')
    } finally {
      exporting = false
      progressUnsub?.()
      progressUnsub = null
    }
  }

  function subscribeProgress() {
    progressUnsub?.()
    progressUnsub = on('export:progress', (p: ExportProgress) => {
      if (p.packId !== packId) return
      progress = p
      if (forge) forge.push(p)
      else forgeBuffer.push(p)
    })
  }

  function forgeReady() {
    const buf = forgeBuffer
    forgeBuffer = []
    for (const p of buf) forge?.push(p)
  }

  async function browseDir() {
    const dir = await App.BrowseFolder()
    if (dir) outDir = dir
  }
</script>

{#if rulesOpen}
  <ExportRulesModal {packId} onclose={() => (rulesOpen = false)} onsaved={(n) => (rulesCount = n)} />
{/if}

{#if exporting}
  <ExportForge bind:this={forge} {packId} {packName} rounds={forgeRounds} onready={forgeReady} />
{:else}
  <UiModal
    open={true}
    width="min(860px, 94vw)"
    title={t('export.title')}
    subtitle={t('export.subtitle')}
    icon="ti-package-export"
    color="var(--orange)"
    onclose={onClose}
  >
        {@render picker?.()}
        <div class="ep-grid">
          <div class="ep-tree-col">
            <div class="ep-tree-head">
              <span class="ep-label">{t('export.files')}</span>
              <span class="ep-tree-actions">
                <button class="btn btn-ghost btn-xs" onclick={selectAll} disabled={loadingCandidates}><i class="ti ti-select-all"></i> {t('export.selectAll')}</button>
                <button class="btn btn-ghost btn-xs" onclick={clearAll} disabled={loadingCandidates}><i class="ti ti-square-x"></i> {t('export.clearAll')}</button>
              </span>
            </div>
            
            {#if loadingCandidates}
              <div class="ep-empty"><i class="ti ti-loader" style="animation:spin 1s linear infinite"></i></div>
            {:else if tree.length === 0}
              <EmptyState icon="ti-package-off" compact />
            {:else}
              <div class="ep-tree">
                {#each tree as node (node.path)}
                  <ExportTreeNode {node} onToggle={toggleNode} onExpand={loadFolder} />
                {/each}
              </div>
            {/if}
            <div class="ep-selected-count" class:ep-selected-none={!hasSelection}>
              <i class="ti {hasSelection ? 'ti-files' : 'ti-alert-triangle'}"></i>
              {#if selectedFiles > 0}
                {t('export.selected', { n: hasUncountedFiles ? `${selectedFiles}+` : selectedFiles })}
              {:else}
                {t(hasUncountedFiles ? 'export.selectedFolders' : 'export.selectedNone')}
              {/if}
              {#if selectedBytes > 0 && !hasUncountedFiles}<span class="ep-selected-size">{formatBytes(selectedBytes)}</span>{/if}
            </div>
          </div>

          <div class="ep-settings-col">
            <label class="ep-field">
              <span>{t('export.name')}</span>
              <input type="text" bind:value={name} placeholder={packName} />
            </label>

            <label class="ep-field">
              <span>{t('export.version')} <small>({t('export.versionHint')})</small></span>
              <input type="text" bind:value={version} placeholder="1.0.0" />
            </label>

            <label class="ep-field">
              <span>{t('export.summary')}</span>
              <textarea bind:value={summary} rows={2}></textarea>
            </label>

            <div class="ep-field">
              <span>{t('export.format')}</span>
              <div class="ep-formats">
                {#each [
                  { id: 'mrpack', img: modrinthIcon, label: t('export.mrpack') },
                  { id: 'curseforge', img: curseforgeIcon, label: t('export.curseforge') },
                  { id: 'shaurmpack', img: shaurmaIcon, label: t('export.shaurmpack') }
                ] as f (f.id)}
                  <label class="ep-format" class:on={formats.includes(f.id)}>
                    <input type="checkbox" class="ep-format-input" checked={formats.includes(f.id)} onchange={(e) => toggleFormat(f.id, (e.currentTarget as HTMLInputElement).checked)} />
                    <img class="ep-format-ico" src={f.img} alt="" draggable="false" />
                    <span class="ep-format-name">{f.label}</span>
                    <span class="ep-format-tick" aria-hidden="true"><i class="ti ti-check"></i></span>
                  </label>
                {/each}
              </div>
            </div>

            <div class="ep-field">
              <span>{t('rules.forFriends')}</span>
              <button class="btn btn-ghost btn-sm" style="align-self:flex-start" onclick={() => (rulesOpen = true)}>
                <i class="ti ti-adjustments"></i> {t('rules.forFriendsBtn')}
                {#if rulesCount > 0}<span class="badge">{rulesCount}</span>{/if}
              </button>
            </div>

            <label class="ep-field">
              <span>{t('export.outDir')}</span>
              <div class="ep-outdir">
                <input type="text" bind:value={outDir} placeholder="C:\…" />
                <button class="btn btn-ghost btn-sm" onclick={browseDir}><i class="ti ti-folder-open"></i> {t('export.browse')}</button>
              </div>
            </label>
          </div>
        </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => onClose()}>{t('export.cancelBtn')}</button>
      <button class="btn btn-primary" onclick={() => startExport(false)} disabled={!canExport}>
        <i class="ti ti-package-export"></i> {t('export.exportBtn')}
      </button>
    {/snippet}
  </UiModal>
{/if}
