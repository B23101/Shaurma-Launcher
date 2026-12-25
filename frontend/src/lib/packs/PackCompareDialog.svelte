<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  import UiModal from '../ui/UiModal.svelte'
  import PackPicker, { type PackPickerItem, type PackRow, type PackFolderRow } from './PackPicker.svelte'
  import PackCompareChip from './PackCompareChip.svelte'
  import { t } from '../i18n.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import modrinthIcon from '../../assets/images/Modrinth_icon.png'
  import curseforgeIcon from '../../assets/images/curseforge_icon.png'
  import type { ModComparePack, ModCompareReport, ModCompareRow, ModCompareSide, CompareInstallRequest } from '../types'
  import EmptyState from '../ui/EmptyState.svelte'
  import SearchField from '../ui/SearchField.svelte'

  let {
    packId,
    packName = '',
    mcVersion = '',
    loader = '',
    iconUrl = '',
    icon = '',
    color = '',
    packPicker = null as null | {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    },
    onClose = () => {},
  }: {
    packId: string
    packName?: string
    mcVersion?: string
    loader?: string
    iconUrl?: string
    icon?: string
    color?: string
    packPicker?: null | {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    }
    onClose?: () => void
  } = $props()

  // svelte-ignore state_referenced_locally
  let leftPackId = $state(packId)
  let rightPackId = $state('')
  let pickerSide = $state<'left' | 'right'>('right')
  let pickerOpen = $state(false)
  let pickerFilter = $state('')

  function packFromRow(id: string): ModComparePack | null {
    if (!id || !packPicker) return null
    const r = packPicker.rowById.get(id)
    if (!r) return null
    return { packId: id, name: r.name, mcVersion: r.mcVersion ?? '', loader: r.loader ?? '', iconUrl: r.iconUrl, icon: r.icon, color: r.color }
  }

  const leftPack = $derived<ModComparePack | null>(
    leftPackId === packId
      ? { packId, name: packName, mcVersion, loader, iconUrl, icon, color }
      : packFromRow(leftPackId)
  )

  const rightPack = $derived.by((): ModComparePack | null => packFromRow(rightPackId))

  const pickerAllowedIds = $derived.by((): Set<string> | null => {
    if (!packPicker) return null
    const excludeId = pickerSide === 'left' ? rightPackId : leftPackId
    const ids = new Set<string>()
    for (const [id] of packPicker.rowById) if (id !== excludeId) ids.add(id)
    return ids
  })

  function openPicker(side: 'left' | 'right') {
    pickerSide = side
    pickerOpen = true
  }

  let loading = $state(false);
  let report = $state<ModCompareReport | null>(null)
  let err = $state('')
  let installingKeys = $state<Set<string>>(new Set())

  let compareSeq = 0

  async function runCompare() {
    if (!leftPackId || !rightPackId || leftPackId === rightPackId) return
    const seq = ++compareSeq
    loading = true
    err = ''
    report = null
    try {
      const next = await App.CompareModPacks(leftPackId, rightPackId)
      if (seq === compareSeq) report = next
    } catch (e: any) {
      if (seq === compareSeq) err = String(e)
    } finally {
      if (seq === compareSeq) loading = false
    }
  }

  // Оновлення після встановлення: список не знищується, а рядки лишаються на своїх місцях
  // (бекенд сортує за статусом, тож встановлений мод інакше «тікав» би в кінець).
  async function refreshCompare() {
    const seq = ++compareSeq
    const next = await App.CompareModPacks(leftPackId, rightPackId)
    if (seq !== compareSeq) return
    const pos = new Map((report?.rows ?? []).map((r, i) => [r.key, i]))
    next.rows.sort((a, b) => (pos.get(a.key) ?? pos.size) - (pos.get(b.key) ?? pos.size))
    report = next
  }

  function pickSide(id: string) {
    const otherId = pickerSide === 'left' ? rightPackId : leftPackId
    if (id === otherId) {
      toast(t('mods.compareSamePack'), 'error')
      return
    }
    if (pickerSide === 'left') leftPackId = id
    else rightPackId = id
    pickerOpen = false
    pickerFilter = ''
    report = null
    err = ''
    runCompare()
  }

  function sideKey(row: ModCompareRow, which: 'left' | 'right'): string {
    return row.key + ':' + which
  }

  function targetPackFor(which: 'left' | 'right'): string {
    return which === 'left' ? leftPackId : rightPackId
  }

  async function installSide(row: ModCompareRow, which: 'left' | 'right') {
    const side: ModCompareSide = which === 'left' ? row.left : row.right
    if (!side.canInstall && !side.localCopy) return
    const key = sideKey(row, which)
    if (installingKeys.has(key)) return
    installingKeys = new Set(installingKeys).add(key)
    try {
      const req: CompareInstallRequest = {
        targetPackId: targetPackFor(which),
        side,
        sourceName: row.name,
        replace: side.status === 'outdated',
      }
      await App.InstallCompareMod(req)
      toast(t('mods.compareInstallDone', { name: row.name }), 'success')
      await refreshCompare()
    } catch (e: any) {
      toast(t('mods.compareInstallFailed', { name: row.name }) + ': ' + String(e), 'error')
    } finally {
      const next = new Set(installingKeys)
      next.delete(key)
      installingKeys = next
    }
  }

  function sourceIconFor(side: ModCompareSide) {
    if (side.localCopy) return null
    if (side.source === 'modrinth') return modrinthIcon
    if (side.source === 'curseforge') return curseforgeIcon
    return null
  }

  function actionLabel(side: ModCompareSide): string {
    return side.status === 'outdated' ? t('mods.compareUpdateBtn') : t('mods.compareInstallBtn')
  }

