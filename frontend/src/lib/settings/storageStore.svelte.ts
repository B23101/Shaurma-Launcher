// Стан і дії розділу налаштувань «Сховище»: розмір тек, невикористані версії, Java, бібліотеки й асети.
import { t } from '../i18n.svelte'
import { App, on, withCallTimeout } from '../wails'
import { toast, confirmDialog } from '../ui/toast.svelte'
import type { StorageInfo, StorageVersionsInfo, StorageSuggestion, StoragePackEntry, StorageLibrariesInfo, StorageAssetsInfo, UnusedJavaInfo } from '../types'

const STORAGE_SCAN_TIMEOUT = 120_000
const JAVA_SCAN_TIMEOUT = 60_000

export const storage = $state({
  storageInfo: null as StorageInfo | null,
  storageVersions: null as StorageVersionsInfo | null,
  versionsBusy: false,
  versionsModalOpen: false,
  storageSuggestions: [] as StorageSuggestion[],
  storagePacks: [] as StoragePackEntry[],
  storageLoading: false,
  storageScan: null as { done: number; total: number; label: string } | null,
  javaProgress: null as { done: number; total: number; major: number } | null,
  orphanLibs: null as StorageLibrariesInfo | null,
  orphanLibsBusy: false,
  orphanLibsModalOpen: false,
  orphanAssets: null as StorageAssetsInfo | null,
  orphanAssetsBusy: false,
  orphanAssetsModalOpen: false,
  unusedJava: null as UnusedJavaInfo | null,
  javaBusy: false,
  javaModalOpen: false,
  javaAnalyzedOnce: false,
})

let storageLoaded = false
let storageLoadRun = 0
let storageLoadInFlight = false
let storageTabSetupRunning = false

export async function loadStorageInfo(force = false) {
  if ((storageLoaded && !force) || storageLoadInFlight) return
  storageLoadInFlight = true
  storageLoaded = true
  const run = ++storageLoadRun
  storage.storageLoading = true
  storage.storageScan = null
  try {
    try {
      storage.storageInfo = await withCallTimeout(App.GetStorageUsage(), STORAGE_SCAN_TIMEOUT)
    } catch (e) {
      storageLoaded = false
      console.error(e)
    }
    try {
      storage.storagePacks = (await withCallTimeout(App.GetStoragePacks(), STORAGE_SCAN_TIMEOUT)) ?? []
    } catch (e) {
      storage.storagePacks = []
      storageLoaded = false
      console.error(e)
    }
  } finally {
    if (run === storageLoadRun) {
      storage.storageLoading = false
      storage.storageScan = null
    }
    storageLoadInFlight = false
  }
}

// Очистити логи лаунчера + логів/краш-репортів усіх збірок.
export async function clearPackLogs() {
  const ok = await confirmDialog(t('settings.storage.clearLogs'), t('settings.storage.clearLogsConfirm'), {
    confirmLabel: t('settings.storage.clearLogs'), cancelLabel: t('cancel'), danger: true
  })
  if (!ok) return
  try {
    await App.ClearPackLogs()
    toast(t('settings.storage.logsCleared'), 'success')
    loadStorageInfo(true)
  } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
}

export async function analyzeUnusedJava() {
  if (storage.javaBusy) return
  storage.javaBusy = true
  storage.unusedJava = null
  storage.javaProgress = null
  try {
    storage.unusedJava = await withCallTimeout(App.AnalyzeUnusedJava(), JAVA_SCAN_TIMEOUT)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
  } finally {
    storage.javaBusy = false
    storage.javaProgress = null
  }
}

// Відкриття модалки запускає свіжий аналіз: поки він іде — у модалці видно анімацію процесу, потім — результати.
export function openJavaModal() {
  storage.javaModalOpen = true
  analyzeUnusedJava()
}

// Аналіз версій Minecraft (вкладка «Пам'ять і кеш»): бекенд сканує minecraft/versions, рахує розміри і визначає невикористовувані.
export async function analyzeStorageVersions() {
  if (storage.versionsBusy) return
  storage.versionsBusy = true
  try {
    storage.storageVersions = await withCallTimeout(App.AnalyzeStorageVersions(), JAVA_SCAN_TIMEOUT)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
  } finally {
    storage.versionsBusy = false
  }
}

export function openVersionsModal() {
  storage.versionsModalOpen = true
  analyzeStorageVersions()
}

// Видалення невикористовуваних версій Minecraft (підтверджені юзером).
export async function cleanupUnusedVersions() {
  if (!storage.storageVersions || (storage.storageVersions.unused ?? []).length === 0 || storage.versionsBusy) return
  const n = storage.storageVersions.unused.length
  const ok = await confirmDialog(
    t('settings.storage.cleanVersionsConfirm', { n }),
    t('settings.storage.cleanVersionsConfirmHint'),
    { confirmLabel: t('settings.storage.cleanVersions'), cancelLabel: t('cancel'), danger: true })
  if (!ok) return
  storage.versionsBusy = true
  try {
    await App.CleanupUnusedVersions(storage.storageVersions.unused)
    toast(t('settings.storage.cleanVersionsDone', { n }), 'success')
    storage.storageVersions = null
    storage.versionsModalOpen = false
    loadStorageInfo(true)
    analyzeUnusedJava()
    analyzeStorageVersions()
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
    App.AppendLauncherError('cleanupUnusedVersions', String(e), '')
  } finally {
    storage.versionsBusy = false
  }
}

