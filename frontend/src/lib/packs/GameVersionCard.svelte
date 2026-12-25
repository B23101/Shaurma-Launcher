<script lang="ts">
  // Вибір версії гри та лоадера — однаковий для нової збірки й нового варіанта.
  import { t } from '../i18n.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { sortVersionsDesc } from './flexver'
  import VersionPickerModal from './VersionPickerModal.svelte'
  import type { CustomLoader, MCVersionEntry, LoaderVersionEntry } from '../types'
  import vanillaIcon from '../../assets/images/vanilla_icon.png'
  import fabricIcon from '../../assets/images/fabric_icon.png'
  import forgeIcon from '../../assets/images/forge_icon.png'
  import neoforgeIcon from '../../assets/images/neoforge_icon.png'
  import quiltIcon from '../../assets/images/quilt_icon.png'

  let { mcVersion = $bindable(''), loader = $bindable('vanilla'), loaderVersion = $bindable(''), step = 0 }:
    { mcVersion?: string; loader?: CustomLoader; loaderVersion?: string; step?: number } = $props()

  let showSnapshots = $state(false)
  let showOld = $state(false)

  let mcVersions = $state<MCVersionEntry[]>([])
  let loaderVersions = $state<LoaderVersionEntry[]>([])
  let mcVersionsLoading = $state(true)
  let loaderVersionsLoading = $state(false)

  let availableLoaders = $state<CustomLoader[]>(['vanilla', 'fabric', 'forge', 'neoforge', 'quilt'])
  let availabilityChecked = $state(false)

  const filteredMCVersions = $derived(
    mcVersions.filter(v => {
      if (v.type === 'release') return true
      if (v.type === 'snapshot') return showSnapshots
      return showOld
    })
  )

  const loaders: { id: CustomLoader; icon: string; color: string }[] = [
    { id: 'vanilla', icon: vanillaIcon, color: '#8b8b8b' },
    { id: 'fabric', icon: fabricIcon, color: '#ff8a00' },
    { id: 'forge', icon: forgeIcon, color: '#d08b5b' },
    { id: 'neoforge', icon: neoforgeIcon, color: '#ff6b35' },
    { id: 'quilt', icon: quiltIcon, color: '#9d7cff' },
  ]

  async function loadMCVersions() {
    mcVersionsLoading = true
    try {
      mcVersions = (await App.GetCustomPackMCVersions()) ?? []
      if (!mcVersion) {
        try { mcVersion = await App.GetCustomPackDefaultMCVersion() }
        catch { mcVersion = mcVersions.find(v => v.type === 'release')?.id ?? '' }
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      mcVersionsLoading = false
    }
  }

  async function loadLoaderVersions() {
    if (loader === 'vanilla' || !mcVersion) { loaderVersions = []; loaderVersion = ''; return }
    loaderVersionsLoading = true
    try {
      const raw = await App.GetCustomPackLoaderVersions(loader, mcVersion)
      loaderVersions = sortVersionsDesc([...(raw ?? [])], v => v.version)
      const recommended = loaderVersions.find(v => v.recommended) ?? loaderVersions[0]
      if (!loaderVersions.some(v => v.version === loaderVersion)) loaderVersion = recommended?.version ?? ''
    } catch (e: any) {
      loaderVersions = []
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      loaderVersionsLoading = false
    }
  }

  // Які лоадери мають версії під обрану версію Minecraft.
  async function loadLoaderAvailability() {
    if (!mcVersion) return
    try {
      const list = (await App.GetCustomPackLoaderAvailability(mcVersion)) as CustomLoader[]
      availabilityChecked = true
      const next: CustomLoader[] = list.length ? list : ['vanilla']
      availableLoaders = next.includes('vanilla') ? next : ['vanilla', ...next]
      if (!availableLoaders.includes(loader)) {
        loader = 'vanilla'
        loaderVersion = ''
        loaderVersions = []
      }
    } catch { }
  }

  let lastLoaderKey = ''
  $effect(() => {
    const key = `${loader}:${mcVersion}`
    if (key !== lastLoaderKey) {
      lastLoaderKey = key
      loadLoaderVersions()
    }
  })

  let lastAvailKey = ''
  $effect(() => {
    if (mcVersion && lastAvailKey !== mcVersion) {
      lastAvailKey = mcVersion
      loadLoaderAvailability()
    }
  })

  loadMCVersions()

  function selectLoader(id: CustomLoader) {
    if (availableLoaders.includes(id)) loader = id
  }
</script>

<div class="card" data-tour="version">
  <div class="card-head">
    <div class="ci violet"><i class="ti ti-versions"></i></div>
    <div class="ctw"><div class="ct">{t('createPack.section.version')}</div></div>
    {#if step}<span class="step-num">{step}</span>{/if}
  </div>
  <div class="row">
    <div class="row-label"><div class="rl-name">{t('createPack.mcVersion')}</div></div>
    <div class="flex gap8">
      <button type="button" aria-pressed={showSnapshots} class="chip" class:on={showSnapshots} onclick={() => showSnapshots = !showSnapshots}  >{t('createPack.mcVersion.snapshot')}</button>
      <button type="button" aria-pressed={showOld} class="chip" class:on={showOld} onclick={() => showOld = !showOld}  >{t('createPack.mcVersion.old')}</button>
      <VersionPickerModal
        value={mcVersion}
        onselect={(v) => mcVersion = v}
        disabled={mcVersionsLoading}
        minWidth="170px"
        placeholder={mcVersionsLoading ? '…' : ''}
        title={t('createPack.mcVersion')}
        icon="ti-versions"
        ariaLabel={t('createPack.mcVersion')}
        options={filteredMCVersions.map(v => ({ value: v.id, label: v.id, sub: v.type !== 'release' ? v.type : undefined }))}
      />
    </div>
  </div>
  <div class="row col">
    <div class="rl-name">{t('createPack.loader')}</div>
    {#if availabilityChecked && availableLoaders.length < loaders.length}
      <div class="field-hint" style="margin-bottom:6px;color:var(--yellow)"><i class="ti ti-alert-triangle"></i> {t('createPack.loader.unavailableHint')}</div>
    {/if}
    <div class="loader-grid" data-tour="loader">
      {#each loaders.filter(l => availableLoaders.includes(l.id)) as l (l.id)}
        <button type="button" aria-pressed={loader === l.id} class="loader-opt" class:sel={loader === l.id} onclick={() => selectLoader(l.id)}  >
          <img class="loader-ic" src={l.icon} alt="" style="--lcol:{l.color}" />
          <span class="ln">{t(`createPack.loader.${l.id}`)}</span>

        </button>
      {/each}
    </div>
    {#if loader !== 'vanilla'}
      <div class="flex" style="justify-content:space-between;margin-top:4px">
        <div class="rl-sub">{t('createPack.loaderVersion')}</div>
        <VersionPickerModal
          value={loaderVersion}
          onselect={(v) => loaderVersion = v}
          disabled={loaderVersionsLoading || loaderVersions.length === 0}
          minWidth="170px"
          placeholder={loaderVersionsLoading ? '…' : loaderVersions.length === 0 ? t('createPack.loaderVersion.none') : ''}
          title={t('createPack.loaderVersion')}
          icon="ti-versions"
          ariaLabel={t('createPack.loaderVersion')}
          emptyText={t('createPack.loaderVersion.none')}
          options={loaderVersions.map(v => ({
            value: v.version,
            label: v.version,
            badgeIcon: v.recommended ? 'ti-star' : undefined,
            badgeTitle: v.recommended ? t('createPack.loaderVersion.recommended') : undefined
          }))}
        />
      </div>
    {/if}
  </div>
</div>
