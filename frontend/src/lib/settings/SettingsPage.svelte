<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  import { untrack } from 'svelte'
  import { t, setLanguage, removeCustomLanguage, getCustomLanguages } from '../i18n.svelte'
  import { consoleFontStack } from '../ui/theme.svelte'
  import { App } from '../wails'
  import LauncherAppearance from './LauncherAppearance.svelte'
  import ThemeStudio from './ThemeStudio.svelte'
  import WinterDates from './WinterDates.svelte'
  import MinecraftDefaultsTab from './MinecraftDefaultsTab.svelte'
  import MigrationSettingsWidget from './MigrationSettingsWidget.svelte'
  import AccessSettingsWidget from './AccessSettingsWidget.svelte'
  import AIAgentSection from '../aiagent/AIAgentSection.svelte'
  import AccountProfilePanel from '../account/AccountProfilePanel.svelte'
  import AccountPrivacy from '../account/AccountPrivacy.svelte'
  import SCard from './SCard.svelte'
  import Setting from './Setting.svelte'
  import WindowSizePicker from '../packs/WindowSizePicker.svelte'
  import AccountsCard from './AccountsCard.svelte'
  import CloudCard from './CloudCard.svelte'
  import CloudPage from '../cloud/CloudPage.svelte'
  import WorldCopiesCard from './WorldCopiesCard.svelte'
  import AutoPacksCard from './AutoPacksCard.svelte'
  import DefaultServersCard from './DefaultServersCard.svelte'
  import FoldersSection from './FoldersSection.svelte'
  import StorageSection from './StorageSection.svelte'
  import AboutSection from './AboutSection.svelte'
  import InstallLogCard from './InstallLogCard.svelte'
  import TrustedModsRow from './TrustedModsRow.svelte'
  import SandboxFolders from './SandboxFolders.svelte'
  import { navGroups, settingsSectionById, normalizeSectionId, searchSettings, labelKeyOf, cardKeyOf, revealSetting } from './registry'
  import './settings.css'
  import type { Account, Settings, SettingDef, UpdateInfo, FolderPaths, SystemInfo, AutoPackView } from '../types'

  let {
    settings, settingsSchema,
    settingsTab = $bindable('general'),
    dragAcc = $bindable<number | null>(null),
    dragOverRow = $bindable<number | null>(null),
    accounts, activeAccountId, skinAuthNick = '', skinsEnabled = false,
    aboutSys, aboutVersion, updateResult, updatingCheck, updateStarting,
    folderPaths, folderRows, fontsDir,
    sidebarOnlyPinned, sidebarScale, sidebarWidth,
    headFor, fmtPlaytime,
    updateSetting, clearCache, deletePackFromStorage,
    loadFolderPaths, setFolder, resetBaseDir, loadFontsDir,
    checkUpdates, updateNow, toggleMinecraftDrawer,
    moveAccountTo, reloginAccount, switchAccount, removeAccount, openRenameAccount,
    toggleSidebarOnlyPinned, setSidebarScale, saveSidebarWidth,
    importLanguageFile, exportLanguageFile, exportLauncherErrors, exportingErrors,
    onaddaccount,
    cloudOwners,
    onOpenOwner, onaccountschanged = () => {},
    autoPacks = [] as AutoPackView[], autoPacksBusy = false,
    onAutoPacksToggle, onAutoPacksDelete, onAutoPacksOpen,
  }: {
    settings: Settings
    settingsSchema: SettingDef[]
    settingsTab?: string
    dragAcc?: number | null
    dragOverRow?: number | null
    accounts: Account[]
    activeAccountId: string
    skinAuthNick?: string
    skinsEnabled?: boolean
    aboutSys: SystemInfo
    aboutVersion: string
    updateResult: UpdateInfo | null
    updatingCheck: boolean
    updateStarting: boolean
    folderPaths: FolderPaths | null
    folderRows: { kind: string; name: string; desc: string; path: string; custom: string; reset: boolean; fixed: boolean }[]
    fontsDir: string
    sidebarOnlyPinned: boolean
    sidebarScale: number | null
    sidebarWidth: number
    headFor: (uuid?: string) => string
    fmtPlaytime: (seconds: number) => string
    updateSetting: (key: string, v: any) => void
    clearCache: () => void
    deletePackFromStorage: (id: string) => void
    loadFolderPaths: (force?: boolean) => void
    setFolder: (kind: string) => void
    resetBaseDir: () => void
    loadFontsDir: (force?: boolean) => void
    checkUpdates: () => void
    updateNow: () => void
    toggleMinecraftDrawer: () => void
    moveAccountTo: (from: number, to: number) => void
    reloginAccount: (acc: Account) => void
    switchAccount: (id: string) => void
    removeAccount: (id: string) => void
    openRenameAccount: (acc: Account) => void
    toggleSidebarOnlyPinned: () => void
    setSidebarScale: (v: number) => void
    saveSidebarWidth: () => void
    importLanguageFile: () => void
    exportLanguageFile: () => void
    exportLauncherErrors: () => void
    exportingErrors: boolean
    onaddaccount: () => void
    cloudOwners: { kind: 'pack' | 'server'; id: string; name: string }[]
    onOpenOwner: (kind: string, id: string, world?: string) => void
    onaccountschanged?: () => void
    autoPacks?: AutoPackView[]
    autoPacksBusy?: boolean
    onAutoPacksToggle: (kind: string, enabled: boolean) => Promise<void> | void
    onAutoPacksDelete: (view: AutoPackView) => void
    onAutoPacksOpen: (id: string) => void
  } = $props()

  $effect(() => {
    const n = normalizeSectionId(settingsTab)
    if (n !== settingsTab) settingsTab = n
  })
  const section = $derived(settingsSectionById[settingsTab] ?? settingsSectionById.general)

  $effect(() => {
    const tab = settingsTab
    untrack(() => {
      if (tab === 'folders') loadFolderPaths()
      if (tab === 'appearance') loadFontsDir()
    })
  })

  let rootEl = $state<HTMLElement | null>(null)
  let mainEl = $state<HTMLElement | null>(null)
  $effect(() => { settingsTab; mainEl?.scrollTo({ top: 0 }) })
  function openSection(id: string) {
    if (settingsTab === id) return
    settingsTab = id
    let el: HTMLElement | null = rootEl?.parentElement ?? null
    while (el) {
      const oy = getComputedStyle(el).overflowY
      if ((oy === 'auto' || oy === 'scroll') && el.scrollHeight > el.clientHeight) { el.scrollTop = 0; break }
      el = el.parentElement
    }
  }

  const isLinux = document.documentElement.getAttribute('data-platform') === 'linux'
  let proxyTesting = $state(false)
  let proxyTestMsg = $state('')
  let proxyTestOk = $state(false)
  async function testProxy() {
    proxyTesting = true
    proxyTestMsg = ''
    try {
      const err = await App.TestProxyConnection()
      proxyTestOk = !err
      proxyTestMsg = err ? t('st.k.proxyTest.fail', { message: err }) : t('st.k.proxyTest.ok')
    } catch (e: any) {
      proxyTestOk = false
      proxyTestMsg = t('st.k.proxyTest.fail', { message: String(e?.message ?? e) })
    } finally {
      proxyTesting = false
    }
  }

  const defOf = (key: string) => settingsSchema.find((d) => d.key === key)
  const val = (key: string) => (settings as any)[key]
  // Умови showIf зі схеми: рядок видно, лише коли залежний параметр має потрібне значення.
  function condsMet(d: SettingDef): boolean {
    return (d.showIf ?? []).every((c) => {
      const hit = c.in.includes(String(val(c.key) ?? ''))
      return c.not ? !hit : hit
    })
  }
  type RowOpts = { invert?: boolean; unit?: string; sub?: boolean; disabled?: boolean; label?: string; hint?: string }

  let query = $state('')
  let activeHit = $state(0)
  let searchFocused = $state(false)
  const hits = $derived(searchSettings(query, t, 10))
  $effect(() => { query; activeHit = 0 })

  function goHit(i: number) {
    const h = hits[i]
    if (!h) return
    query = ''
    searchFocused = false
    if (settingsTab !== h.section) settingsTab = h.section
    revealSetting(h.id)
  }
  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'Escape') { query = ''; (e.currentTarget as HTMLElement).blur() }
    else if (e.key === 'ArrowDown') { e.preventDefault(); activeHit = Math.min(activeHit + 1, hits.length - 1) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); activeHit = Math.max(activeHit - 1, 0) }
    else if (e.key === 'Enter') { e.preventDefault(); goHit(activeHit) }
  }
  // Підсвітка збігу в назві.
  function highlight(text: string, q: string): { pre: string; mid: string; post: string } {
    const tok = q.trim().toLowerCase().split(/\s+/)[0] ?? ''
    const i = tok ? text.toLowerCase().indexOf(tok) : -1
    return i < 0 ? { pre: text, mid: '', post: '' } : { pre: text.slice(0, i), mid: text.slice(i, i + tok.length), post: text.slice(i + tok.length) }
  }

  const customLangs = $derived(Object.values(getCustomLanguages()))

  // Вигляд карток у каталозі модів — той самий перемикач, що в самому каталозі.
  type DisplayMode = 'detailed' | 'grid' | 'compact'
  const DISPLAY_KEY = 'shaurma.cbDisplayMode.v1'
  let displayMode = $state<DisplayMode>('detailed')
  try {
    const dm = localStorage.getItem(DISPLAY_KEY)
    if (dm === 'detailed' || dm === 'grid' || dm === 'compact') displayMode = dm
  } catch { }
  $effect(() => {
    const on = (e: Event) => {
      const dm = (e as CustomEvent).detail
      if (dm === 'detailed' || dm === 'grid' || dm === 'compact') displayMode = dm
    }
    window.addEventListener('cb-display-mode:changed', on)
    return () => window.removeEventListener('cb-display-mode:changed', on)
  })
  function setDisplayMode(m: DisplayMode) {
    displayMode = m
    try { localStorage.setItem(DISPLAY_KEY, m) } catch { }
    try { window.dispatchEvent(new CustomEvent('cb-display-mode:changed', { detail: m })) } catch { }
  }
  const SB_HIDE_MODES: { id: string; label: string }[] = [
    { id: '', label: 'st.x.sbHide.none' },
    { id: 'collapsed', label: 'st.x.sbHide.collapsed' },
    { id: 'expanded', label: 'st.x.sbHide.expanded' },
    { id: 'all', label: 'st.x.sbHide.all' },
  ]
  const DISPLAY_MODES: { id: DisplayMode; icon: string; label: string }[] = [
    { id: 'detailed', icon: 'ti-layout-list', label: 'browser.view.detailed' },
    { id: 'grid', icon: 'ti-layout-grid', label: 'browser.view.grid' },
    { id: 'compact', icon: 'ti-list', label: 'browser.view.compact' },
  ]

  function consoleFontFor(lvl: 'info' | 'warn' | 'error'): string {
    if (settings.consoleFontMode === 'perType') {
      const f = lvl === 'error' ? settings.consoleErrorFont : lvl === 'warn' ? settings.consoleWarnFont : settings.consoleInfoFont
      return consoleFontStack(f || 'mono')
    }
    return consoleFontStack(settings.consoleFontFamily || 'mono')
  }
  let uiScaleDraft = $state(100)
  $effect(() => { uiScaleDraft = settings.uiScale ?? 100 })
  const consolePx = $derived(Math.max(9, Math.min(24, settings.consoleFontSize || 12)))
  const consoleNeedsFile = $derived(
    settings.consoleFontFamily === 'custom' ||
    (settings.consoleFontMode === 'perType' && [settings.consoleInfoFont, settings.consoleWarnFont, settings.consoleErrorFont].includes('custom')))