</script>

<UiModal
  open={true}
  size="xl"
  title={t('mods.compareTitle')}
  subtitle={leftPack && rightPack ? t('mods.compareSubtitle', { left: leftPack.name, right: rightPack.name }) : ''}
  icon="ti-git-compare"
  color="var(--violet-l)"
  bodyClass="no-scroll"
  onclose={onClose}
>
  <div class="pcd-body">
    <div class="pcd-heads">
      <PackCompareChip
        pack={leftPack}
        label={t('mods.compareLeft')}
        clickable={true}
        onclick={() => openPicker('left')}
      />
      <div class="pcd-vs"><i class="ti ti-git-compare"></i></div>
      <PackCompareChip
        pack={rightPack}
        label={t('mods.compareRight')}
        clickable={true}
        onclick={() => openPicker('right')}
      />
    </div>

    {#if report?.sameLoaderVersion}
      <div class="pcd-banner">
        <i class="ti ti-bolt"></i> {t('mods.compareSameLoaderVersion')}
      </div>
    {/if}

    {#if !leftPackId || !rightPackId}
      <EmptyState icon="ti-git-compare" title={t('mods.comparePickPack')} />
    {:else if loading}
      <div class="pcd-loading">
        <i class="ti ti-loader spin"></i>
        <div>{t('mods.compareLoading')}</div>
      </div>
    {:else if err}
      <EmptyState icon="ti-alert-triangle" color="var(--red)" title={t('error.withMessage', { message: err })} />
    {:else if report}
      {#if report.rows.length === 0}
        <EmptyState icon="ti-mood-empty" title={t('mods.compareEmpty')} />
      {:else}
        <div class="pcd-summary">
          <span class="pcd-sum same"><i class="ti ti-circle-check"></i>{t('mods.compareSummaryBothSame', { n: report.bothSame })}</span>
          <span class="pcd-sum diff"><i class="ti ti-refresh"></i>{t('mods.compareSummaryDiff', { n: report.diff })}</span>
          <span class="pcd-sum onlyleft"><i class="ti ti-arrow-left"></i>{t('mods.compareSummaryOnlyLeft', { n: report.onlyLeft })}</span>
          <span class="pcd-sum onlyright"><i class="ti ti-arrow-right"></i>{t('mods.compareSummaryOnlyRight', { n: report.onlyRight })}</span>
        </div>

        <div class="pcd-col-heads">
          <div class="pcd-col-head"><i class="ti ti-arrow-left"></i>{leftPack?.name ?? ''}</div>
          <div class="pcd-col-head"><i class="ti ti-arrow-right"></i>{rightPack?.name ?? ''}</div>
        </div>
        <!-- Один спільний скрол: рядки обох збірок завжди навпроти, без синхронізації з JS. -->
        <div class="pcd-list">
          {#each report.rows as row (row.key)}
            {@render sideWidget(row, 'left', row.left)}
            {@render sideWidget(row, 'right', row.right)}
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</UiModal>

{#snippet sideWidget(row: ModCompareRow, which: 'left' | 'right', side: ModCompareSide)}
  {@const busy = installingKeys.has(sideKey(row, which))}
  <div class="pcd-mcard" class:same={row.sameVersion} class:missing={side.status === 'missing'}>
    <div class="pcd-status-row">
      {#if side.status === 'present'}
        <span class="pcd-badge present"><i class="ti ti-check"></i>{side.version || t('mods.compareStatusPresent')}</span>
      {:else if side.status === 'outdated'}
        <span class="pcd-badge outdated"><i class="ti ti-refresh"></i>{side.version}</span>
        <i class="ti ti-arrow-right pcd-arrow"></i>
        <span class="pcd-badge target"><i class="ti ti-tag"></i>{side.resolvedVersion}</span>
      {:else if side.canInstall}
        <span class="pcd-badge missing"><i class="ti ti-minus"></i>{t('mods.compareStatusMissing')}</span>
      {:else if side.compatNote === 'noCompatVersion'}
        <span class="pcd-badge warn" use:launcherTip={t('mods.compareNoCompatVersion')}><i class="ti ti-alert-triangle"></i>{t('mods.compareNoCompatVersion')}</span>
      {:else}
        <span class="pcd-badge dim" use:launcherTip={t('mods.compareNotFound')}><i class="ti ti-circle-x"></i>{t('mods.compareStatusMissing')}</span>
      {/if}
      {#if side.localCopy}<span class="pcd-tag local">{t('mods.compareLocalCopy')}</span>{/if}
    </div>

    <div class="pcd-mod-row">
      <div class="pcd-mod-ic">
        {#if row.iconUrl}<img src={row.iconUrl} alt="" loading="lazy" decoding="async" onerror={(e) => ((e.currentTarget as HTMLElement).style.display = 'none')} />
        {:else}<i class="ti ti-puzzle"></i>{/if}
      </div>
      <div class="pcd-mod-name">
        <div class="pcd-name">{row.name}</div>
        {#if row.author}<div class="pcd-author">{row.author}</div>{/if}
      </div>

      {#if side.status === 'outdated' || (side.status === 'missing' && side.canInstall)}
        <button
          type="button"
          class="pcd-action-btn"
          class:update={side.status === 'outdated'}
          disabled={busy}
          use:launcherTip={actionLabel(side)}
          aria-label={actionLabel(side)}
          onclick={() => installSide(row, which)}
        >
          {#if busy}
            <i class="ti ti-loader spin"></i>
          {:else if side.status === 'outdated'}
            <i class="ti ti-refresh"></i>
          {:else}
            <i class="ti ti-download"></i>
          {/if}
        </button>
        {#if !busy && side.status !== 'outdated' && sourceIconFor(side)}
          <img class="pcd-src-badge" src={sourceIconFor(side)} alt="" use:launcherTip={side.source === 'modrinth' ? 'Modrinth' : 'CurseForge'} />
        {/if}
      {/if}
    </div>
  </div>
{/snippet}

{#if pickerOpen}
  <UiModal
    open={true}
    title={t('mods.comparePickPack')}
    icon="ti-target-arrow"
    color="var(--violet-l)"
    width="480px"
    onclose={() => { pickerOpen = false; pickerFilter = '' }}
  >
    {#if packPicker && packPicker.items.length > 4}
      <SearchField variant="strip" placeholder={t('browser.searchPack')} bind:value={pickerFilter} />
    {/if}
    {#if packPicker && packPicker.items.length > 0}
      <PackPicker
        items={packPicker.items}
        rowById={packPicker.rowById}
        folderById={packPicker.folderById}
        query={pickerFilter}
        allowedIds={pickerAllowedIds}
        selected={pickerSide === 'left' ? leftPackId : rightPackId}
        onselect={pickSide}
        subtitle={(r) => `${r.loader ?? ''} · ${r.mcVersion ?? ''}`}
        class="pcd-pp"
      />
    {:else}
      <div class="cb-empty sm"><i class="ti ti-search-off"></i><div>{t('browser.noPackMatch')}</div></div>
    {/if}
  </UiModal>
{/if}

<style>
  .pcd-body { display: flex; flex-direction: column; gap: 14px; min-width: 620px; min-height: 0; padding: 16px 20px; }
  .pcd-body > :not(.pcd-list) { flex-shrink: 0; }

  .pcd-heads { display: flex; align-items: flex-end; gap: 12px; }
  .pcd-vs {
    color: var(--text-dim); font-size: 16px; flex-shrink: 0;
    height: 32px; display: flex; align-items: center; justify-content: center;
  }

  .pcd-banner {
    display: flex; align-items: center; gap: 8px;
    padding: 8px 12px; border-radius: var(--r-sm);
    background: rgba(99,102,241,.1); color: var(--violet-l);
    font-size: 11.5px; font-weight: 600;
  }

  .pcd-loading {
    display: flex; flex-direction: column; align-items: center; gap: 12px;
    padding: 42px 0; color: var(--text-mute); font-size: 13px; text-align: center;
  }
  .pcd-loading i { font-size: 32px; color: var(--violet-l); }

  .pcd-summary { display: flex; gap: 8px; flex-wrap: wrap; }
  .pcd-sum { display: inline-flex; align-items: center; gap: 5px; font-size: 11.5px; font-weight: 700; padding: 4px 10px; border-radius: 999px; }
  .pcd-sum i { font-size: 13px; }
  .pcd-sum.same { background: rgba(16,185,129,.12); color: var(--green); }
  .pcd-sum.diff { background: rgba(255,138,0,.12); color: var(--orange); }
  .pcd-sum.onlyleft, .pcd-sum.onlyright { background: rgba(99,102,241,.12); color: var(--violet-l); }

  .pcd-col-heads, .pcd-list { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); column-gap: 12px; }
  .pcd-col-heads { margin-bottom: -6px; }
  .pcd-col-head {
    display: flex; align-items: center; gap: 6px;
    font-size: 11px; font-weight: 700; color: var(--text-mute); text-transform: uppercase; letter-spacing: .4px;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .pcd-col-head i { font-size: 12px; color: var(--text-dim); flex-shrink: 0; }
  .pcd-list {
    row-gap: 6px; min-height: 120px; overflow-y: auto; overscroll-behavior: contain; align-content: start;
  }

  .pcd-mcard {
    display: flex; flex-direction: column; gap: 6px;
    padding: 9px 10px; background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-sm);
    box-sizing: border-box; transition: border-color .15s, background .15s;
  }
  .pcd-mcard.same { opacity: .75; }
  .pcd-mcard.missing {
    background: color-mix(in srgb, var(--red) 5%, var(--bg-input));
    border: 1px solid color-mix(in srgb, var(--red) 45%, var(--border));
  }

  .pcd-status-row { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; min-height: 18px; }

  .pcd-mod-row { display: flex; align-items: center; gap: 10px; }

  .pcd-mod-ic {
    width: 34px; height: 34px; min-width: 34px; border-radius: 9px;
    background: var(--bg-panel); border: 1px solid var(--border);
    display: flex; align-items: center; justify-content: center; font-size: 15px; color: var(--violet-l);
    overflow: hidden;
  }
  .pcd-mod-ic img { width: 100%; height: 100%; object-fit: cover; border-radius: 8px; }

  .pcd-mod-name { min-width: 0; flex: 1 1 90px; }
  .pcd-name { font-size: 12.5px; font-weight: 700; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pcd-author { font-size: var(--fs-min); color: var(--text-mute); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

  .pcd-badge { display: inline-flex; align-items: center; gap: 4px; font-size: var(--fs-min); font-weight: 700; padding: 2px 8px; border-radius: 999px; white-space: nowrap; }
  .pcd-badge.present { background: rgba(16,185,129,.12); color: var(--green); }
  .pcd-badge.outdated { background: rgba(255,138,0,.12); color: var(--orange); }
  .pcd-badge.target { background: rgba(157,124,255,.14); color: var(--violet-l); }
  .pcd-badge.missing { background: color-mix(in srgb, var(--red) 14%, transparent); color: var(--red); }
  .pcd-badge.warn { background: rgba(245,158,11,.12); color: var(--yellow); }
  .pcd-badge.dim { background: color-mix(in srgb, var(--red) 10%, transparent); color: var(--red); opacity: .85; }
  .pcd-arrow { font-size: 11px; color: var(--text-dim); }

  .pcd-tag.local { font-size: var(--fs-min); font-weight: 700; padding: 1px 6px; border-radius: 4px; background: rgba(148,163,184,.15); color: var(--muted, #94a3b8); }

  .pcd-action-btn {
    width: 32px; height: 32px; min-width: 32px; border-radius: 50%;
    display: flex; align-items: center; justify-content: center; flex-shrink: 0;
    border: 1px solid var(--border); background: var(--bg-input-hi); color: var(--text);
    cursor: pointer; font-size: 14px; transition: background .15s, border-color .15s, transform .15s;
  }
  .pcd-action-btn:hover:not(:disabled) { background: var(--violet); border-color: var(--violet); color: #fff; transform: scale(1.06); }
  .pcd-action-btn:active:not(:disabled) { transform: scale(.94); }
  .pcd-action-btn:disabled { opacity: .6; cursor: default; }
  .pcd-action-btn.update:hover:not(:disabled) { background: var(--orange); border-color: var(--orange); }

  .pcd-src-badge {
    width: 15px; height: 15px; border-radius: 4px; object-fit: cover; flex-shrink: 0;
    opacity: .8;
  }

  :global(.pcd-pp) { max-height: 360px; overflow-y: auto; }
</style>