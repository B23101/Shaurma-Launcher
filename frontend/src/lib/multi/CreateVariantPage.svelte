<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import './multi.css'
  import '../settings/settings.css'
  import { onMount } from 'svelte'
  import SCard from '../settings/SCard.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import AppearanceEditor from '../packs/AppearanceEditor.svelte'
  import GameVersionCard from '../packs/GameVersionCard.svelte'
  import JavaPicker from '../packs/JavaPicker.svelte'
  import MigrationPanel from '../packs/MigrationPanel.svelte'
  import RamCard from '../packs/RamCard.svelte'
  import { ModMigrationFlow } from '../packs/modMigrationFlow.svelte'
  import { packAsset } from '../packs/packAssets.svelte'
  import RulesEditor from './RulesEditor.svelte'
  import RulesExtra from './RulesExtra.svelte'
  import VariantTree from './VariantTree.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { formatBytes } from '../ui/format'
  import { toast } from '../ui/toast.svelte'
  import { whenCreated } from './variantJobs'
  import { errText, variantLabel } from './variantSel'
  import { CATEGORIES, defaultRules, takenOf } from './variantFiles'
  import type { CustomLoader, CustomPack, InheritRules, MultiView, Settings, VariantPreview } from '../types'

  let { base, settings, baseIcon = () => '', onCancel, onCreated }:
    { base: string; settings: Settings; baseIcon?: (id: string, kind: 'icon' | 'background') => string; onCancel: () => void; onCreated: (id: string) => void } = $props()

  let view = $state<MultiView | null>(null)
  let label = $state('')
  // svelte-ignore state_referenced_locally
  let parent = $state(base)
  let empty = $state(false)
  let loader = $state<CustomLoader>('vanilla')
  let mcVersion = $state('')
  let loaderVersion = $state('')
  let preview = $state<VariantPreview | null>(null)
  let worlds = $state<string[]>([])
  let copyExport = $state(true)
  let busy = $state(false)
  let error = $state('')
  let nameEl = $state<HTMLInputElement | null>(null)
  let rules = $state<InheritRules>(defaultRules())

  // Решта — ті самі поля, що й у нової збірки; спершу як в основи.
  let pack = $state<CustomPack | null>(null)
  let description = $state('')
  let color = $state('')
  let iconName = $state('')
  let iconSrcPath = $state('')
  let backgroundSrcPath = $state('')
  let backgroundRemove = $state(false)
  let useCustomRam = $state(false)
  let ramMinValue = $state(2048)
  let ramMaxValue = $state(4096)
  let javaProvider = $state('')
  let useSeparateJava = $state(false)
  let javaPath = $state('')
  let launchBefore = ''
  const launchNow = () => JSON.stringify([useCustomRam, ramMinValue, ramMaxValue])
  const javaNow = () => JSON.stringify([javaProvider, useSeparateJava, javaPath])
  let javaBefore = ''

  const iconPreviewUrl = $derived(iconSrcPath ? packAsset('local-file://' + iconSrcPath) : iconName ? '' : baseIcon(parent, 'icon'))
  const backgroundPreviewUrl = $derived(backgroundSrcPath ? packAsset('local-file://' + backgroundSrcPath) : backgroundRemove ? '' : baseIcon(parent, 'background'))

  async function browse(done: (path: string) => void) {
    try { const p = await App.BrowseImageFile(); if (p) done(p) } catch (e) { error = errText(e) }
  }

  // Моди основи не запустяться на іншій версії — їх можна підібрати наново.
  const migration = new ModMigrationFlow({ target: () => '', mcVersion: () => mcVersion, loader: () => loader })
  let migrationExpanded = $state(false)

  const source = $derived(view?.variants.find((v) => v.id === parent) ?? null)
  const otherLoader = $derived(!!source && !!mcVersion && (loader !== source.loader || mcVersion !== source.mcVersion))
  const needsVersion = $derived(!mcVersion || (loader !== 'vanilla' && !loaderVersion))
  const taken = $derived(preview && !empty
    ? CATEGORIES.filter((c) => !(otherLoader && (c === 'mods' || c === 'config'))).map((c) => ({ c, ...takenOf(rules, preview!, c) }))
    : [])
  const disk = $derived(taken.reduce((sum, x) => sum + x.disk, 0))
  // Без жодного «разом» зв'язку з основою не лишається — на дереві це пунктирна лінія.
  const once = $derived(!Object.values(rules.categories).some((r) => r.mode === 'sync')
    && !rules.paths?.some((p) => p.mode === 'sync') && !rules.mods?.some((m) => m.mode === 'sync')
    && !Object.values(rules.launch).some(Boolean))
  const duplicate = $derived(!!view?.variants.some((v) => variantLabel(v).toLowerCase() === label.trim().toLowerCase()))
  const ready = $derived(!busy && !!pack && !!label.trim() && !duplicate && (empty || !!preview) && !needsVersion)

  onMount(() => {
    App.GetMultiBuild(base).then((v) => (view = v)).catch((e) => (error = errText(e)))
    nameEl?.focus()
    void migration.loadPacks('')
    const offMigration = migration.listen()
    return offMigration
  })

  let loadSeq = 0
  $effect(() => {
    const id = parent
    const seq = ++loadSeq
    preview = null
    App.PreviewVariant(id)
      .then((p) => { if (seq === loadSeq) { worlds = []; rules = defaultRules(); preview = p; error = '' } })
      .catch((e) => { if (seq === loadSeq) error = errText(e) })
    Promise.all([App.GetCustomPack(id), App.GetInstanceConfig(id)])
      .then(([p, cfg]) => {
        if (seq !== loadSeq) return
        pack = p
        loader = p.loader as CustomLoader
        mcVersion = p.mcVersion
        loaderVersion = p.loaderVersion ?? ''
        color = p.color || '#7b4dff'
        iconName = p.iconPath ? '' : p.icon || 'ti-puzzle'
        iconSrcPath = backgroundSrcPath = ''
        backgroundRemove = false
        useCustomRam = !!p.useCustomRam
        ramMinValue = p.minRamMb || 2048
        ramMaxValue = p.maxRamMb || 4096
        useSeparateJava = !!p.useSeparateJava
        javaPath = p.javaPath ?? ''
        javaProvider = cfg?.javaProviderOverride ?? ''
        launchBefore = launchNow()
        javaBefore = javaNow()
        migration.source = id
      })
      .catch((e) => { if (seq === loadSeq) error = errText(e) })
  })

  async function create() {
    if (!ready) return
    busy = true
    error = ''
    const send = $state.snapshot(rules) as InheritRules
    // Своє значення, вибране тут, головніше за успадковане.
    if (launchNow() !== launchBefore) send.launch.ram = false
    if (javaNow() !== javaBefore) send.launch.java = false
    try {
      const id = await App.CreateVariant({
        parent, label: label.trim(), empty, loader, mcVersion, loaderVersion: loader === 'vanilla' ? '' : loaderVersion,
        rules: empty ? undefined : send,
        worlds: empty ? [] : worlds, copyExport: !empty && copyExport,
        form: {
          name: '', description, iconSrcPath, backgroundSrcPath, backgroundRemove, icon: iconName, iconChanged: !!iconSrcPath || !!iconName,
          color, mcVersion, loader, loaderVersion,
          useCustomRam, minRamMb: useCustomRam ? ramMinValue : 0, maxRamMb: useCustomRam ? ramMaxValue : 0,
          useSeparateJava, javaPath, javaProvider,
        },
      })
      if (migration.report && migration.selectedItems.length > 0) {
        const items = $state.snapshot(migration.selectedItems) as typeof migration.selectedItems
        whenCreated(id, () => void App.StartModMigration(id, items).catch((e) => toast(errText(e), 'error', 6000)))
      }
      onCreated(id)
    } catch (e) {
      error = errText(e)
      busy = false
    }
  }