</script>

{#snippet row(key: string, o: RowOpts = {})}
  {@const def = defOf(key)}
  {#if def && condsMet(def)}
    <Setting {def} value={val(key)} onchange={(v) => updateSetting(key, v)} {...o} />
  {/if}
{/snippet}

<div class="st-root" bind:this={rootEl}>
  <header class="st-top">
    <span class="st-autosave"><i class="ti ti-circle-check"></i>{t('st.autosave')}</span>
    <div class="st-search">
      <i class="ti ti-search st-search-ic"></i>
      <input type="text" placeholder={t('st.search.ph')} bind:value={query} autocomplete="off" spellcheck="false"
             aria-label={t('st.search.ph')} onkeydown={onSearchKey}
             onfocus={() => (searchFocused = true)} onblur={() => setTimeout(() => (searchFocused = false), 150)} />
      {#if query}
        <button class="st-search-clear" onmousedown={(e) => e.preventDefault()} onclick={() => (query = '')} aria-label={t('st.search.clear')}><i class="ti ti-x"></i></button>
      {/if}
      {#if query.trim() && searchFocused}
        <div class="st-search-menu" role="listbox">
          {#each hits as h, i (h.id)}
            {@const name = highlight(t(labelKeyOf(h.id)), query)}
            <button class="st-hit" class:active={i === activeHit} role="option" aria-selected={i === activeHit}
                    onmousedown={(e) => e.preventDefault()} onmouseenter={() => (activeHit = i)} onclick={() => goHit(i)}>
              <i class="ti {settingsSectionById[h.section].icon}"></i>
              <div>
                <div class="st-hit-name">{name.pre}{#if name.mid}<mark>{name.mid}</mark>{/if}{name.post}</div>
                <div class="st-hit-path">{t(settingsSectionById[h.section].titleKey)} › {t(cardKeyOf(h.card))}</div>
              </div>
            </button>
          {:else}
            <div class="st-search-empty">{t('st.search.none')}</div>
          {/each}
        </div>
      {/if}
    </div>
  </header>

  <div class="st-layout">
    <nav class="st-nav" aria-label={t('st.title')}>
      {#each navGroups as g (g.id)}
        <div class="st-nav-group">
          <div class="st-nav-title">{t(g.titleKey)}</div>
          {#each g.sections as s (s.id)}
            <button class="st-nav-item" class:active={settingsTab === s.id} aria-current={settingsTab === s.id ? 'page' : undefined}
                    onclick={() => openSection(s.id)}>
              <i class="ti {s.icon}"></i><span>{t(s.titleKey)}</span>
            </button>
          {/each}
        </div>
      {/each}
    </nav>

    <main class="st-main" bind:this={mainEl}>
      {#key settingsTab}
      <div class="st-panel">
        <div class="st-sec-head">
          <h2>{t(section.titleKey)}</h2>

        </div>

        {#if settingsTab === 'general'}
          <SCard icon="ti-language" tone="blue" title={t('st.c.language')}>
            {@render row('language')}
            <div class="st-row" data-setting-key="x:importLang">
              <div class="st-row-text">
                <div class="st-row-name">{t('st.x.importLang')}</div>
                
              </div>
              <div class="st-row-ctl">
                <button class="btn btn-ghost btn-sm" onclick={exportLanguageFile}><i class="ti ti-download"></i> {t('st.exportLang.btn')}</button>
                <button class="btn btn-ghost btn-sm" onclick={importLanguageFile}><i class="ti ti-upload"></i> {t('st.importLang.btn')}</button>
              </div>
            </div>
            {#if customLangs.length > 0}
              <div class="st-row stack">
                <div class="st-pills">
                  {#each customLangs as cl (cl.code)}
                    <span class="st-pill sel">{cl.name}
                      <button class="st-pill-x" aria-label={t('st.importLang.remove')} use:launcherTip={t('st.importLang.remove')}
                              onclick={() => { removeCustomLanguage(cl.code); setLanguage(settings.language) }}><i class="ti ti-x"></i></button>
                    </span>
                  {/each}
                </div>
              </div>
            {/if}
          </SCard>

          <SCard icon="ti-refresh" tone="green" title={t('st.c.updates')}>
            {@render row('autoUpdate')}
            {@render row('updateChannel')}
          </SCard>

          <SCard icon="ti-power" title={t('st.c.startup')}>
            {@render row('startupMode')}
          </SCard>

          <SCard icon="ti-app-window" tone="violet" title={t('st.c.window')} desc="">
            {@render row('closeAction')}
            {@render row('minimizeAction')}
          </SCard>

        {:else if settingsTab === 'appearance'}
          <SCard id="x:theme" icon="ti-palette" tone="violet" title={t('st.c.theme')}>
            <div class="st-pad" data-setting-key="x:accent">
              <LauncherAppearance
                theme={settings.theme} accent={settings.accent}
                accentCustom={settings.accentCustom} accentCustom2={settings.accentCustom2 ?? ''}
                accentCustomMode={settings.accentCustomMode ?? ''}
                themeCustomBg={settings.themeCustomBg} themeCustomCard={settings.themeCustomCard} themeCustomText={settings.themeCustomText}
                onchange={(k, v) => updateSetting(k, v)} />
            </div>
            <div class="st-row" data-setting-key="uiScale">
              <div class="st-row-text">
                <div class="st-row-name">{t('st.k.uiScale')}</div>
                <div class="st-row-hint">{t('st.k.uiScale.d')}</div>
              </div>
              <div class="st-row-ctl">
                <div class="st-slider">
                  <input type="range" min="70" max="150" step="5" value={uiScaleDraft} aria-label={t('st.k.uiScale')}
                         oninput={(e) => (uiScaleDraft = Number((e.currentTarget as HTMLInputElement).value))}
                         onchange={(e) => updateSetting('uiScale', Number((e.currentTarget as HTMLInputElement).value))} />
                  <span class="st-slider-val mono">{uiScaleDraft}%</span>
                  {#if (settings.uiScale ?? 100) !== 100}
                    <button type="button" class="st-iconbtn" aria-label={t('st.reset')} use:launcherTip={t('st.reset')}
                            onclick={() => { uiScaleDraft = 100; updateSetting('uiScale', 100) }}><i class="ti ti-arrow-back-up"></i></button>
                  {/if}
                </div>
              </div>
            </div>
          </SCard>

          <SCard icon="ti-snowflake" title={t('st.c.winter')}>
            {@render row('winterMode')}
            {#if settings.winterMode}
              <div class="st-row" data-setting-key="x:winterDates">
                <div class="st-row-text"><div class="st-row-name">{t('st.x.winterDates')}</div></div>
                <div class="st-row-ctl">
                  <WinterDates start={settings.winterStart ?? ''} end={settings.winterEnd ?? ''} onchange={(k, v) => updateSetting(k, v)} />
                </div>
              </div>
            {/if}
          </SCard>

          {#if settings.theme === 'custom'}
            <SCard id="x:customTheme" icon="ti-color-swatch" tone="violet" title={t('st.c.customTheme')} desc="">
              <div class="st-pad">
                <ThemeStudio
                  bg={settings.themeCustomBg} card={settings.themeCustomCard} text={settings.themeCustomText}
                  extra={settings.themeCustomExtra ?? ''}
                  onchange={(k, v) => updateSetting(k, v)} />
              </div>
            </SCard>
          {/if}

          <SCard icon="ti-typography" tone="green" title={t('st.c.font')}>
            {@render row('font')}
            {#if settings.font === 'custom'}{@render row('fontPath', { sub: true })}{/if}
            <div class="st-row" data-setting-key="x:fontsFolder">
              <div class="st-row-text">
                <div class="st-row-name">{t('st.x.fontsFolder')}</div>
                <div class="st-row-hint">{t('st.x.fontsFolder.d')}</div>
                {#if fontsDir}<div class="st-path">{fontsDir}</div>{/if}
              </div>
              <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" onclick={() => App.OpenFontsFolder()}><i class="ti ti-folder-open"></i> {t('st.open')}</button></div>
            </div>
          </SCard>

          <SCard icon="ti-layout-sidebar" title={t('st.c.sidebar')}>
            <div class="st-row" data-setting-key="sidebarOnlyPinned">
              <div class="st-row-text"><div class="st-row-name">{t('st.k.sidebarOnlyPinned')}</div></div>
              <div class="st-row-ctl"><button type="button" class="st-switch" class:on={sidebarOnlyPinned} role="switch" aria-checked={sidebarOnlyPinned}
                aria-label={t('st.k.sidebarOnlyPinned')} onclick={toggleSidebarOnlyPinned}></button></div>
            </div>
            <div class="st-row" data-setting-key="x:sidebarScale">
              <div class="st-row-text"><div class="st-row-name">{t('st.x.sidebarScale')}</div></div>
              <div class="st-row-ctl" style="min-width:260px">
                <div class="st-slider">
                  <input type="range" min="80" max="125" step="5" value={Math.round((sidebarScale ?? 1) * 100)}
                         aria-label={t('st.x.sidebarScale')} oninput={(e) => setSidebarScale(Number((e.currentTarget as HTMLInputElement).value) / 100)} />
                  <span class="st-slider-val">{Math.round((sidebarScale ?? 1) * 100)}%</span>
                </div>
              </div>
            </div>
            <div class="st-row" data-setting-key="x:sidebarWidth">
              <div class="st-row-text"><div class="st-row-name">{t('st.x.sidebarWidth')}</div></div>
              <div class="st-row-ctl" style="min-width:260px">
                <div class="st-slider">
                  <input type="range" min="220" max="400" step="10" value={sidebarWidth} aria-label={t('st.x.sidebarWidth')}
                         oninput={(e) => updateSetting('sidebarWidth', Number((e.currentTarget as HTMLInputElement).value))} onchange={saveSidebarWidth} />
                  <span class="st-slider-val">{sidebarWidth}px</span>
                </div>
              </div>
            </div>
            <div class="st-row" data-setting-key="x:sidebarHideCreate">
              <div class="st-row-text"><div class="st-row-name">{t('st.x.sidebarHideCreate')}</div></div>
              <div class="st-row-ctl">
                <div class="st-seg labeled" role="radiogroup" aria-label={t('st.x.sidebarHideCreate')}>
                  {#each SB_HIDE_MODES as m (m.id)}
                    <button type="button" class:on={(settings.sidebarHideCreate ?? '') === m.id} role="radio" aria-checked={(settings.sidebarHideCreate ?? '') === m.id}
                            onclick={() => updateSetting('sidebarHideCreate', m.id)}>{t(m.label)}</button>
                  {/each}
                </div>
              </div>
            </div>
            <div class="st-row" data-setting-key="x:sidebarHideSwitch">
              <div class="st-row-text"><div class="st-row-name">{t('st.x.sidebarHideSwitch')}</div></div>
              <div class="st-row-ctl">
                <div class="st-seg labeled" role="radiogroup" aria-label={t('st.x.sidebarHideSwitch')}>
                  {#each SB_HIDE_MODES as m (m.id)}
                    <button type="button" class:on={(settings.sidebarHideSwitch ?? '') === m.id} role="radio" aria-checked={(settings.sidebarHideSwitch ?? '') === m.id}
                            onclick={() => updateSetting('sidebarHideSwitch', m.id)}>{t(m.label)}</button>
                  {/each}
                </div>
              </div>
            </div>
            {@render row('sidebarAnimAlways')}
            {@render row('pinnedServersCompact')}
          </SCard>

          <SCard icon="ti-layout-grid" tone="blue" title={t('st.c.pages')}>
            {@render row('packBannerFull')}
            <div class="st-row" data-setting-key="x:contentView">
              <div class="st-row-text"><div class="st-row-name">{t('st.x.contentView')}</div></div>
              <div class="st-row-ctl">
                <div class="st-seg" role="radiogroup" aria-label={t('st.x.contentView')}>
                  {#each DISPLAY_MODES as m (m.id)}
                    <button type="button" class:on={displayMode === m.id} role="radio" aria-checked={displayMode === m.id}
                            use:launcherTip={t(m.label)} aria-label={t(m.label)} onclick={() => setDisplayMode(m.id)}><i class="ti {m.icon}"></i></button>
                  {/each}
                </div>
              </div>
            </div>
          </SCard>

          <SCard icon="ti-bolt" tone="yellow" title={t('st.c.motion')} desc={t('st.c.motion.d')}>
            {@render row('animationsEnabled')}
            {@render row('performanceMode')}
            {@render row('inactiveWindowMode')}
            {@render row('lowMemoryMode')}
            {@render row('hardwareAcceleration')}
          </SCard>

        {:else if settingsTab === 'notifications'}
          <SCard icon="ti-bell" tone="blue" title={t('st.c.notify')} desc="">
            {@render row('notifyEnabled')}
            {@render row('notifyDurationSec', { unit: t('st.unit.sec'), disabled: !settings.notifyEnabled })}
            {@render row('notifyDnd')}
            {@render row('chatMuteAll')}
            {@render row('notifyProfileActivity')}
            {@render row('notifyFriendServers')}
            {@render row('notifyRemoteControl')}
          </SCard>

        {:else if settingsTab === 'account'}
          <AccountsCard {accounts} {activeAccountId} {skinAuthNick} {headFor} bind:dragAcc bind:dragOverRow
            {moveAccountTo} {reloginAccount} {switchAccount} {removeAccount} {openRenameAccount} {onaddaccount} />
          <div id="settings-account" data-setting-key="x:profile">
            {#key activeAccountId}
              <AccountProfilePanel
                accountName={accounts.find((a) => a.id === activeAccountId)?.username || ''}
                head={headFor(accounts.find((a) => a.id === activeAccountId)?.uuid)} />
            {/key}
          </div>

        {:else if settingsTab === 'game'}
          <SCard icon="ti-window-maximize" tone="orange" title={t('st.c.window')} desc="">
            {@render row('fullscreen')}
            <div class="st-row" class:off={!!settings.fullscreen} data-setting-key="windowWidth">
              <div class="st-row-text">
                <div class="st-row-name">{t('window.size')}</div>
              </div>
              <div class="st-row-ctl" style="max-width:none" data-setting-key="windowHeight">
                <WindowSizePicker width={settings.windowWidth || 854} height={settings.windowHeight || 480} disabled={!!settings.fullscreen}
                  onchange={(w, h) => { updateSetting('windowWidth', w); updateSetting('windowHeight', h) }} />
              </div>
            </div>
          </SCard>

          <SCard icon="ti-app-window" tone="violet" title={t('st.c.whilePlaying')} desc="">
            {@render row('gameLaunchAction')}
            {@render row('gameLaunchDelaySec', { unit: t('st.unit.sec'), sub: true })}
            {@render row('gameExitAction')}
            {@render row('restoreOnCrash', { sub: true })}
          </SCard>

          <SCard icon="ti-shield-check" tone="yellow" title={t('st.c.confirm')}>
            {@render row('confirmOnStop')}
            {@render row('showRamWarnings')}
            {@render row('tempModsDeleteByDefault')}
          </SCard>

          <SCard icon="ti-server" tone="green" title={t('st.c.serverChecks')} desc="">
            {@render row('showServerWarnings')}
            {#if settings.showServerWarnings}
              {@render row('serverWarnIgnoreRam', { invert: true, sub: true })}
              {@render row('serverWarnIgnoreJava', { invert: true, sub: true })}
              {@render row('serverWarnIgnoreDisk', { invert: true, sub: true })}
              {@render row('serverWarnIgnoreCrash', { invert: true, sub: true })}
            {/if}
          </SCard>

          <SCard icon="ti-clock" tone="blue" title={t('st.c.playtime')}>
            {@render row('recordGameTime')}
            {@render row('showGameTime')}
            {@render row('showGameTimeOnPage')}
            {@render row('showSessionTime')}
            {@render row('showTotalGameTime')}
            {@render row('gameTimeInHours')}
          </SCard>

        {:else if settingsTab === 'java'}
          <SCard icon="ti-cpu" tone="green" title={t('st.c.memory')}>
            {@render row('maxRAM')}
          </SCard>
          <SCard icon="ti-coffee" tone="orange" title={t('st.c.jvm')}>
            {@render row('javaProvider')}
            {@render row('javaArgs')}
          </SCard>
          <SCard icon="ti-device-desktop-bolt" tone="violet" title={t('st.c.gpu')}>
            {@render row('useDedicatedGPU')}
          </SCard>
          {#if isLinux}
            <SCard icon="ti-brand-ubuntu" tone="orange" title={t('st.c.linux')}>
              {@render row('useGameMode')}
              {@render row('useMangoHud')}
              {@render row('useZink')}
              {@render row('useSystemGLFW')}
              {@render row('useSystemOpenAL')}
            </SCard>
          {/if}
          <SCard icon="ti-activity" tone="blue" title={t('st.c.profiling')}>
            {@render row('visualVMPath')}
            {@render row('jprofilerPath')}
          </SCard>
          <SCard icon="ti-terminal" title={t('st.c.commands')} desc={t('st.c.commands.d')}>
            {@render row('preLaunchCommand')}
            {@render row('wrapperCommand')}
            {@render row('postExitCommand')}
            {@render row('envVars')}
          </SCard>

        {:else if settingsTab === 'defaults'}
          <SCard icon="ti-package" title={t('st.c.newPacks')}>
            {@render row('autoDownloadAfterCreate')}
          </SCard>
          <div data-setting-key="x:defaultServers"><DefaultServersCard /></div>
          <div data-setting-key="x:mcOptions"><MinecraftDefaultsTab /></div>
          <AutoPacksCard {autoPacks} busy={autoPacksBusy} onToggle={onAutoPacksToggle} onDelete={onAutoPacksDelete} onOpen={onAutoPacksOpen} />
          <div data-setting-key="x:access"><AccessSettingsWidget /></div>
          <div data-setting-key="x:import"><MigrationSettingsWidget /></div>

        {:else if settingsTab === 'console'}
          <SCard icon="ti-terminal-2" title={t('st.c.show')}>
            {@render row('showConsoleOnLaunch')}
            {@render row('showConsoleOnCrash')}
            {@render row('showConsoleOnClose')}
          </SCard>

          <InstallLogCard />

          <SCard icon="ti-typography" tone="violet" title={t('st.c.look')}>
            {@render row('consoleFontFamily')}
            {@render row('consoleFontMode')}
            {#if settings.consoleFontMode === 'perType'}
              {@render row('consoleInfoFont', { sub: true })}
              {@render row('consoleWarnFont', { sub: true })}
              {@render row('consoleErrorFont', { sub: true })}
            {/if}
            {#if consoleNeedsFile}{@render row('consoleFontPath', { sub: true })}{/if}
            {@render row('consoleFontSize', { unit: 'px' })}
            {@render row('consoleWrap')}
            {@render row('consoleMaxLines')}
            {@render row('consoleInfoColor')}
            {@render row('consoleWarnColor')}
            {@render row('consoleErrorColor')}
            <div class="st-row stack">
              <div class="st-row-text"><div class="st-row-name">{t('st.console.preview')}</div></div>
              <div class="st-row-ctl">
                <div class="st-console" style="font-size:{consolePx}px;--cp-h:{consolePx + 10}px">
                  <div style="color:{settings.consoleInfoColor || '#8fd3ff'};font-family:{consoleFontFor('info')}"><span class="ts">12:00:01</span><span class="lv">INFO</span><span>{t('st.console.sampleInfo')}</span></div>
                  <div style="color:{settings.consoleWarnColor || '#ffd166'};font-family:{consoleFontFor('warn')}"><span class="ts">12:00:05</span><span class="lv">WARN</span><span>Can't keep up! Is the server overloaded?</span></div>
                  <div style="color:{settings.consoleErrorColor || '#ff6b6b'};font-family:{consoleFontFor('error')}"><span class="ts">12:00:09</span><span class="lv">ERROR</span><span>java.lang.OutOfMemoryError: Java heap space</span></div>
                </div>
              </div>
            </div>
          </SCard>

          <SCard icon="ti-file-text" tone="blue" title={t('st.c.logs')}>
            {@render row('saveLogs')}
          </SCard>

          <SCard icon="ti-bug" tone="red" title={t('st.c.crash')}>
            {@render row('disableAutoRepair', { invert: true })}
            {@render row('consoleAI')}
            {#if settings.consoleAI}{@render row('consoleAIKey', { sub: true })}{/if}
          </SCard>

        {:else if settingsTab === 'downloads'}
          <SCard icon="ti-gauge" tone="green" title={t('st.c.speed')}>
            {@render row('maxConcurrentDownloads')}
            {@render row('maxRetries')}
            {@render row('httpTimeoutSec', { unit: t('st.unit.sec') })}
          </SCard>
          <SCard icon="ti-puzzle" tone="orange" title={t('st.c.mods')}>
            {@render row('allowAlphaBetaModUpdates')}
            {@render row('useModrinthForBlocked')}
            {@render row('disableModSuggestions', { invert: true })}
          </SCard>
          <SCard icon="ti-flame" tone="orange" title={t('st.c.curseforge')}>
            {@render row('curseForgeApiKey')}
          </SCard>
          <SCard icon="ti-world-share" tone="blue" title={t('st.c.proxy')}>
            {@render row('proxyMode')}
            {@render row('proxyHost', { sub: true })}
            {@render row('proxyPort', { sub: true })}
            {@render row('proxyUser', { sub: true })}
            {@render row('proxyPassword', { sub: true })}
            <div class="st-row">
              <div class="st-row-text">
                <div class="st-row-name">{t('st.k.proxyTest')}</div>
                {#if proxyTestMsg}<div class="st-row-hint" style="color: {proxyTestOk ? 'var(--green)' : 'var(--red)'}">{proxyTestMsg}</div>{/if}
              </div>
              <div class="st-row-ctl">
                <button type="button" class="btn btn-sm" onclick={testProxy} disabled={proxyTesting}>
                  <i class="ti {proxyTesting ? 'ti-loader-2 spin' : 'ti-plug-connected'}"></i> {t('st.k.proxyTest.btn')}
                </button>
              </div>
            </div>
          </SCard>

        {:else if settingsTab === 'aiagent'}
          <AIAgentSection />

        {:else if settingsTab === 'privacy'}
          <div id="settings-account-privacy" data-setting-key="x:privacy"><AccountPrivacy /></div>
          <SCard icon="ti-shield-lock" tone="green" title={t('st.c.modSafety')} desc={t('st.c.modSafety.d')}>
            {@render row('warnUnknownFiles')}
            <TrustedModsRow />
            {@render row('sandboxMode')}
            {#if settings.sandboxMode && settings.sandboxMode !== 'never'}
              {@render row('sandboxNetwork', { sub: true })}
              {@render row('sandboxDownloads', { sub: true })}
              {@render row('sandboxDocuments', { sub: true })}
              <SandboxFolders value={settings.sandboxFolders} onchange={(v) => updateSetting('sandboxFolders', v)} />
            {/if}
          </SCard>
          <SCard icon="ti-hanger" tone="blue" title={t('st.c.skins')}>
            {@render row('disableSkins', { invert: true })}
            {#if !settings.disableSkins}{@render row('disableMojangSkinFallback', { invert: true, sub: true })}{/if}
          </SCard>
          <SCard icon="ti-network" tone="green" title={t('st.c.p2p')}>
            {@render row('disableP2P', { invert: true })}
            <div class="st-pad">
              <button class="btn btn-ghost" onclick={() => window.dispatchEvent(new CustomEvent('p2p-network-settings'))}>
                <i class="ti ti-network" aria-hidden="true"></i> {t('p2p.network.check')}
              </button>
            </div>
          </SCard>
          <SCard icon="ti-brand-discord" tone="violet" title={t('st.c.discord')} desc={settings.discordRpcEnabled ? t('st.c.discord.d') : ''}>
            {@render row('discordRpcEnabled')}
            {#if settings.discordRpcEnabled}
              {@render row('discordRPCDetails', { sub: true })}
              {@render row('discordRPCState', { sub: true })}
            {/if}
          </SCard>
          <SCard icon="ti-cloud" tone="blue" title={t('st.c.cloud')}>
            {@render row('disableCloudPlaytime', { invert: true })}
          </SCard>

        {:else if settingsTab === 'folders'}
          <FoldersSection {folderPaths} {folderRows} {accounts} {loadFolderPaths} {setFolder} {resetBaseDir} />

        {:else if settingsTab === 'storage'}
          <StorageSection {settings} {settingsSchema} {updateSetting} {clearCache} {deletePackFromStorage} {fmtPlaytime} />
          <WorldCopiesCard />

        {:else if settingsTab === 'cloud'}
          <CloudCard />
          <CloudPage owners={cloudOwners} onopen={onOpenOwner} />

        {:else if settingsTab === 'about'}
          <AboutSection {settings} {aboutSys} {aboutVersion} {updateResult} {updatingCheck} {updateStarting} {exportingErrors}
            {checkUpdates} {updateNow} {exportLauncherErrors} />
        {/if}
      </div>
      {/key}
    </main>
  </div>
</div>