// Аналіз «сирітських» бібліотек (minecraft/libraries): файли, що більше не згадуються жодною використовуваною версією.
export async function analyzeOrphanLibs() {
  if (storage.orphanLibsBusy) return
  storage.orphanLibsBusy = true
  try {
    storage.orphanLibs = await withCallTimeout(App.AnalyzeOrphanLibraries(), JAVA_SCAN_TIMEOUT)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
  } finally {
    storage.orphanLibsBusy = false
  }
}

export function openOrphanLibsModal() {
  storage.orphanLibsModalOpen = true
  analyzeOrphanLibs()
}

export async function cleanupOrphanLibs() {
  if (!storage.orphanLibs || storage.orphanLibs.orphanFiles === 0 || storage.orphanLibsBusy) return
  const ok = await confirmDialog(
    t('settings.storage.cleanLibsConfirm', { n: storage.orphanLibs.orphanFiles }),
    t('settings.storage.cleanLibsConfirmHint'),
    { confirmLabel: t('settings.storage.cleanLibs'), cancelLabel: t('cancel'), danger: true })
  if (!ok) return
  storage.orphanLibsBusy = true
  try {
    storage.orphanLibs = await withCallTimeout(App.CleanupOrphanLibraries(), JAVA_SCAN_TIMEOUT)
    toast(t('settings.storage.cleanLibsDone', { n: storage.orphanLibs.removedFiles }), 'success')
    loadStorageInfo(true)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
    App.AppendLauncherError('cleanupOrphanLibs', String(e), '')
  } finally {
    storage.orphanLibsBusy = false
  }
}

// Аналіз «сирітських» об'єктів асетів (minecraft/assets/objects): те саме для звуків/текстур/шрифтів гри — бекенд сам захищає від.
export async function analyzeOrphanAssets() {
  if (storage.orphanAssetsBusy) return
  storage.orphanAssetsBusy = true
  try {
    storage.orphanAssets = await withCallTimeout(App.AnalyzeOrphanAssets(), JAVA_SCAN_TIMEOUT)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
  } finally {
    storage.orphanAssetsBusy = false
  }
}

export function openOrphanAssetsModal() {
  storage.orphanAssetsModalOpen = true
  analyzeOrphanAssets()
}

export async function cleanupOrphanAssets() {
  if (!storage.orphanAssets || storage.orphanAssets.orphanObjects === 0 || storage.orphanAssetsBusy) return
  const ok = await confirmDialog(
    t('settings.storage.cleanAssetsConfirm', { n: storage.orphanAssets.orphanObjects }),
    t('settings.storage.cleanAssetsConfirmHint'),
    { confirmLabel: t('settings.storage.cleanAssets'), cancelLabel: t('cancel'), danger: true })
  if (!ok) return
  storage.orphanAssetsBusy = true
  try {
    storage.orphanAssets = await withCallTimeout(App.CleanupOrphanAssets(), JAVA_SCAN_TIMEOUT)
    toast(t('settings.storage.cleanAssetsDone', { n: storage.orphanAssets.removed }), 'success')
    loadStorageInfo(true)
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
    App.AppendLauncherError('cleanupOrphanAssets', String(e), '')
  } finally {
    storage.orphanAssetsBusy = false
  }
}

// Рекомендації: збірки, що займають багато місця, але майже не граються.
export async function loadStorageSuggestions() {
  try {
    storage.storageSuggestions = (await withCallTimeout(App.GetStorageSuggestions(), JAVA_SCAN_TIMEOUT)) ?? []
  } catch (e) { storage.storageSuggestions = [] }
}

export async function storageTabSetup() {
  if (storageTabSetupRunning) return
  storageTabSetupRunning = true
  try {
    await withCallTimeout(Promise.resolve().then(async () => {
      await loadStorageInfo()
      loadStorageSuggestions()
      if (!storage.javaAnalyzedOnce) {
        storage.javaAnalyzedOnce = true
        analyzeUnusedJava()
      }
    }), STORAGE_SCAN_TIMEOUT)
  } finally {
    storageTabSetupRunning = false
  }
}

export async function cleanupUnusedJava() {
  if (!storage.unusedJava || (storage.unusedJava.unused ?? []).length === 0 || storage.javaBusy) return
  const majors = storage.unusedJava.unused.join(', ')
  const ok = await confirmDialog(t('settings.storage.cleanJavaConfirm', { majors }), t('settings.storage.cleanJavaConfirmHint'), {
    confirmLabel: t('settings.storage.cleanJava'), cancelLabel: t('cancel'), danger: true
  })
  if (!ok) return
  storage.javaBusy = true
  try {
    await App.CleanupUnusedJava(storage.unusedJava.unused)
    toast(t('settings.storage.cleanJavaDone', { majors }), 'success')
    storage.unusedJava = null
    storage.javaModalOpen = false
    loadStorageInfo(true)
    analyzeUnusedJava()
  } catch (e: any) {
    toast(t('error.withMessage', { message: e }), 'error')
    App.AppendLauncherError('cleanupUnusedJava', String(e), '')
  } finally {
    storage.javaBusy = false
  }
}

// invalidateStorageInfo — наступне відкриття розділу перерахує розміри (після зміни теки даних).
export function invalidateStorageInfo() {
  storageLoaded = false
}