</script>

<div class="create-page" style="--pc:{color || 'var(--orange)'}">
  <div class="create-form">
    <div class="create-grid mv-create">
      <div class="mv-create-main" inert={busy}>
        <SCard icon="ti-versions" title={t('multi.newFor', { name: view?.name ?? '…' })} desc={t('multi.about')}>
          <div class="st-row">
            <div class="st-row-text">
              <div class="st-row-name">{t('multi.name')}</div>
              {#if duplicate}<div class="st-row-hint mv-warn">{t('multi.nameTaken')}</div>{/if}
            </div>
            <div class="st-row-ctl">
              <input class="st-input mv-name-input" bind:this={nameEl} bind:value={label} maxlength="40" aria-label={t('multi.name')}
                     placeholder={t('multi.namePlaceholder')} onkeydown={(e) => e.key === 'Enter' && create()} />
            </div>
          </div>
          <div class="st-row">
            <div class="st-row-text"><div class="st-row-name">{t('multi.base')}</div></div>
            <div class="st-row-ctl">
              <StSelect ariaLabel={t('multi.base')} minWidth="230px" value={empty ? '' : parent}
                        options={[...(view?.variants ?? []).map((v) => ({ value: v.id, label: variantLabel(v) })), { value: '', label: t('multi.baseEmpty') }]}
                        onchange={(v) => { empty = !v; if (v) parent = v }} />
            </div>
          </div>
          <div class="st-row stack">
            <div class="st-row-text"><div class="st-row-name">{t('createPack.description')}</div></div>
            <input class="st-input" style="width:100%" bind:value={description} aria-label={t('createPack.description')} placeholder={t('createPack.descriptionPlaceholder')} />
          </div>
        </SCard>

        {#if pack}<GameVersionCard bind:mcVersion bind:loader bind:loaderVersion />{/if}
        {#if otherLoader && loader !== 'vanilla' && !empty}
          <MigrationPanel flow={migration} bind:expanded={migrationExpanded} submitting={busy} migratingAfter={false} />
        {/if}

        {#if !empty && preview}
          <section class="st-card">
            <header class="st-card-head">
              <span class="st-card-ic orange"><i class="ti ti-package-import"></i></span>
              <div class="st-card-tx"><h3>{t('multi.takeFrom', { name: source ? variantLabel(source) : '' })}</h3><p>{t('multi.syncHint')}</p></div>
            </header>
            <div class="st-card-body">
              <RulesEditor bind:rules {preview} {otherLoader} />
              <RulesExtra bind:rules />
              {#if preview.worlds.length}
                <div class="st-row stack">
                  <div class="st-row-text"><div class="st-row-name">{t('multi.copyWorlds')}</div></div>
                  <div class="mv-checks flat">
                    {#each preview.worlds as w (w)}
                      <label><input type="checkbox" value={w} bind:group={worlds} />{w}</label>
                    {/each}
                  </div>
                </div>
              {/if}
              <div class="st-row">
                <div class="st-row-text"><div class="st-row-name">{t('multi.copyExport')}</div></div>
                <div class="st-row-ctl"><button type="button" class="st-switch" class:on={copyExport} role="switch" aria-checked={copyExport} aria-label={t('multi.copyExport')} onclick={() => (copyExport = !copyExport)}></button></div>
              </div>
            </div>
          </section>
        {:else if !empty && !error}
          <SkeletonRows count={5} height={56} icon={28} label={t('multi.loading')} />
        {/if}

        {#if pack}
          <RamCard bind:useCustomRam bind:ramMinValue bind:ramMaxValue globalMb={settings.maxRAM} />
          <div class="card">
            <div class="card-head">
              <div class="ci"><i class="ti ti-coffee"></i></div>
              <div class="ctw"><div class="ct">{t('createPack.section.java')}</div></div>
            </div>
            <div class="row col">
              <div class="rl-name">{t('java.provider')}</div>
              <JavaPicker provider={useSeparateJava ? 'custom' : javaProvider} path={javaPath} {mcVersion}
                onchange={(p, path) => {
                  if (p === 'custom') { useSeparateJava = true; javaPath = path }
                  else { useSeparateJava = false; javaProvider = p }
                }} />
            </div>
          </div>
          <AppearanceEditor title={t('createPack.section.visual')} {iconPreviewUrl} {iconName} {color} {backgroundPreviewUrl}
            onBrowseIcon={() => browse((p) => { iconSrcPath = p; iconName = '' })}
            onSelectPreset={(n) => { iconName = n; iconSrcPath = '' }}
            onColorChange={(c) => (color = c)}
            onBrowseBackground={() => browse((p) => { backgroundSrcPath = p; backgroundRemove = false })}
            onRemoveBackground={() => { backgroundSrcPath = ''; backgroundRemove = true }} />
        {/if}

        {#if error}<div class="mv-issue" role="alert"><span>{error}</span></div>{/if}
      </div>

      <div class="preview-col">
        {#if view}
          <VariantTree {view} draft={{ label: label.trim(), parent: empty ? '' : parent, once, loader, mcVersion }} />
        {/if}
        {#if !empty && preview}
          <ul class="mv-sum">
            {#each taken as x (x.c)}
              <li class:none={!x.files}><span>{t(`multi.cat.${x.c}`)}</span><b>{x.files ? t('multi.nFiles', { n: x.files }) : t('multi.mode.off')}</b></li>
            {/each}
            <li><span>{t('multi.onDisk')}</span><b>{formatBytes(disk)}</b></li>
          </ul>
          {#if !preview.sharedStorage}<p class="mv-note">{t('multi.noSharedStorage')}</p>{/if}
        {/if}
      </div>
    </div>
  </div>

  <div class="create-footer">
    <button class="btn btn-ghost" onclick={onCancel} disabled={busy}><i class="ti ti-x"></i> {t('cancel')}</button>
    <button class="btn btn-primary" onclick={create} disabled={!ready}>
      <i class="ti {busy ? 'ti-loader spin' : 'ti-check'}"></i> {t('multi.create')}
    </button>
  </div>
</div>
