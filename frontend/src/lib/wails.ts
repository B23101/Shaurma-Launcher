
import type { MascotItem, MascotSettings, MascotView } from './mascot/types'
import { Call, Events as RtEvents, Application as RtApp, Window as RtWindow } from '/wails/runtime.js'
import type { ShareStartRequest, ShareOutView, ShareInView, ShareRecoverable, SharePreviewView } from './friends/shareMsg'
import type { ActivityItem } from './layout/activityStore.svelte'
import type {
  ChunkEdit, ChunkInfo, CloudOverview, DatFile, DeletedWorld, EditResult, BlockInfo, FoundChunk, MapStructure, NbtNodeData, SeedQuery, UndoPoint,
  MapPlayer, WorldBiome,
  WorldBlocksView, WorldCheck, WorldField, WorldInfoDat, WorldMapView, WorldSource, WorldInventoryView } from './worlds/types'
import type {
  FontFile, RepairReport, RepairFix, RepairFixResult, RepairIssueKind, ModDependencyGraph, ModRemovalImpact, PackMetrics,
  Account, BrowserEntry, AIDiagnosis, AIFixResult, AIRecommendedAction, ConsoleContext, ConsoleLine,
  FolderPaths, InstanceConfig, JavaStatus, PackIndexEntry, ModEntry, BuildView,
  SyncGroup, SyncEntry,
  InstallJob, LaunchLink, ModGroup, UnknownFile, UnknownResult, ModTrustView,
  SettingDef, Settings, SetupProgress, StorageAssetsInfo, StorageInfo, StorageLibrariesInfo, StoragePackEntry,
  P2PStatus,
  StorageSuggestion, StorageVersionsInfo, UnusedJavaInfo, SystemInfo, UpdateInfo, LauncherUpdateView,
  SkinPreset, CapeInfo, PlayerProfile, ActiveLook, SkinRestoreStatus, SkinAuthStatus, NicknameCheckResult,
  ShaurmaAccountInfo, ShaurmaProfile,
  RenameOfflineAccountResult,
  MultiView, VariantReport, VariantPreview, CreateVariantRequest, InheritRules, ConflictRow, TrashedVariant,
  MCVersionEntry, LoaderVersionEntry, CustomPack, CustomPackFormParams, DetectedPack,
  ShaurmpackPreview, ExportShaurmpackRequest, ExportShaurmpackResult,
  ShaurmbundlePreview, ShaurmbundleImportResult,
  ExportShaurmbundleRequest, ExportShaurmbundleResult,
  PackDirListing, PackFileContent, ConsoleAccountInfo,
  ScreenshotEntry, NewScreenshotEvent,
  ModSourcesView, SavedModSource, ModFolderFile, ModVersionOption, ModBackupEntry, DuplicateModGroup, ModUpdateResult, PreLaunchModIssues, LaunchWarnings, ControllerOffer, ServerPing,
  SuggestedMod, DependencyResult, PackServerLink,
  InstanceServer, DefaultServer, IdleTimerView, ModImportResult, ServerCopyResult, PinnedServerView,
  ServerView, CoreDetectResult, NewServerRequest, ServerConfigPatch, ChangeCoreRequest, ServerStatus, ServerFolderCheck,
  CheckPortResult, CheckRAMResult, PropertiesDoc, PropUpdate, ServerLiveStats, ServerPreflight,
  ServerCoreVersionEntry,
  P2PVoiceState,
  ClaimResult, P2PHostStatus, P2PUDPStatus, P2PClaimedAddress, P2PConnection,
  P2PAccess, P2PEntry, P2PACLList, P2PApplyResult, P2PCohostList, P2PSharedRoom,
  ServerModInfo, ServerPluginInfo, WorldInfo, WorldImportPreview, BackupInfo, ServerPlayer, ServerPlayerPlaytime, ServerRoster, ServerBackupProgress, ServerBrowserContextView,
  NetworkView, NetworkMemberView, NetworkSettings, NetworkIssue, NetworkRouting, ExternalServer, NetworkFolderInfo, NetworkImportResult,
  BrowserSearchResult, BrowserProjectDetail, BrowserVersionView, BrowserVersionDetail, BrowserAdvancedFilters, BrowserCompatiblePack, BrowserInstallResult, BrowserServerCompat,
  DesktopShortcut, PendingShortcutLaunch, ShortcutWindowInfo,
  BrowserCategory, BrowserInstalledItem, BrowserInstalledInPack, BrowserProgress, BrowserModpackInstallCheck,
  ContentFileEntry,
  BrowserGameVersion, BrowserLoaderTag,
  BrowserTranslation, BrowserReview, BrowserAuthor,
  MigrationPack, ModMigrationReport, MigrationItem, ModMigrationResult,
  ModCompareReport, CompareInstallRequest,
  CustomPackIDCheck, PackFolder, ServerFolder,
  MinecraftDefaults, PackOptionsView, KeyBindLabel,
  ExportCandidate, ExportPackRequest, ExportPackResult,
  DuplicatePackRequest, DuplicatePackResult, DuplicatePackIDCheck,
  GameLanguage,
  AnalyticsSummary,
  MigrationScanResult, MigrateStatus, MigrateImportRequest, MigrateImportResult,
  DBHealth, ShortcutOptions, ModListExportOptions, LauncherErrorEntry,
  HealthCheckReport, UIState,
  BrowserCollection, CollectionItemVersion, CollectionInstallPlanItem, TempModInfo, SearchHistoryItem,
  AutoPackView, WhitelistEntry, PackWikiDoc,
  SocialState, SocialInvite, SocialPrivacy, SocialBlockedAccount, SocialPeerProfile, SocialFriendProfile, SocialProfileComments, SocialProfileVisibility, SocialUserHit, SocialChatPage, SocialNotifyPayload, ChatMuteState,
  TwinSettings, TwinsView,
  LocalServer, TempInvite, TempVoiceInfo, TempInviteState,
  RemoteServer, RemoteAccessView, RemoteAuditEntry,
  CloudBadge, CloudKind, WorldBackupConfig, WorldBackupsView, WorldCopyPreview, CloudAccount, CloudStatusView, CloudState,
  CloudPushRequest, CloudPushResult, CloudReviewView, CloudEntry, CloudVersionsView, CloudDiffView, CloudFileDiffView, PackSandboxState, CloudUsage, CloudWorldCopy,
} from './types'

// Усі виклики бекенду йдуть через Bridge.Invoke(method, argsJson).
async function call(method: string, ...args: unknown[]): Promise<any> {
  const argsJson = JSON.stringify(args)
  const resultJson: string = await Call.ByName('main.Bridge.Invoke', method, argsJson)
  const parsed = JSON.parse(resultJson)
  if (!parsed.ok) {
    const err = new Error(parsed.error ?? `Bridge.Invoke(${method}) failed`)
    if (/^(StartP2P|P2PHostStart|P2PStart|EnsureP2P|Share|Remote)/.test(method) &&
        /timeout|timed out|deadline|network|connection|dial tcp|no such host|мереж|з'єднан|з’єднан/i.test(err.message)) {
      window.dispatchEvent(new CustomEvent('p2p-network-failure'))
    }
    const skipAutolog = new Set([
      'RemoteStartServer', 'RemoteStopServer', 'RemoteSetP2P', 'RemoteOpenConsole', 'RemoteConsoleExec', 'RemoteCloseConsole',
      'GetConnectionState', 'CheckConnection', 'GetNewShaurmaCapes',
      'GetFriendsState', 'RefreshFriends', 'SendFriendInvite', 'SendFriendInviteByHandle', 'SetShaurmaHandle', 'SetShaurmaProfileStyle', 'RespondFriendInvite', 'ListSentFriendInvites', 'RemoveFriend', 'SetFriendsPrivacy', 'GetFriendProfile', 'GetProfileComments', 'PostProfileComment', 'DeleteProfileComment', 'ReactProfileComment', 'GetProfileVisibility', 'SetProfileVisibility', 'GetMutualVisibility', 'SetMutualVisibility',
    ])
    if (method !== 'AppendLauncherError' && !skipAutolog.has(method)) {
      App.AppendLauncherError(method, err.message, '').catch(() => {})
    }
    throw err
  }
  return parsed.result
}

// withCallTimeout — «сторожовий таймер» навколо виклику App.*.
export function withCallTimeout<T>(p: Promise<T>, ms: number, message = `timeout after ${ms}ms`): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(message)), ms)
    p.then(
      v => { clearTimeout(timer); resolve(v) },
      e => { clearTimeout(timer); reject(e) },
    )
  })
}

// Підсумок кроку входу (Google / Microsoft).
export interface SignInResult {
  status: 'signed_in' | 'need_nick' | 'device_limit'
  provider: 'google' | 'microsoft'
  nickname?: string
  licensed: boolean
  existing: boolean
  noLicense?: 'no_license' | 'no_xbox' | ''
  devices?: DeviceChoice[]
  maxDevices?: number
}
// Пристрій у списку «кого вилучити» при досягнутому ліміті (без IP).
export interface DeviceChoice { id: string; name: string; clientName: string; os: string; lastSeenAt: number; country: string }
// Пристрій акаунта (екран «Пристрої»).
export interface ShaurmaDevice {
  id: string; name: string
  clientKind: 'launcher' | 'browser' | 'unknown' | ''
  clientName: string; clientVersion: string; os: string
  createdAt: number; lastSeenAt: number
  createdIp: string; lastIp: string; createdCountry: string; lastCountry: string
  status: 'active' | 'revoked'; revokedAt: number; revokeReason: string
  current: boolean; online: boolean
}
export interface ShaurmaDeviceList { devices: ShaurmaDevice[]; current: string; max: number; restoreUntil: number }
export interface ShaurmaRevokeOthers { revoked: number; restoreUntil: number }
export interface ShaurmaAuditEvent { id: number; deviceId: string; actorId: string; event: string; detail: string; ip: string; country: string; at: number }
export interface NickCheckResult { available: boolean; reason?: string; message?: string }

// Типізований доступ до Go-бекенду (main.App).
export interface P2PNetworkReport {
  supported: boolean
  configured: boolean
  blocked: boolean
  policyRestricted: boolean
  control: 'ok' | 'dns' | 'server' | 'unreachable'
}

export const App = {
  DiagnoseP2PNetwork: (): Promise<P2PNetworkReport> => call('DiagnoseP2PNetwork'),
  RepairP2PNetwork: (): Promise<P2PNetworkReport> => call('RepairP2PNetwork'),
  OpenWindowsFirewallApps: (): Promise<void> => call('OpenWindowsFirewallApps'),
  AwaitMSLogin: (): Promise<SignInResult> => call('AwaitMSLogin'),
  SignInGoogle: (): Promise<SignInResult> => call('SignInGoogle'),
  CompleteSignIn: (nickname: string): Promise<SignInResult> => call('CompleteSignIn', nickname),
  CancelSignIn: (): Promise<void> => call('CancelSignIn'),
  CheckShaurmaNick: (nickname: string): Promise<NickCheckResult> => call('CheckShaurmaNick', nickname),
  BrowseFolder: (): Promise<string> => call('BrowseFolder'),
  BrowseFontFile: (): Promise<string> => call('BrowseFontFile'),
  ListFonts: (): Promise<FontFile[]> => call('ListFonts'),
  GetFontsDir: (): Promise<string> => call('FontsDir'),
  OpenFontsFolder: (): Promise<void> => call('OpenFontsFolder'),
  OpenComponentsFolder: (): Promise<void> => call('OpenComponentsFolder'),
  OpenCacheFolder: (): Promise<void> => call('OpenCacheFolder'),
  OpenLogsFolder: (): Promise<void> => call('OpenLogsFolder'),
  BrowseLanguageFile: (): Promise<string> => call('BrowseLanguageFile'),
  LoadLanguageFile: (path: string): Promise<string> => call('LoadLanguageFile', path),
  ExportLanguageFile: (defaultName: string, content: string): Promise<string> => call('ExportLanguageFile', defaultName, content),
  CancelMSLogin: (): Promise<void> => call('CancelMSLogin'),
  CheckUpdate: (): Promise<UpdateInfo> => call('CheckUpdate'),
  UpdateNow: (): Promise<void> => call('UpdateNow'),
  GetLauncherUpdate: (): Promise<LauncherUpdateView> => call('GetLauncherUpdate'),
  DownloadLauncherUpdate: (): Promise<void> => call('DownloadLauncherUpdate'),
  GetLauncherNotes: (version: string): Promise<string> => call('GetLauncherNotes', version),
  ClearCache: (): Promise<void> => call('ClearCache'),
  CompleteSetup: (s: Settings): Promise<void> => call('CompleteSetup', s),
  DetectJava: (): Promise<string> => call('DetectJava'),
  InspectJava: (path: string, mcVersion: string): Promise<import('./types').JavaCheck> => call('InspectJava', path, mcVersion),
  BrowseJavaExe: (): Promise<string> => call('BrowseJavaExe'),
  GetShaurmaCapes: (): Promise<import('./types').ShaurmaCapes> => call('GetShaurmaCapes'),
  GetShaurmaCapesFor: (accountId: string): Promise<import('./types').ShaurmaCapes> => call('GetShaurmaCapesFor', accountId),
  SelectShaurmaCapeFor: (accountId: string, source: string, capeId: string): Promise<void> => call('SelectShaurmaCapeFor', accountId, source, capeId),
  RedeemShaurmaCapeFor: (accountId: string, code: string): Promise<import('./types').CapeRedeemResult> => call('RedeemShaurmaCapeFor', accountId, code),
  ExportWardrobeSkinPNG: (dataUrl: string, name: string): Promise<string> => call('ExportWardrobeSkinPNG', dataUrl, name),
  SelectShaurmaCape: (source: string, capeId: string): Promise<void> => call('SelectShaurmaCape', source, capeId),
  GetNewShaurmaCapes: (): Promise<import('./types').ShaurmaCape[]> => call('GetNewShaurmaCapes').then((v) => v ?? []),
  MarkShaurmaCapesSeen: (ids: string[]): Promise<void> => call('MarkShaurmaCapesSeen', ids),
  RedeemShaurmaCape: (code: string): Promise<import('./types').CapeRedeemResult> => call('RedeemShaurmaCape', code),
  SetWardrobePresetCape: (accountId: string, presetId: string, system: string, shaurmaCapeId: string): Promise<import('./types').SkinPreset> =>
    call('SetWardrobePresetCape', accountId, presetId, system, shaurmaCapeId),
  DownloadPack: (id: string): Promise<void> => call('DownloadPack', id),
  PauseDownload: (packID: string): Promise<void> => call('PauseDownload', packID),
  CancelDownload: (packID: string): Promise<void> => call('CancelDownload', packID),
  ConfirmQuitWhileSyncing: (): Promise<void> => call('ConfirmQuitWhileSyncing'),
  NotifyOS: (title: string, message: string): Promise<void> => call('NotifyOS', title, message),
  DeletePack: (id: string): Promise<void> => call('DeletePack', id),
  EnsureAutoVersionPacks: (vanillaIconDataURL: string, snapshotIconDataURL: string, force: boolean): Promise<AutoPackView[]> =>
    call('EnsureAutoVersionPacks', vanillaIconDataURL, snapshotIconDataURL, force),
  GetAutoPacks: (): Promise<AutoPackView[]> => call('GetAutoPacks'),
  SetAutoPackEnabled: (kind: string, enabled: boolean, iconDataURL: string): Promise<void> => call('SetAutoPackEnabled', kind, enabled, iconDataURL),
  RefreshAutoPackFiles: (packId: string): Promise<void> => call('RefreshAutoPackFiles', packId),
  CreateDesktopShortcut: (packID: string): Promise<DesktopShortcut> => call('CreateDesktopShortcut', packID),
  CreateShortcut: (packID: string, opts: ShortcutOptions): Promise<DesktopShortcut> =>
    call('CreateShortcut', packID, opts),
  RemoveDesktopShortcut: (packID: string): Promise<void> => call('RemoveDesktopShortcut', packID),
  HasDesktopShortcut: (packID: string): Promise<boolean> => call('HasDesktopShortcut', packID),
  GetDesktopShortcut: (packID: string): Promise<DesktopShortcut> => call('GetDesktopShortcut', packID),
  GetAllShortcuts: (): Promise<DesktopShortcut[]> => call('GetAllShortcuts'),
  OpenFolder: (path: string): Promise<void> => call('OpenFolder', path),
  ExportModList: (packID: string, opts: ModListExportOptions): Promise<string> =>
    call('ExportModList', packID, opts),
  TakePendingShortcutLaunch: (): Promise<PendingShortcutLaunch> => call('TakePendingShortcutLaunch'),
  TakeShortcutLaunchInfo: (): Promise<ShortcutWindowInfo> => call('TakeShortcutLaunchInfo'),
  ShortcutWindowReady: (): Promise<void> => call('ShortcutWindowReady'),
  SetShortcutWindowInfo: (info: ShortcutWindowInfo): Promise<void> => call('SetShortcutWindowInfo', info),
  ShortcutWindowEscalate: (): Promise<void> => call('ShortcutWindowEscalate'),
  ShortcutWindowCancel: (): Promise<void> => call('ShortcutWindowCancel'),
  GetAccountHead: (uuid: string, username: string, isLicensed: boolean): Promise<string> => call('GetAccountHead', uuid, username, isLicensed),
  GetAccounts: (): Promise<Account[]> => call('GetAccounts'),
  GetAppDir: (): Promise<string> => call('GetAppDir'),
  GetConsolePage: (id: string, offset: number, limit: number, level: string, query: string, after: number): Promise<import('./launch/consolePage').ConsolePage> => call('GetConsolePage', id, offset, limit, level, query, after),
  GetServerConsolePage: (id: string, offset: number, limit: number, level: string, query: string, after: number): Promise<import('./launch/consolePage').ConsolePage> => call('GetServerConsolePage', id, offset, limit, level, query, after),
  GetConsoleSnapshot: (buildID: string): Promise<ConsoleLine[]> => call('GetConsoleSnapshot', buildID),
  ClearConsoleBuffer: (buildID: string): Promise<void> => call('ClearConsoleBuffer', buildID),
  GetConsoleContext: (instanceID: string): Promise<ConsoleContext> => call('GetConsoleContext', instanceID),
  AnalyzeCrash: (instanceID: string): Promise<AIDiagnosis> => call('AnalyzeCrash', instanceID),
  ApplyAIFix: (instanceID: string, action: AIRecommendedAction): Promise<AIFixResult> => call('ApplyAIFix', instanceID, action),
  SetConsoleRAM: (instanceID: string, ramMB: number): Promise<void> => call('SetConsoleRAM', instanceID, ramMB),
  UploadConsoleLog: (text: string): Promise<string> => call('UploadConsoleLog', text),
  SaveConsoleLog: (text: string): Promise<string> => call('SaveConsoleLog', text),
  RevealPath: (path: string): Promise<void> => call('RevealPath', path),
  OpenInstancesFolder: (): Promise<void> => call('OpenInstancesFolder'),
  ShowConsoleWindow: (): Promise<void> => call('ShowConsoleWindow'),
  ShowConsoleWindowFor: (buildID: string): Promise<void> => call('ShowConsoleWindowFor', buildID),
  HideConsoleWindow: (): Promise<void> => call('HideConsoleWindow'),
  HideConsoleWindowFor: (buildID: string): Promise<void> => call('HideConsoleWindowFor', buildID),
  ToggleConsoleWindow: (): Promise<void> => call('ToggleConsoleWindow'),
  ToggleConsoleWindowFor: (buildID: string): Promise<void> => call('ToggleConsoleWindowFor', buildID),
  IsConsoleWindowOpen: (): Promise<boolean> => call('IsConsoleWindowOpen'),
  IsConsoleWindowOpenFor: (buildID: string): Promise<boolean> => call('IsConsoleWindowOpen', buildID),
  OpenPackConsole: (packID: string): Promise<void> => call('OpenPackConsole', packID),
  SelectActivePack: (packID: string): Promise<void> => call('SelectActivePack', packID),
  GetMods: (instanceID: string): Promise<ModEntry[]> => call('GetMods', instanceID),
  ToggleMod: (instanceID: string, fileName: string, enabled: boolean): Promise<void> => call('ToggleMod', instanceID, fileName, enabled),
  CountContent: (packID: string, contentDir: string): Promise<number> => call('CountContent', packID, contentDir),
  ScanModsFull: (packID: string): Promise<ModEntry[]> => call('ScanModsFull', packID),
  GetPackHashedCount: (packID: string): Promise<number> => call('GetPackHashedCount', packID),
  ScanModsWithCachedUpdates: (packID: string, mcVersion: string, loader: string): Promise<ModEntry[]> =>
    call('ScanModsWithCachedUpdates', packID, mcVersion, loader),
  VerifyIncompatibleMods: (packID: string, mcVersion: string, loader: string): Promise<ModEntry[]> =>
    call('VerifyIncompatibleMods', packID, mcVersion, loader),
  CheckModUpdates: (packID: string, mcVersion: string, loader: string): Promise<ModEntry[]> => call('CheckModUpdates', packID, mcVersion, loader),
  RefreshModUpdates: (packID: string, mcVersion: string, loader: string): Promise<ModEntry[]> =>
    call('RefreshModUpdates', packID, mcVersion, loader),
  GetModIcons: (packID: string, fileNames: string[]): Promise<Record<string, string>> =>
    call('GetModIcons', packID, fileNames),
  GetModIconBase: (): Promise<string> => call('GetModIconBase'),
  UIReady: (): Promise<void> => call('UIReady'),
  GetModVersions: (packID: string, fileName: string, mcVersion: string, loader: string): Promise<ModVersionOption[]> =>
    call('GetModVersions', packID, fileName, mcVersion, loader),
  InstallModVersion: (packID: string, fileName: string, opt: ModVersionOption): Promise<void> => call('InstallModVersion', packID, fileName, opt),
  GetModPageLink: (packID: string, fileName: string, mcVersion: string, loader: string): Promise<string> =>
    call('GetModPageLink', packID, fileName, mcVersion, loader),
  GetModProjectRef: (packID: string, fileName: string, mcVersion: string, loader: string): Promise<{ source: string; projectId: string }> =>
    call('GetModProjectRef', packID, fileName, mcVersion, loader),
  GetSuggestedMods: (packID: string, mcVersion: string, loader: string): Promise<SuggestedMod[]> =>
    call('GetSuggestedMods', packID, mcVersion, loader),
  InstallSuggestedMod: (packID: string, depID: string, mcVersion: string, loader: string): Promise<DependencyResult> =>
    call('InstallSuggestedMod', packID, depID, mcVersion, loader),
  UpdateAllMods: (packID: string, mcVersion: string, loader: string, backup: boolean): Promise<ModUpdateResult> => call('UpdateAllMods', packID, mcVersion, loader, backup),
  UpdateOneMod: (packID: string, mod: ModEntry, backup: boolean): Promise<void> => call('UpdateOneMod', packID, mod, backup),
  ListModBackups: (packID: string): Promise<ModBackupEntry[]> => call('ListModBackups', packID),
  RestoreModBackup: (packID: string, entry: ModBackupEntry): Promise<void> => call('RestoreModBackup', packID, entry),
  DeleteMod: (packID: string, fileName: string): Promise<void> => call('DeleteMod', packID, fileName),
  FindDuplicateMods: (packID: string): Promise<DuplicateModGroup[]> => call('FindDuplicateMods', packID),
  CheckPreLaunchModIssues: (packID: string): Promise<PreLaunchModIssues> => call('CheckPreLaunchModIssues', packID),
  GetMigrationPacks: (excludePackId: string): Promise<MigrationPack[]> => call('GetMigrationPacks', excludePackId),
  AnalyzeModMigration: (sourcePackId: string, targetPackId: string, targetMcVersion: string, targetLoader: string): Promise<ModMigrationReport> =>
    call('AnalyzeModMigration', sourcePackId, targetPackId, targetMcVersion, targetLoader),
  AnalyzeModPort: (sourcePackId: string, targetId: string): Promise<ModMigrationReport> =>
    call('AnalyzeModPort', sourcePackId, targetId),
  CancelModMigrationAnalysis: (packId: string): Promise<void> => call('CancelModMigrationAnalysis', packId),
  MigrateMods: (targetPackId: string, items: MigrationItem[]): Promise<ModMigrationResult> =>
    call('MigrateMods', targetPackId, items),
  StartModMigration: (targetPackId: string, items: MigrationItem[]): Promise<string> =>
    call('StartModMigration', targetPackId, items),
  CompareModPacks: (leftPackId: string, rightPackId: string): Promise<ModCompareReport> =>
    call('CompareModPacks', leftPackId, rightPackId),
  InstallCompareMod: (req: CompareInstallRequest): Promise<void> =>
    call('InstallCompareMod', req),
  CheckCustomPackID: (name: string): Promise<CustomPackIDCheck> =>
    call('CheckCustomPackID', name),
  CheckCustomPackIDChange: (oldID: string, newID: string): Promise<CustomPackIDCheck> =>
    call('CheckCustomPackIDChange', oldID, newID),
  ChangeCustomPackID: (oldID: string, newID: string): Promise<CustomPack> =>
    call('ChangeCustomPackID', oldID, newID),
  GetLaunchWarnings: (packID: string): Promise<LaunchWarnings> => call('GetLaunchWarnings', packID),
  GetControllerOffer: (packID: string): Promise<ControllerOffer> => call('GetControllerOffer', packID),
  DismissPackWarning: (packID: string, kind: string): Promise<void> => call('DismissPackWarning', packID, kind),
  SetPackRAM: (packID: string, ramMB: number): Promise<void> => call('SetPackRAM', packID, ramMB),
  OpenModsFolder: (packID: string): Promise<void> => call('OpenModsFolder', packID),
  RevealModFile: (packID: string, fileName: string): Promise<void> => call('RevealModFile', packID, fileName),
  PickModFiles: (): Promise<string[]> => call('PickModFiles'),
  ImportModFiles: (packID: string, paths: string[]): Promise<ModImportResult> => call('ImportModFiles', packID, paths),
  GetModSources: (packID: string): Promise<ModSourcesView> => call('GetModSources', packID),
  PickModSourceFile: (): Promise<string> => call('PickModSourceFile'),
  PickModSourceFolder: (): Promise<string> => call('PickModSourceFolder'),
  AddModSource: (packID: string, kind: string, path: string): Promise<ModSourcesView> => call('AddModSource', packID, kind, path),
  RemoveModSource: (packID: string, sourceID: string): Promise<ModSourcesView> => call('RemoveModSource', packID, sourceID),
  SyncModSources: (packID: string): Promise<{ checked: number; copied: number; restored: number; removed: number; moved: number; deferred: number; missing: any[]; errors: string[] }> => call('SyncModSources', packID),
  RelinkModSource: (packID: string, sourceID: string): Promise<boolean> => call('RelinkModSource', packID, sourceID),
  KeepSourceMods: (packID: string, sourceID: string): Promise<void> => call('KeepSourceMods', packID, sourceID),
  GetSavedModSources: (): Promise<SavedModSource[]> => call('GetSavedModSources'),
  StarModSource: (packID: string, sourceID: string, on: boolean): Promise<ModSourcesView> => call('StarModSource', packID, sourceID, on),
  AddSavedModSource: (packID: string, id: string): Promise<ModSourcesView> => call('AddSavedModSource', packID, id),
  DeleteSavedModSource: (id: string): Promise<void> => call('DeleteSavedModSource', id),
  InspectModFolder: (packID: string, dir: string): Promise<ModFolderFile[]> => call('InspectModFolder', packID, dir),
  GetModSourceFiles: (packID: string, sourceID: string): Promise<ModFolderFile[]> => call('GetModSourceFiles', packID, sourceID),
  AddModFolder: (packID: string, dir: string, skip: string[], extra: string[]): Promise<ModSourcesView> => call('AddModFolder', packID, dir, skip, extra),
  SetModSourceFiles: (packID: string, sourceID: string, skip: string[], extra: string[]): Promise<ModSourcesView> => call('SetModSourceFiles', packID, sourceID, skip, extra),
  CancelPendingMod: (packID: string, fileName: string): Promise<void> => call('CancelPendingMod', packID, fileName),
  TranslateBrowserProject: (source: string, projectId: string, lang: string): Promise<BrowserTranslation> =>
    call('TranslateBrowserProject', source, projectId, lang),
  GetBrowserProjectReview: (source: string, projectId: string, lang: string): Promise<BrowserReview> =>
    call('GetBrowserProjectReview', source, projectId, lang),
  GetBrowserAuthor: (source: string, authorId: string, fallbackName: string): Promise<BrowserAuthor> =>
    call('GetBrowserAuthor', source, authorId, fallbackName),
  GetBrowserAuthorProjects: (source: string, authorId: string): Promise<BrowserEntry[]> =>
    call('GetBrowserAuthorProjects', source, authorId),
  ListPackServers: (packID: string): Promise<InstanceServer[]> => call('ListPackServers', packID),
  ListPinnedServers: (): Promise<PinnedServerView[]> => call('ListPinnedServers'),
  SavePinnedServerOrder: (keys: string[]): Promise<void> => call('SavePinnedServerOrder', keys),
  PingServer: (address: string): Promise<ServerPing> => call('PingServer', address),
  MigrateScan: (): Promise<MigrationScanResult> => call('MigrateScan'),
  MigrateScanFolder: (dir: string): Promise<MigrationScanResult> => call('MigrateScanFolder', dir),
  MigrateStatus: (): Promise<MigrateStatus> => call('MigrateStatus'),
  MigrateDismiss: (): Promise<void> => call('MigrateDismiss'),
  MigrateImport: (req: MigrateImportRequest): Promise<MigrateImportResult> =>
    call('MigrateImport', req),
  MigrateIconDataURL: (path: string): Promise<string> => call('MigrateIconDataURL', path),
  GetDBHealth: (): Promise<DBHealth> => call('GetDBHealth'),
  AddPackServer: (packID: string, name: string, address: string): Promise<void> => call('AddPackServer', packID, name, address),
  AddTempPackServer: (packID: string, name: string, address: string): Promise<void> => call('AddTempPackServer', packID, name, address),
  TempPackServerAddresses: (packID: string): Promise<string[]> => call('TempPackServerAddresses', packID),
  SyncTempPackServers: (): Promise<string[]> => call('SyncTempPackServers'),
  UpdatePackServer: (packID: string, oldAddress: string, newName: string, newAddress: string): Promise<void> => call('UpdatePackServer', packID, oldAddress, newName, newAddress),
  RemovePackServer: (packID: string, address: string): Promise<void> => call('RemovePackServer', packID, address),
  ReorderPackServers: (packID: string, addresses: string[]): Promise<void> => call('ReorderPackServers', packID, addresses),
  TogglePinPackServer: (packID: string, address: string): Promise<void> => call('TogglePinPackServer', packID, address),
  CopyServerToPack: (srcPackID: string, address: string, dstPackID: string): Promise<void> => call('CopyServerToPack', srcPackID, address, dstPackID),
  CopyServersToPack: (srcPackID: string, addresses: string[], dstPackID: string): Promise<ServerCopyResult[]> => call('CopyServersToPack', srcPackID, addresses, dstPackID),
  PingServers: (addresses: string[]): Promise<Record<string, ServerPing>> => call('PingServers', addresses),
  GetIdleTimers: (): Promise<IdleTimerView[]> => call('GetIdleTimers'),
  ExtendIdleTimer: (serverId: string, minutes: number): Promise<IdleTimerView> => call('ExtendIdleTimer', serverId, minutes),
  CancelIdleTimer: (serverId: string): Promise<void> => call('CancelIdleTimer', serverId),
  GetDefaultServers: (): Promise<DefaultServer[]> => call('GetDefaultServers'),
  SetDefaultServers: (list: DefaultServer[]): Promise<void> => call('SetDefaultServers', list),
  ValidateVersionRange: (expr: string): Promise<string> => call('ValidateVersionRange', expr),
  LaunchInstanceOnServer: (instanceID: string, address: string): Promise<void> => call('LaunchInstanceOnServer', instanceID, address),
  GetTwins: (packID: string): Promise<TwinsView> => call('GetTwins', packID),
  SaveTwinSettings: (packID: string, s: TwinSettings): Promise<TwinsView> => call('SaveTwinSettings', packID, s),
  StartTwins: (packID: string): Promise<void> => call('StartTwins', packID),
  StartTwin: (packID: string, num: number): Promise<void> => call('StartTwin', packID, num),
  StopTwins: (packID: string): Promise<void> => call('StopTwins', packID),
  StopTwin: (packID: string, num: number): Promise<void> => call('StopTwin', packID, num),
  RestartTwins: (packID: string): Promise<void> => call('RestartTwins', packID),
  RestartTwin: (packID: string, num: number): Promise<void> => call('RestartTwin', packID, num),
  SetTwinVisible: (packID: string, num: number, visible: boolean): Promise<void> => call('SetTwinVisible', packID, num, visible),
  GetTwinLog: (packID: string, num: number): Promise<ConsoleLine[]> => call('GetTwinLog', packID, num),
  LaunchInstanceShortcut: (instanceID: string, accountId: string, autoJoinServer: string): Promise<void> =>
    call('LaunchInstanceShortcut', instanceID, accountId, autoJoinServer),
  SetConsoleCollapsed: (buildID: string, collapsed: boolean): Promise<void> => call('SetConsoleCollapsed', buildID, collapsed),
  CopyToClipboard: async (text: string): Promise<void> => {
    try {
      await call('CopyToClipboard', text)
    } catch (e) {
      if (!navigator.clipboard?.writeText) throw e
      await navigator.clipboard.writeText(text)
    }
  },
  GetMinecraftDefaults: (): Promise<MinecraftDefaults> => call('GetMinecraftDefaults'),
  SaveMinecraftDefaults: (d: MinecraftDefaults): Promise<void> => call('SaveMinecraftDefaults', d),
  ResetMinecraftDefaults: (): Promise<void> => call('ResetMinecraftDefaults'),
  ImportMinecraftDefaultsFromPack: (packID: string): Promise<MinecraftDefaults> => call('ImportMinecraftDefaultsFromPack', packID),
  GetPackOptions: (packID: string): Promise<PackOptionsView> => call('GetPackOptions', packID),
  SavePackOptions: (packID: string, options: Record<string, string>): Promise<void> => call('SavePackOptions', packID, options),
  GetGameLanguagesForPack: (packID: string): Promise<GameLanguage[]> => call('GetGameLanguagesForPack', packID),
  GetGameLanguages: (mcVersion?: string): Promise<GameLanguage[]> => call('GetGameLanguages', mcVersion ?? ''),
  CopyPackOptionsFromPack: (srcPackID: string, dstPackID: string): Promise<void> => call('CopyPackOptionsFromPack', srcPackID, dstPackID),
  ApplyMinecraftDefaultsToPack: (packID: string): Promise<void> => call('ApplyMinecraftDefaultsToPack', packID),
  GetKeyBindLabels: (packID: string, modBindKeys: string[]): Promise<Record<string, KeyBindLabel>> => call('GetKeyBindLabels', packID, modBindKeys),
  GetBuilds: (): Promise<BuildView[]> => call('GetBuilds'),
  GetFolderPaths: (): Promise<FolderPaths> => call('GetFolderPaths'),
  GetInstanceConfig: (id: string): Promise<InstanceConfig> => call('GetInstanceConfig', id),
  GetJavaStatus: (): Promise<JavaStatus> => call('GetJavaStatus'),
  GetPackIndex: (): Promise<PackIndexEntry[]> => call('GetPackIndex'),
  GetPackAssetThumbnail: (url: string, side: number): Promise<string> => call('GetPackAssetThumbnail', url, side),
  GetPackAsset: (url: string): Promise<string> => call('GetPackAsset', url),
  GetNewsBanner: (): Promise<string> => call('GetNewsBanner'),
  ValidateJvmArgs: (raw: string): Promise<{ arg: string; reason: string }[]> => call('ValidateJvmArgs', raw),
  GetSnapshotBanner: (): Promise<string> => call('GetSnapshotBanner'),
  GetPackWhitelist: (packId: string): Promise<WhitelistEntry[]> => call('GetPackWhitelist', packId),
  GetPackWiki: (packId: string): Promise<PackWikiDoc | null> => call('GetPackWiki', packId),
  GetPlaytime: (): Promise<Record<string, number>> => call('GetPlaytime'),
  GetAnalytics: (accountName: string): Promise<AnalyticsSummary> => call('GetAnalytics', accountName),
  ReorderAccounts: (ids: string[]): Promise<void> => call('ReorderAccounts', ids),
  GetSettings: (): Promise<Settings> => call('GetSettings'),
  GetSettingsSchema: (): Promise<SettingDef[]> => call('GetSettingsSchema'),
  GetPackLayout: (): Promise<{ order: string[]; pinned: string[] }> => call('GetPackLayout'),
  SavePackLayout: (order: string[], pinned: string[]): Promise<void> => call('SavePackLayout', order, pinned),
  GetOpenFolders: (): Promise<string[]> => call('GetOpenFolders'),
  SaveOpenFolders: (ids: string[]): Promise<void> => call('SaveOpenFolders', ids),
  GetPackFolders: (): Promise<PackFolder[]> => call('GetPackFolders'),
  SavePackFolders: (folders: PackFolder[]): Promise<void> => call('SavePackFolders', folders),
  GetServerFolders: (): Promise<ServerFolder[]> => call('GetServerFolders'),
  SaveServerFolders: (folders: ServerFolder[]): Promise<void> => call('SaveServerFolders', folders),
  GetUIState: (): Promise<UIState> => call('GetUIState'),
  SaveUIState: (state: UIState): Promise<void> => call('SaveUIState', state),
  GetSetupProgress: (): Promise<SetupProgress> => call('GetSetupProgress'),
  GetStorageUsage: (): Promise<StorageInfo> => call('GetStorageUsage'),
  GetStoragePacks: (): Promise<StoragePackEntry[]> => call('GetStoragePacks'),
  GetAIAgentStatus: (): Promise<any> => call('GetAIAgentStatus'),
  SetAIAgentEnabled: (enabled: boolean): Promise<any> => call('SetAIAgentEnabled', enabled),
  SetAIAgentAllowWrite: (allow: boolean): Promise<any> => call('SetAIAgentAllowWrite', allow),
  DisconnectAIAgent: (): Promise<any> => call('DisconnectAIAgent'),
  AllowAIAgentAgain: (): Promise<any> => call('AllowAIAgentAgain'),
  RegenerateAIAgentToken: (): Promise<any> => call('RegenerateAIAgentToken'),
  GetAIAgentBuildAuthor: (packID: string): Promise<string> => call('GetAIAgentBuildAuthor', packID),
  GetAIAgentEditSessions: (): Promise<any[]> => call('GetAIAgentEditSessions'),
  DismissAIAgentEdit: (packID: string): Promise<void> => call('DismissAIAgentEdit', packID),
  SetAIAgentPermission: (category: string, allowed: boolean): Promise<any> => call('SetAIAgentPermission', category, allowed),
  SetAIAgentPreset: (preset: string): Promise<any> => call('SetAIAgentPreset', preset),
  SetAIAgentPort: (port: number): Promise<any> => call('SetAIAgentPort', port),
  SetAIAgentLockSeconds: (sec: number): Promise<any> => call('SetAIAgentLockSeconds', sec),
  SetAIAgentEditPolicy: (policy: string): Promise<any> => call('SetAIAgentEditPolicy', policy),
  SetAIAgentAsk: (key: string, ask: boolean): Promise<any> => call('SetAIAgentAsk', key, ask),
  SetAIAgentProtectUserData: (protect: boolean): Promise<any> => call('SetAIAgentProtectUserData', protect),
  SetAIAgentShowIndicator: (show: boolean): Promise<any> => call('SetAIAgentShowIndicator', show),
  SetAIAgentAutoUpdate: (on: boolean): Promise<any> => call('SetAIAgentAutoUpdate', on),
  SetAIAgentMaxClients: (n: number): Promise<any> => call('SetAIAgentMaxClients', n),
  GetAIGameAgentStatus: (): Promise<any> => call('GetAIGameAgentStatus'),
  UpdateAIGameAgent: (): Promise<any> => call('UpdateAIGameAgent'),
  GetAIAgentActivity: (): Promise<any> => call('GetAIAgentActivity'),
  ClearPackLogs: (): Promise<void> => call('ClearPackLogs'),
  ReportUIStall: (kind: string, durationMs: number): Promise<void> => call('ReportUIStall', kind, durationMs),
  AppendLauncherError: (source: string, message: string, detail: string): Promise<void> =>
    call('AppendLauncherError', source, message, detail),
  GetLauncherErrors: (): Promise<LauncherErrorEntry[]> => call('GetLauncherErrors'),
  GetLauncherErrorCount: (): Promise<number> => call('GetLauncherErrorCount'),
  ExportLauncherErrors: (): Promise<string> => call('ExportLauncherErrors'),
  AnalyzeUnusedJava: (): Promise<UnusedJavaInfo> => call('AnalyzeUnusedJava'),
  CleanupUnusedJava: (majors: number[]): Promise<void> => call('CleanupUnusedJava', majors),
  AnalyzeStorageVersions: (): Promise<StorageVersionsInfo> => call('AnalyzeStorageVersions'),
  CleanupUnusedVersions: (ids: string[]): Promise<void> => call('CleanupUnusedVersions', ids),
  AnalyzeOrphanLibraries: (): Promise<StorageLibrariesInfo> => call('AnalyzeOrphanLibraries'),
  CleanupOrphanLibraries: (): Promise<StorageLibrariesInfo> => call('CleanupOrphanLibraries'),
  AnalyzeOrphanAssets: (): Promise<StorageAssetsInfo> => call('AnalyzeOrphanAssets'),
  CleanupOrphanAssets: (): Promise<StorageAssetsInfo> => call('CleanupOrphanAssets'),
  GetStorageSuggestions: (): Promise<StorageSuggestion[]> => call('GetStorageSuggestions'),
  GetSystemInfo: (): Promise<SystemInfo> => call('GetSystemInfo'),
  GetVersion: (): Promise<string> => call('GetVersion'),
  GetPlatform: (): Promise<string> => call('GetPlatform'),
  TestProxyConnection: (): Promise<string> => call('TestProxyConnection'),
  GetProfilerTools: (): Promise<{ visualVM: boolean; jprofiler: boolean }> => call('GetProfilerTools'),
  ProfileGame: (packID: string, tool: string): Promise<void> => call('ProfileGame', packID, tool),
  CheckNetwork: (): Promise<boolean> => call('CheckNetwork'),
  GetWizardDefaults: (): Promise<SetupProgress> => call('GetWizardDefaults'),
  HideToTray: (): Promise<void> => call('HideToTray'),
  MinimizeLauncher: (): Promise<void> => call('MinimizeLauncher'),
  IsFirstRun: (): Promise<boolean> => call('IsFirstRun'),
  IsGameRunning: (): Promise<boolean> => call('IsGameRunning'),
  WasLastExitUserStop: (): Promise<boolean> => call('WasLastExitUserStop'),
  IsShaurmaEdition: (): Promise<boolean> => call('IsShaurmaEdition'),
  GetAccessStatus: (): Promise<any> => call('GetAccessStatus'),
  PickAndActivateAccess: (): Promise<any> => call('PickAndActivateAccess'),
  ActivateAccessFromFile: (path: string): Promise<any> => call('ActivateAccessFromFile', path),
  ActivateAccessFromText: (text: string): Promise<any> => call('ActivateAccessFromText', text),
  UnlinkAccessDevice: (): Promise<any> => call('UnlinkAccessDevice'),
  HasSkinSupport: (): Promise<boolean> => call('HasSkinSupport'),
  LaunchInstance: (id: string): Promise<void> => call('LaunchInstance', id),
  SetLaunchClickAccount: (instanceId: string, accountId: string): Promise<void> => call('SetLaunchClickAccount', instanceId, accountId),
  LoadFontFile: (path: string): Promise<string> => call('LoadFontFile', path),
  LoginPirate: (username: string): Promise<void> => call('LoginPirate', username),
  OpenExternal: (url: string): Promise<void> => call('OpenExternal', url),
  RespondBlockedMods: (packId: string, decision: string, checkedMods: string): Promise<void> => call('RespondBlockedMods', packId, decision, checkedMods),
  OpenPackFolder: (id: string): Promise<void> => call('OpenPackFolder', id),
  ApplyPerformancePreset: (id: string, preset: string): Promise<void> => call('ApplyPerformancePreset', id, preset),
  GetPerformancePreset: (id: string): Promise<boolean> => call('GetPerformancePreset', id),
  CreatePackWorldSnapshot: (id: string): Promise<string> => call('CreatePackWorldSnapshot', id),
  ListPackWorldSnapshots: (id: string): Promise<string[]> => call('ListPackWorldSnapshots', id),
  RestorePackWorldSnapshot: (id: string, snapshot: string): Promise<string[]> => call('RestorePackWorldSnapshot', id, snapshot),
  ListInstanceWorlds: (id: string): Promise<string[]> => call('ListInstanceWorlds', id),
  RemoveAccount: (id: string): Promise<void> => call('RemoveAccount', id),
  RenameOfflineAccount: (oldAccountID: string, newUsername: string): Promise<RenameOfflineAccountResult> =>
    call('RenameOfflineAccount', oldAccountID, newUsername),
  RestoreWindowAfterGame: (): Promise<void> => call('RestoreWindowAfterGame'),
  FocusMainWindow: (): Promise<void> => call('FocusMainWindow'),
  TakePendingFriendLink: (): Promise<string> => call('TakePendingFriendLink'),
  SaveFolderPaths: (instanceDir: string, javaPath: string): Promise<void> => call('SaveFolderPaths', instanceDir, javaPath),
  SaveInstanceConfig: (cfg: InstanceConfig): Promise<void> => call('SaveInstanceConfig', cfg),
  GetBuildSkinRestoreStatus: (buildID: string, accountID: string): Promise<SkinRestoreStatus> => call('GetBuildSkinRestoreStatus', buildID, accountID),
  StartGoogleSkinLogin: (): Promise<string> => call('StartGoogleSkinLogin'),
  AwaitGoogleSkinLogin: (): Promise<SkinAuthStatus> => call('AwaitGoogleSkinLogin'),
  CancelGoogleSkinLogin: (): Promise<void> => call('CancelGoogleSkinLogin'),
  GetSkinAuthStatus: (): Promise<SkinAuthStatus> => call('GetSkinAuthStatus'),
  GetShaurmaAccount: (): Promise<ShaurmaAccountInfo> => call('GetShaurmaAccount'),
  CreateShaurmaAccount: (nickname: string, provider: string): Promise<void> => call('CreateShaurmaAccount', nickname, provider),
  CancelShaurmaLogin: (): Promise<void> => call('CancelShaurmaLogin'),
  SetShaurmaNickname: (nickname: string): Promise<void> => call('SetShaurmaNickname', nickname),
  SetShaurmaHandle: (handle: string): Promise<void> => call('SetShaurmaHandle', handle),
  SetShaurmaProfileStyle: (bio: string, color: string): Promise<void> => call('SetShaurmaProfileStyle', bio, color),
  DeleteShaurmaAccount: (): Promise<void> => call('DeleteShaurmaAccount'),
  GetShaurmaDevices: (): Promise<ShaurmaDeviceList> => call('GetShaurmaDevices'),
  RenameShaurmaDevice: (deviceId: string, name: string): Promise<void> => call('RenameShaurmaDevice', deviceId, name),
  RevokeShaurmaDevice: (deviceId: string, notMe: boolean): Promise<void> => call('RevokeShaurmaDevice', deviceId, notMe),
  RevokeOtherShaurmaDevices: (): Promise<ShaurmaRevokeOthers> => call('RevokeOtherShaurmaDevices'),
  RestoreShaurmaDevices: (): Promise<number> => call('RestoreShaurmaDevices'),
  ShaurmaEmergencyReset: (): Promise<void> => call('ShaurmaEmergencyReset'),
  GetShaurmaAudit: (limit: number): Promise<ShaurmaAuditEvent[]> => call('GetShaurmaAudit', limit),
  ReplaceShaurmaDevice: (deviceId: string): Promise<SignInResult> => call('ReplaceShaurmaDevice', deviceId),
  SyncShaurmaNickname: (): Promise<string> => call('SyncShaurmaNickname'),
  GetShaurmaProfile: (): Promise<ShaurmaProfile> => call('GetShaurmaProfile'),
  GetFriendsState: (): Promise<SocialState> => call('GetFriendsState'),
  GetRemoteAccess: (): Promise<RemoteAccessView> => call('GetRemoteAccess'),
  SetRemoteGrant: (serverId: string, friendId: string, start: boolean, stop: boolean, consoleView: boolean, exec: boolean, network: boolean): Promise<void> =>
    call('SetRemoteGrant', serverId, friendId, start, stop, consoleView, exec, network),
  SetRemoteAllowStopWithPlayers: (serverId: string, v: boolean): Promise<void> => call('SetRemoteAllowStopWithPlayers', serverId, v),
  SetRemoteAllowPrivileged: (serverId: string, v: boolean): Promise<void> => call('SetRemoteAllowPrivileged', serverId, v),
  SetRemotePaused: (v: boolean): Promise<void> => call('SetRemotePaused', v),
  GetRemoteAudit: (serverId: string, limit: number): Promise<RemoteAuditEntry[]> => call('GetRemoteAudit', serverId, limit),
  GetRemoteServers: (): Promise<RemoteServer[]> => call('GetRemoteServers'),
  RemoteStartServer: (ownerId: string, serverId: string): Promise<string> => call('RemoteStartServer', ownerId, serverId),
  RemoteStopServer: (ownerId: string, serverId: string): Promise<string> => call('RemoteStopServer', ownerId, serverId),
  RemoteSetP2P: (ownerId: string, serverId: string, on: boolean): Promise<string> => call('RemoteSetP2P', ownerId, serverId, on),
  RemoteOpenConsole: (ownerId: string, serverId: string): Promise<string> => call('RemoteOpenConsole', ownerId, serverId),
  RemoteConsoleExec: (sid: string, cmd: string): Promise<void> => call('RemoteConsoleExec', sid, cmd),
  RemoteCloseConsole: (sid: string): Promise<void> => call('RemoteCloseConsole', sid),
  RefreshFriends: (): Promise<SocialState> => call('RefreshFriends'),
  SendFriendInvite: (accountId: string): Promise<void> => call('SendFriendInvite', accountId),
  SendFriendInviteByHandle: (handle: string): Promise<void> => call('SendFriendInviteByHandle', handle),
  RespondFriendInvite: (inviteId: string, accept: boolean): Promise<void> => call('RespondFriendInvite', inviteId, accept),
  ListSentFriendInvites: (): Promise<SocialInvite[]> => call('ListSentFriendInvites'),
  RemoveFriend: (accountId: string): Promise<void> => call('RemoveFriend', accountId),
  SetFriendsPrivacy: (p: SocialPrivacy): Promise<void> => call('SetFriendsPrivacy', p),
  GetChatMuteState: (): Promise<ChatMuteState> => call('GetChatMuteState'),
  SearchFriendCandidates: (query: string): Promise<SocialUserHit[]> => call('SearchFriendCandidates', query),
  BlockAccount: (accountID: string): Promise<void> => call('BlockAccount', accountID),
  UnblockAccount: (accountID: string): Promise<void> => call('UnblockAccount', accountID),
  GetBlockedAccounts: (): Promise<SocialBlockedAccount[]> => call('GetBlockedAccounts'),
  GetChatPeerProfile: (accountID: string): Promise<SocialPeerProfile> => call('GetChatPeerProfile', accountID),
  GetFriendProfile: (accountID: string): Promise<SocialFriendProfile> => call('GetFriendProfile', accountID),
  GetProfileComments: (accountID: string): Promise<SocialProfileComments> => call('GetProfileComments', accountID),
  PostProfileComment: (accountID: string, text: string): Promise<void> => call('PostProfileComment', accountID, text),
  DeleteProfileComment: (commentID: number): Promise<void> => call('DeleteProfileComment', commentID),
  ReactProfileComment: (commentID: number, emoji: string): Promise<void> => call('ReactProfileComment', commentID, emoji),
  GetMutualVisibility: (): Promise<SocialProfileVisibility> => call('GetMutualVisibility'),
  SetMutualVisibility: (v: SocialProfileVisibility): Promise<void> => call('SetMutualVisibility', v),
  GetProfileVisibility: (): Promise<SocialProfileVisibility> => call('GetProfileVisibility'),
  SetProfileVisibility: (v: SocialProfileVisibility): Promise<void> => call('SetProfileVisibility', v),
  SetPresenceMode: (mode: 'online' | 'away' | 'dnd' | 'invisible'): Promise<string> => call('SetPresenceMode', mode),
  SetChatMuteAll: (on: boolean): Promise<ChatMuteState> => call('SetChatMuteAll', on),
  SetChatMuteSound: (on: boolean): Promise<ChatMuteState> => call('SetChatMuteSound', on),
  SetChatMuted: (accountID: string, muted: boolean): Promise<ChatMuteState> => call('SetChatMuted', accountID, muted),
  SendChatMessage: (peerAccountId: string, text: string): Promise<string> => call('SendChatMessage', peerAccountId, text),
  GetChatSendState: (clientMessageId: string): Promise<{ status: string; chatId?: string; id?: number; ts?: number; code?: string }> => call('GetChatSendState', clientMessageId),
  RetryChatMessage: (peerAccountId: string, text: string, clientMessageId: string): Promise<string> => call('RetryChatMessage', peerAccountId, text, clientMessageId),
  GetChatHistory: (peerAccountId: string, before: number, limit: number): Promise<SocialChatPage> => call('GetChatHistory', peerAccountId, before, limit),
  GetChatHistoryAfter: (peerAccountId: string, after: number, limit: number): Promise<SocialChatPage> => call('GetChatHistoryAfter', peerAccountId, after, limit),
  EditChatMessage: (peerAccountId: string, messageId: number, text: string): Promise<void> => call('EditChatMessage', peerAccountId, messageId, text),
  DeleteChatMessage: (peerAccountId: string, messageId: number): Promise<void> => call('DeleteChatMessage', peerAccountId, messageId),
  PinChatMessage: (peerAccountId: string, messageId: number): Promise<void> => call('PinChatMessage', peerAccountId, messageId),
  UnpinChatMessage: (peerAccountId: string, messageId: number): Promise<void> => call('UnpinChatMessage', peerAccountId, messageId),
  SendChatMessageReply: (peerAccountId: string, text: string, replyToId: number): Promise<string> => call('SendChatMessageReply', peerAccountId, text, replyToId),
  ReactChatMessage: (peerAccountId: string, messageId: number, emoji: string): Promise<void> => call('ReactChatMessage', peerAccountId, messageId, emoji),
  SetSocialView: (drawerOpen: boolean, peerAccountId: string): Promise<void> => call('SetSocialView', drawerOpen, peerAccountId),
  SendChatTyping: (peerAccountId: string): Promise<void> => call('SendChatTyping', peerAccountId),
  MarkChatRead: (peerAccountId: string, upToMessageId: number): Promise<void> => call('MarkChatRead', peerAccountId, upToMessageId),
  SendChatServerInvite: (peerAccountId: string, serverAddr: string, packId: string, packName: string, ttlMs: number): Promise<void> => call('SendChatServerInvite', peerAccountId, serverAddr, packId, packName, ttlMs),
  ScanLocalServers: (): Promise<LocalServer[]> => call('ScanLocalServers'),
  ProbeLocalServer: (port: number): Promise<LocalServer> => call('ProbeLocalServer', port),
  ListTempInvites: (): Promise<TempInvite[]> => call('ListTempInvites'),
  InviteGroupToWorld: (groupId: string, existingId: string, port: number, udpPort: number): Promise<TempInvite> => call('InviteGroupToWorld', groupId, existingId, port, udpPort),
  CreateTempInvite: (port: number, friendIds: string[], packId: string, packName: string, udpPort = 0): Promise<TempInvite> => call('CreateTempInvite', port, friendIds, packId, packName, udpPort),
  DetectTempVoice: (port: number): Promise<TempVoiceInfo> => call('DetectTempVoice', port),
  SetTempInviteUDP: (id: string, udpPort: number): Promise<TempInvite> => call('SetTempInviteUDP', id, udpPort),
  InviteToTempInvite: (id: string, friendIds: string[]): Promise<TempInvite> => call('InviteToTempInvite', id, friendIds),
  CloseTempInvite: (id: string): Promise<void> => call('CloseTempInvite', id),
  TempInviteStates: (addresses: string[]): Promise<TempInviteState[]> => call('TempInviteStates', addresses),
  JoinTempInvite: (address: string): Promise<void> => call('JoinTempInvite', address),
  ShareStart: (req: ShareStartRequest): Promise<ShareOutView> => call('ShareStart', req),
  GroupRequest: (op: string, fields?: Record<string, unknown>): Promise<any> => call('GroupRequest', op, fields ?? {}),
  GroupSendTyping: (groupId: string): Promise<void> => call('GroupSendTyping', groupId),
  SetWhoCanAddToGroup: (v: 'friends' | 'everyone' | 'nobody'): Promise<void> => call('SetWhoCanAddToGroup', v),
  GroupShareClaim: (groupId: string, messageId: number, senderId: string): Promise<string> => call('GroupShareClaim', groupId, messageId, senderId),
  ShareInviteMore: (id: string, friendIds: string[]): Promise<void> => call('ShareInviteMore', id, friendIds),
  ShareStop: (id: string): Promise<void> => call('ShareStop', id),
  ShareSenderPause: (id: string, accountId: string, paused: boolean): Promise<void> => call('ShareSenderPause', id, accountId, paused),
  ShareRevokeRecipient: (id: string, accountId: string): Promise<void> => call('ShareRevokeRecipient', id, accountId),
  ListShareOut: (): Promise<ShareOutView[]> => call('ListShareOut'),
  ListActivities: (): Promise<ActivityItem[]> => call('ListActivities'),
  ShareAccept: (encoded: string, fromAccountId: string, fromName: string): Promise<ShareInView> => call('ShareAccept', encoded, fromAccountId, fromName),
  SharePause: (sid: string): Promise<void> => call('SharePause', sid),
  ShareResume: (sid: string): Promise<void> => call('ShareResume', sid),
  ShareCancelIn: (sid: string): Promise<void> => call('ShareCancelIn', sid),
  ShareDeviceTag: (): Promise<string> => call('ShareDeviceTag'),
  GetShareServerTree: (serverId: string): Promise<{ items: ExportCandidate[]; required: string[] }> => call('GetShareServerTree', serverId),
  SharePreview: (encoded: string, fromAccountId: string): Promise<SharePreviewView> => call('SharePreview', encoded, fromAccountId),
  ShareDiscard: (sid: string, encoded: string, fromAccountId: string): Promise<void> => call('ShareDiscard', sid, encoded, fromAccountId),
  ListShareIn: (): Promise<ShareInView[]> => call('ListShareIn'),
  ListShareRecoverable: (): Promise<ShareRecoverable[]> => call('ListShareRecoverable'),
  ShareResumeRecovered: (mid: string): Promise<ShareInView> => call('ShareResumeRecovered', mid),
  ShareDiscardRecovered: (mid: string): Promise<void> => call('ShareDiscardRecovered', mid),
  TakeNotifyPopup: (): Promise<SocialNotifyPayload[]> => call('TakeNotifyPopup'),
  FocusNotifyPopup: (): Promise<void> => call('FocusNotifyPopup'),
  SetNotifyPopupSize: (w: number, h: number): Promise<void> => call('SetNotifyPopupSize', w, h),
  OpenChatFromNotification: (peerAccountId: string): Promise<void> => call('OpenChatFromNotification', peerAccountId),
  NotifyEvent: (e: { event: 'download_done' | 'install_failed' | 'action_needed' | 'cape_granted'; title: string; body?: string; sub?: string; packId?: string; ref?: string }): Promise<void> => call('NotifyEvent', e),
  NotifyAction: (action: string, ref: string, accountId: string): Promise<void> => call('NotifyAction', action, ref, accountId),
  LogoutSkinAccount: (): Promise<void> => call('LogoutSkinAccount'),
  CheckSkinNickname: (nickname: string): Promise<NicknameCheckResult> => call('CheckSkinNickname', nickname),
  SetSkinNickname: (nickname: string): Promise<void> => call('SetSkinNickname', nickname),
  SetSocialNickname: (nickname: string): Promise<void> => call('SetSocialNickname', nickname),
  GetSocialIdentity: (): Promise<string> => call('GetSocialIdentity'),
  ReleaseSkinNickname: (): Promise<void> => call('ReleaseSkinNickname'),
  UploadSkin: (pngBase64: string, model: string): Promise<void> => call('UploadSkin', pngBase64, model),
  SaveSettings: (s: Settings): Promise<void> => call('SaveSettings', s),
  SaveWindowPosition: (x: number, y: number): Promise<void> => call('SaveWindowPosition', x, y),
  GetWindowUIState: (): Promise<{ maximised: boolean; fullscreen: boolean }> => call('GetWindowUIState'),
  SaveSetupProgress: (p: SetupProgress): Promise<void> => call('SaveSetupProgress', p),
  SearchContent: (query: string): Promise<BrowserEntry[]> => call('SearchContent', query),
  SetActiveAccount: (id: string): Promise<void> => call('SetActiveAccount', id),
  SetAppDir: (p: string): Promise<void> => call('SetAppDir', p),
  SetFolderPath: (kind: string, p: string): Promise<void> => call('SetFolderPath', kind, p),
  StartMSLogin: (): Promise<string> => call('StartMSLogin'),
  StopGame: (): Promise<void> => call('StopGame'),
  CancelGameInstall: (instanceId: string): Promise<void> => call('CancelGameInstall', instanceId),
  StopInstance: (instanceID: string): Promise<void> => call('StopInstance', instanceID),
  QuitLauncher: (): Promise<void> => call('QuitLauncher'),
  ConfirmQuitActive: (): Promise<void> => call('ConfirmQuitActive'),

  ListServers: (): Promise<ServerView[]> => call('ListServers'),
  GetServer: (id: string): Promise<ServerView> => call('GetServer', id),
  DetectServerCore: (dir: string): Promise<CoreDetectResult> => call('DetectServerCore', dir),
  AddServerFromFolder: (dir: string, name: string, ramMB: number, acceptEula: boolean): Promise<ServerView> =>
    call('AddServerFromFolder', dir, name, ramMB, acceptEula),
  CreateServer: (req: NewServerRequest): Promise<ServerView> => call('CreateServer', req),
  DeleteServer: (id: string): Promise<void> => call('DeleteServer', id),
  SaveServerConfig: (id: string, patch: Partial<ServerConfigPatch>): Promise<ServerView> => call('SaveServerConfig', id, patch),
  ChangeServerCore: (id: string, req: ChangeCoreRequest): Promise<ServerView> => call('ChangeServerCore', id, req),
  CheckServerFolder: (name: string): Promise<ServerFolderCheck> => call('CheckServerFolder', name),
  RenameServerFolder: (id: string, newFolder: string): Promise<ServerView> => call('RenameServerFolder', id, newFolder),
  StartServer: (id: string): Promise<void> => call('StartServer', id),
  StopServer: (id: string, graceful: boolean): Promise<void> => call('StopServer', id, graceful),
  SendServerCommand: (id: string, cmd: string): Promise<void> => call('SendServerCommand', id, cmd),
  GetServerStatus: (id: string): Promise<ServerStatus> => call('GetServerStatus', id),
  GetServerConsoleSnapshot: (id: string): Promise<ConsoleLine[]> => call('GetServerConsoleSnapshot', id),
  OpenServerConsole: (id: string): Promise<void> => call('OpenServerConsole', id),
  ShowServerConsoleWindowFor: (id: string): Promise<void> => call('ShowServerConsoleWindowFor', id),
  HideServerConsoleWindowFor: (id: string): Promise<void> => call('HideServerConsoleWindowFor', id),
  ToggleServerConsoleWindow: (id: string): Promise<void> => call('ToggleServerConsoleWindow', id),
  IsServerConsoleWindowOpen: (id: string): Promise<boolean> => call('IsServerConsoleWindowOpen', id),
  CheckServerPort: (port: number): Promise<CheckPortResult> => call('CheckServerPort', port),
  CheckServerPortForServer: (serverID: string, port: number): Promise<CheckPortResult> =>
    call('CheckServerPortForServer', serverID, port),
  ScanServerFreePort: (preferred: number): Promise<number> => call('ScanServerFreePort', preferred),
  CheckServerRAM: (ramMB: number): Promise<CheckRAMResult> => call('CheckServerRAM', ramMB),
  GetServerLaunchWarnings: (id: string): Promise<ServerPreflight> => call('GetServerLaunchWarnings', id),
  GetServerProperties: (id: string): Promise<PropertiesDoc> => call('GetServerProperties', id),
  SaveServerProperties: (id: string, updates: PropUpdate[]): Promise<void> => call('SaveServerProperties', id, updates),
  SetServerIcon: (id: string, data: string): Promise<string> => call('SetServerIcon', id, data),
  GetServerIconData: (id: string): Promise<string> => call('GetServerIconData', id),
  ResetServerIcon: (id: string): Promise<void> => call('ResetServerIcon', id),
  SetLauncherIcon: (id: string, srcPath: string): Promise<ServerView> => call('SetLauncherIcon', id, srcPath),
  GetLauncherIconData: (id: string): Promise<string> => call('GetLauncherIconData', id),
  ResetLauncherIcon: (id: string): Promise<ServerView> => call('ResetLauncherIcon', id),
  GetServerStats: (id: string): Promise<ServerLiveStats> => call('GetServerStats', id),
  HasRunningServers: (): Promise<boolean> => call('HasRunningServers'),
  StopAllServers: (): Promise<void> => call('StopAllServers'),
  ClaimP2PAddress: (baseName: string, label = ''): Promise<ClaimResult> =>
    call('ClaimP2PAddress', baseName, label),
  ListP2PAddresses: (): Promise<P2PClaimedAddress[]> => call('ListP2PAddresses'),
  SetP2PRejectTexts: (texts: Record<string, string>): Promise<void> => call('SetP2PRejectTexts', texts),
  AssignP2PAddress: (subdomain: string, serverId: string): Promise<void> =>
    call('AssignP2PAddress', subdomain, serverId),
  StartP2PHost: (minecraftPort: string, subdomain: string, udpPort = 0): Promise<P2PHostStatus> =>
    call('StartP2PHost', minecraftPort, subdomain, udpPort),
  StopP2PHost: (subdomain: string): Promise<void> => call('StopP2PHost', subdomain),
  GetP2PHostStatus: (subdomain: string): Promise<P2PHostStatus> => call('GetP2PHostStatus', subdomain),
  ListP2PHosts: (): Promise<P2PHostStatus[]> => call('ListP2PHosts'),
  HostP2PConnections: (subdomain: string): Promise<P2PConnection[]> =>
    call('HostP2PConnections', subdomain),
  SetP2PUDP: (enabled: boolean, voicePort: number): Promise<void> =>
    call('SetP2PUDP', enabled, voicePort),
  GetP2PUDPStatus: (): Promise<P2PUDPStatus> => call('GetP2PUDPStatus'),
  P2PGetVoiceState: (serverId: string, force = false): Promise<P2PVoiceState> =>
    call('P2PGetVoiceState', serverId, force),
  P2PSetVoice: (serverId: string, enabled: boolean, customPort = 0): Promise<P2PVoiceState> =>
    call('P2PSetVoice', serverId, enabled, customPort),
  P2PSetVoiceLimit: (serverId: string, limit: number): Promise<P2PVoiceState> =>
    call('P2PSetVoiceLimit', serverId, limit),
  P2PStartForServer: (serverId: string): Promise<P2PHostStatus> => call('P2PStartForServer', serverId),
  P2PEnsureAuto: (serverId: string): Promise<void> => call('P2PEnsureAuto', serverId),
  GetP2PUDPPref: (serverId: string): Promise<{ found: boolean; enabled: boolean; port: number }> =>
    call('GetP2PUDPPref', serverId),
  SetP2PUDPPref: (serverId: string, enabled: boolean, port: number): Promise<void> =>
    call('SetP2PUDPPref', serverId, enabled, port),
  GetConnectionState: (open: boolean): Promise<import('./types').ConnectionState> => call('GetConnectionState', open),
  CheckConnection: (): Promise<import('./types').ConnectionState> => call('CheckConnection'),
  GetP2PJoinReport: (id: string): Promise<string> => call('GetP2PJoinReport', id),
  ClearP2PJoins: (): Promise<void> => call('ClearP2PJoins'),
  GetP2PStatus: (): Promise<P2PStatus> => call('GetP2PStatus'),
  ReleaseP2PAddress: (subdomain: string): Promise<void> => call('ReleaseP2PAddress', subdomain),
  EnsureP2PGuestService: (): Promise<void> => call('EnsureP2PGuestService'),
  P2PSetAccess: (subdomain: string, access: P2PAccess): Promise<void> => call('P2PSetAccess', subdomain, access),
  P2PRoomAccess: (subdomain: string): Promise<string> => call('P2PRoomAccess', subdomain),
  P2PACL: (address: string): Promise<P2PACLList> => call('P2PACL', address),
  P2PACLApply: (address: string, add: P2PEntry[], remove: P2PEntry[]): Promise<P2PApplyResult> =>
    call('P2PACLApply', address, add, remove),
  P2PCohosts: (address: string): Promise<P2PCohostList> => call('P2PCohosts', address),
  P2PCohostsApply: (address: string, add: P2PEntry[], remove: P2PEntry[]): Promise<P2PApplyResult> =>
    call('P2PCohostsApply', address, add, remove),
  P2PKick: (address: string): Promise<boolean> => call('P2PKick', address),
  P2PShared: (): Promise<P2PSharedRoom[]> => call('P2PShared'),
  P2PHostStartCohost: (minecraftPort: string, address: string, udpPort = 0): Promise<P2PHostStatus> =>
    call('P2PHostStartCohost', minecraftPort, address, udpPort),
  P2PHostStop: (address: string): Promise<void> => call('P2PHostStop', address),
  DeleteServerWithFiles: (id: string): Promise<void> => call('DeleteServerWithFiles', id),
  ListServerMods: (serverID: string): Promise<ModEntry[]> => call('ListServerMods', serverID),
  GetPackServerLinks: (packId: string): Promise<PackServerLink[] | null> => call('GetPackServerLinks', packId),
  GetServerPackLinks: (serverId: string): Promise<PackServerLink[] | null> => call('GetServerPackLinks', serverId),
  SavePackServerLink: (link: PackServerLink): Promise<void> => call('SavePackServerLink', link),
  RemovePackServerLink: (packId: string, serverId: string): Promise<void> => call('RemovePackServerLink', packId, serverId),
  ListServerPlugins: (serverID: string): Promise<ServerPluginInfo[]> => call('ListServerPlugins', serverID),
  ListWorlds: (serverID: string): Promise<WorldInfo[]> => call('ListWorlds', serverID),
  GetServerPlayers: (serverID: string): Promise<ServerPlayer[]> => call('GetServerPlayers', serverID),
  GetServerPlayerPlaytimes: (serverID: string): Promise<ServerPlayerPlaytime[]> => call('GetServerPlayerPlaytimes', serverID),
  GetServerRoster: (serverID: string): Promise<ServerRoster> => call('GetServerRoster', serverID),
  ServerPlayerAction: (serverID: string, action: string, name: string, reason: string): Promise<void> => call('ServerPlayerAction', serverID, action, name, reason),
  PickWorldZip: (): Promise<string> => call('PickWorldZip'),
  PickWorldFolder: (): Promise<string> => call('PickWorldFolder'),
  OpenWorldsFolder: (kind: string, id: string): Promise<void> => call('OpenWorldsFolder', kind, id),
  PreviewWorldImport: (serverID: string, srcPath: string): Promise<WorldImportPreview> => call('PreviewWorldImport', serverID, srcPath),
  PreviewPackWorldImport: (packID: string, srcPath: string): Promise<WorldImportPreview> => call('PreviewPackWorldImport', packID, srcPath),
  ImportPackWorld: (packID: string, srcPath: string, name: string): Promise<WorldInfo> => call('ImportPackWorld', packID, srcPath, name),
  ImportWorld: (serverID: string, srcPath: string, name: string): Promise<WorldInfo> => call('ImportWorld', serverID, srcPath, name),
  SetActiveWorld: (serverID: string, worldName: string): Promise<void> => call('SetActiveWorld', serverID, worldName),
  DiagnoseServerCrash: (serverID: string): Promise<AIDiagnosis> => call('DiagnoseServerCrash', serverID),
  ApplyServerAIFix: (serverID: string, action: AIRecommendedAction): Promise<AIFixResult> => call('ApplyServerAIFix', serverID, action),
  HasCrashReport: (serverID: string): Promise<boolean> => call('HasCrashReport', serverID),
  NetworkGetView: (proxyServerId: string): Promise<NetworkView> => call('NetworkGetView', proxyServerId),
  NetworkSave: (proxyServerId: string, members: NetworkMemberView[]): Promise<void> => call('NetworkSave', proxyServerId, members),
  NetworkStart: (proxyServerId: string): Promise<void> => call('NetworkStart', proxyServerId),
  NetworkStop: (proxyServerId: string): Promise<void> => call('NetworkStop', proxyServerId),
  NetworkSaveSettings: (proxyServerId: string, s: NetworkSettings): Promise<void> => call('NetworkSaveSettings', proxyServerId, s),
  NetworkDiagnose: (proxyServerId: string): Promise<NetworkIssue[] | null> => call('NetworkDiagnose', proxyServerId),
  NetworkIgnoreIssue: (proxyServerId: string, key: string, ignore: boolean): Promise<void> => call('NetworkIgnoreIssue', proxyServerId, key, ignore),
  NetworkRepair: (proxyServerId: string): Promise<void> => call('NetworkRepair', proxyServerId),
  NetworkConfigText: (proxyServerId: string): Promise<string> => call('NetworkConfigText', proxyServerId),
  NetworkSaveRouting: (proxyServerId: string, r: NetworkRouting): Promise<void> => call('NetworkSaveRouting', proxyServerId, r),
  NetworkSend: (proxyServerId: string, player: string, alias: string): Promise<void> => call('NetworkSend', proxyServerId, player, alias),
  NetworkMessage: (proxyServerId: string, text: string): Promise<number> => call('NetworkMessage', proxyServerId, text),
  NetworkCommand: (proxyServerId: string, cmd: string): Promise<number> => call('NetworkCommand', proxyServerId, cmd),
  NetworkRestart: (proxyServerId: string, serverId: string): Promise<void> => call('NetworkRestart', proxyServerId, serverId),
  NetworkClone: (proxyServerId: string, serverId: string, name: string): Promise<ServerView> => call('NetworkClone', proxyServerId, serverId, name),
  NetworkSaveExternal: (proxyServerId: string, list: ExternalServer[]): Promise<void> => call('NetworkSaveExternal', proxyServerId, list),
  DetectNetworkFolder: (dir: string): Promise<NetworkFolderInfo> => call('DetectNetworkFolder', dir),
  ImportNetworkFolder: (dir: string): Promise<NetworkImportResult> => call('ImportNetworkFolder', dir),
  ServerBrowserContext: (serverID: string): Promise<ServerBrowserContextView> => call('ServerBrowserContext', serverID),
  InstallServerBrowserVersion: (serverID: string, source: string, projectID: string, versionID: string, kind: string, replace: boolean): Promise<BrowserInstallResult> =>
    call('InstallServerBrowserVersion', serverID, source, projectID, versionID, kind, replace),
  GetServerMCVersions: (): Promise<MCVersionEntry[]> => call('GetServerMCVersions'),
  GetServerDefaultMCVersion: (): Promise<string> => call('GetServerDefaultMCVersion'),
  GetServerCoreVersions: (core: string, mcVersion: string): Promise<ServerCoreVersionEntry[]> =>
    call('GetServerCoreVersions', core, mcVersion),
  GetServerAvailableCores: (mcVersion: string): Promise<string[]> => call('GetServerAvailableCores', mcVersion),

  GetWardrobePresets: (accountID: string): Promise<SkinPreset[]> => call('GetWardrobePresets', accountID),
  DeleteWardrobePreset: (accountID: string, presetId: string): Promise<void> => call('DeleteWardrobePreset', accountID, presetId),
  ReorderWardrobePresets: (accountID: string, presetIds: string[]): Promise<SkinPreset[]> =>
    call('ReorderWardrobePresets', accountID, presetIds),
  UpdateWardrobePreset: (accountID: string, presetId: string, name: string, slim: boolean, capeUrl: string): Promise<SkinPreset> =>
    call('UpdateWardrobePreset', accountID, presetId, name, slim, capeUrl),
  SaveWardrobeLocalSkin: (accountID: string, name: string, skinPngBase64: string, slim: boolean): Promise<SkinPreset> =>
    call('SaveWardrobeLocalSkin', accountID, name, skinPngBase64, slim),
  UpdateWardrobePresetSkin: (accountID: string, presetId: string, skinPngBase64: string, slim: boolean): Promise<SkinPreset> =>
    call('UpdateWardrobePresetSkin', accountID, presetId, skinPngBase64, slim),
  LookupWardrobePlayer: (nickname: string): Promise<PlayerProfile> => call('LookupWardrobePlayer', nickname),
  CopyWardrobePlayerSkin: (accountID: string, profile: PlayerProfile, includeCape: boolean): Promise<SkinPreset> =>
    call('CopyWardrobePlayerSkin', accountID, profile, includeCape),
  ApplyWardrobePreset: (accountID: string, presetId: string): Promise<void> => call('ApplyWardrobePreset', accountID, presetId),
  GetWardrobeOwnedCapes: (accountID: string): Promise<CapeInfo[]> => call('GetWardrobeOwnedCapes', accountID),
  SetWardrobeActiveCape: (accountID: string, capeId: string): Promise<void> => call('SetWardrobeActiveCape', accountID, capeId),
  GetWardrobeTextureDataURL: (path: string): Promise<string> => call('GetWardrobeTextureDataURL', path),
  GetWardrobeCapeDataURL: (capeUrl: string): Promise<string> => call('GetWardrobeCapeDataURL', capeUrl),
  GetWardrobeRemoteSkinDataURL: (skinUrl: string): Promise<string> => call('GetWardrobeRemoteSkinDataURL', skinUrl),
  GetWardrobeActivePresetID: (accountID: string): Promise<string> => call('GetWardrobeActivePresetID', accountID),
  GetWardrobeActiveLook: (accountID: string): Promise<ActiveLook | null> => call('GetWardrobeActiveLook', accountID),
  GetFriendLook: (nickname: string): Promise<ActiveLook | null> => call('GetFriendLook', nickname),
  SaveWardrobeActiveLookPreset: (accountID: string, name: string): Promise<SkinPreset> =>
    call('SaveWardrobeActiveLookPreset', accountID, name),

  GetCustomPackMCVersions: (): Promise<MCVersionEntry[]> => call('GetCustomPackMCVersions'),
  GetCustomPackLoaderVersions: (loader: string, mcVersion: string): Promise<LoaderVersionEntry[]> =>
    call('GetCustomPackLoaderVersions', loader, mcVersion),
  GetCustomPackLoaderAvailability: (mcVersion: string): Promise<string[]> =>
    call('GetCustomPackLoaderAvailability', mcVersion),
  GetCustomPackDefaultMCVersion: (): Promise<string> => call('GetCustomPackDefaultMCVersion'),
  HasCurseForgeAPIKey: (): Promise<boolean> => call('HasCurseForgeAPIKey'),
  BrowseImageFile: (): Promise<string> => call('BrowseImageFile'),
  BrowseModpackArchive: (): Promise<string> => call('BrowseModpackArchive'),
  CreateCustomPack: (p: CustomPackFormParams): Promise<CustomPack> => call('CreateCustomPack', p),
  UpdateCustomPack: (id: string, p: CustomPackFormParams): Promise<CustomPack> => call('UpdateCustomPack', id, p),
  GetCustomPack: (id: string): Promise<CustomPack> => call('GetCustomPack', id),
  ToggleBlockedModDownloaded: (packId: string, fileName: string, downloaded: boolean): Promise<void> =>
    call('ToggleBlockedModDownloaded', packId, fileName, downloaded),
  RepairPack: (id: string): Promise<void> => call('RepairPack', id),
  ReinstallPack: (id: string): Promise<void> => call('ReinstallPack', id),
  DetectModpackArchive: (archivePath: string): Promise<DetectedPack> => call('DetectModpackArchive', archivePath),
  PreparePackwizImport: (packURL: string): Promise<string> => call('PreparePackwizImport', packURL),
  ImportModpackArchive: (archivePath: string, detected: DetectedPack, name: string, color: string, iconSrcPath: string, icon: string): Promise<CustomPack> =>
    call('ImportModpackArchive', archivePath, detected, name, color, iconSrcPath, icon),
  CancelModpackImport: (packID: string): Promise<void> => call('CancelModpackImport', packID),
  ListExportCandidates: (packId: string): Promise<ExportCandidate[]> => call('ListExportCandidates', packId),
  ListExportFolderCandidates: (packId: string, folder: string): Promise<ExportCandidate[]> =>
    call('ListExportFolderCandidates', packId, folder),
  ExportPack: (req: ExportPackRequest): Promise<ExportPackResult> => call('ExportPack', req),
  BrowseShaurmpackFile: (): Promise<string> => call('BrowseShaurmpackFile'),
  PreviewShaurmpack: (path: string): Promise<ShaurmpackPreview> => call('PreviewShaurmpack', path),
  ImportShaurmpackFile: (path: string, name: string, color: string, iconSrcPath: string, icon: string): Promise<CustomPack> =>
    call('ImportShaurmpackFile', path, name, color, iconSrcPath, icon),
  StartShaurmpackImport: (path: string): Promise<CustomPack> => call('StartShaurmpackImport', path),
  ExportShaurmpack: (req: ExportShaurmpackRequest): Promise<ExportShaurmpackResult> => call('ExportShaurmpack', req),
  PreviewShaurmbundle: (path: string): Promise<ShaurmbundlePreview> => call('PreviewShaurmbundle', path),
  ImportShaurmbundleFile: (path: string, folderId: string): Promise<ShaurmbundleImportResult> =>
    call('ImportShaurmbundleFile', path, folderId),
  ExportShaurmbundle: (req: ExportShaurmbundleRequest): Promise<ExportShaurmbundleResult> => call('ExportShaurmbundle', req),
  TakePendingPackImportFile: (): Promise<string> => call('TakePendingPackImportFile'),
  GetExportSettings: (packId: string): Promise<string> => call('GetExportSettings', packId),
  GetPackExportRules: (packId: string): Promise<import('./packs/rules/packRules').PackRulesView> => call('GetPackExportRules', packId),
  SavePackExportRules: (packId: string, rules: import('./packs/rules/packRules').PackRules): Promise<void> => call('SavePackExportRules', packId, rules),
  GetPackLockedRules: (packId: string): Promise<import('./packs/rules/packRules').LockedRule[]> => call('GetPackLockedRules', packId),
  SetPackLockedRules: (packId: string, ids: string[], off: boolean): Promise<void> => call('SetPackLockedRules', packId, ids, off),
  GetPackFileKeys: (packId: string, file: string): Promise<Record<string, string>> => call('GetPackFileKeys', packId, file),
  SaveExportSettings: (packId: string, data: string): Promise<void> => call('SaveExportSettings', packId, data),

  GetDuplicatePackTree: (packId: string): Promise<ExportCandidate[]> => call('GetDuplicatePackTree', packId),
  CheckDuplicatePackID: (id: string): Promise<DuplicatePackIDCheck> => call('CheckDuplicatePackID', id),
  DuplicatePack: (req: DuplicatePackRequest): Promise<DuplicatePackResult> => call('DuplicatePack', req),
  GetDuplicateSettings: (packId: string): Promise<string> => call('GetDuplicateSettings', packId),
  SaveDuplicateSettings: (packId: string, data: string): Promise<void> => call('SaveDuplicateSettings', packId, data),

  ListPackFiles: (packID: string, relPath: string): Promise<PackDirListing> => call('ListPackFiles', packID, relPath),
  ReadPackTextFile: (packID: string, relPath: string): Promise<PackFileContent> => call('ReadPackTextFile', packID, relPath),
  WritePackTextFile: (packID: string, relPath: string, content: string): Promise<void> => call('WritePackTextFile', packID, relPath, content),
  RenamePackEntry: (packID: string, relPath: string, newName: string): Promise<void> => call('RenamePackEntry', packID, relPath, newName),
  CreatePackFolder: (packID: string, relPath: string, folderName: string): Promise<void> => call('CreatePackFolder', packID, relPath, folderName),
  CreatePackFile: (packID: string, relPath: string, fileName: string): Promise<void> => call('CreatePackFile', packID, relPath, fileName),
  DeletePackEntry: (packID: string, relPath: string): Promise<void> => call('DeletePackEntry', packID, relPath),
  RevealPackFile: (packID: string, relPath: string): Promise<void> => call('RevealPackFile', packID, relPath),
  GetPackFileAsset: (packID: string, relPath: string): Promise<string> => call('GetPackFileAsset', packID, relPath),

  ListServerFiles: (serverID: string, relPath: string): Promise<PackDirListing> => call('ListServerFiles', serverID, relPath),
  ReadServerTextFile: (serverID: string, relPath: string): Promise<PackFileContent> => call('ReadServerTextFile', serverID, relPath),
  WriteServerTextFile: (serverID: string, relPath: string, content: string): Promise<void> => call('WriteServerTextFile', serverID, relPath, content),
  RenameServerEntry: (serverID: string, relPath: string, newName: string): Promise<void> => call('RenameServerEntry', serverID, relPath, newName),
  CreateServerFolder: (serverID: string, relPath: string, folderName: string): Promise<void> => call('CreateServerFolder', serverID, relPath, folderName),
  CreateServerFile: (serverID: string, relPath: string, fileName: string): Promise<void> => call('CreateServerFile', serverID, relPath, fileName),
  DeleteServerEntry: (serverID: string, relPath: string): Promise<void> => call('DeleteServerEntry', serverID, relPath),
  RevealServerFile: (serverID: string, relPath: string): Promise<void> => call('RevealServerFile', serverID, relPath),
  GetServerFileAsset: (serverID: string, relPath: string): Promise<string> => call('GetServerFileAsset', serverID, relPath),

  ListScreenshots: (packID: string): Promise<ScreenshotEntry[]> => call('ListScreenshots', packID),
  ScreenshotsSignature: (packID: string): Promise<string> => call('ScreenshotsSignature', packID),
  GetScreenshotAsset: (packID: string, fileName: string): Promise<string> => call('GetScreenshotAsset', packID, fileName),
  GetScreenshotThumbnail: (packID: string, fileName: string): Promise<string> => call('GetScreenshotThumbnail', packID, fileName),
  RenameScreenshot: (packID: string, fileName: string, newName: string): Promise<void> => call('RenameScreenshot', packID, fileName, newName),
  DeleteScreenshot: (packID: string, fileName: string): Promise<void> => call('DeleteScreenshot', packID, fileName),
  SetScreenshotMeta: (packID: string, fileName: string, title: string, description: string): Promise<void> => call('SetScreenshotMeta', packID, fileName, title, description),
  RevealScreenshot: (packID: string, fileName: string): Promise<void> => call('RevealScreenshot', packID, fileName),
  OpenScreenshotInDefaultApp: (packID: string, fileName: string): Promise<void> => call('OpenScreenshotInDefaultApp', packID, fileName),
  CopyScreenshotPathToClipboard: (packID: string, fileName: string): Promise<void> => call('CopyScreenshotPathToClipboard', packID, fileName),
  CopyScreenshotToClipboard: (packID: string, fileName: string): Promise<void> => call('CopyScreenshotToClipboard', packID, fileName),
  CopyEditedImageToClipboard: (dataURL: string): Promise<void> => call('CopyEditedImageToClipboard', dataURL),
  SaveEditedScreenshot: (packID: string, fileName: string, dataURL: string): Promise<void> => call('SaveEditedScreenshot', packID, fileName, dataURL),
  SaveEditedScreenshotAsCopy: (packID: string, fileName: string, dataURL: string): Promise<string> => call('SaveEditedScreenshotAsCopy', packID, fileName, dataURL),

  GetConsoleAccounts: (buildID: string): Promise<ConsoleAccountInfo[]> => call('GetConsoleAccounts', buildID),
  SwitchConsoleAccount: (accountID: string, buildID: string): Promise<void> => call('SwitchConsoleAccount', accountID, buildID),

  BrowserSearch: (query: string, projectType: string, source: string, mcVersion: string, loader: string, categories: string, sort: string, client: boolean, server: boolean, openSource: boolean, limit: number, offset: number): Promise<BrowserSearchResult> =>
    call('BrowserSearch', query, projectType, source, mcVersion, loader, categories, sort, client, server, openSource, limit, offset),
  BrowserSearchModrinth: (query: string, projectType: string, mcVersion: string, loader: string, categories: string, sort: string, client: boolean, server: boolean, openSource: boolean, limit: number, offset: number, packID: string): Promise<BrowserSearchResult> =>
    call('BrowserSearchModrinth', query, projectType, mcVersion, loader, categories, sort, client, server, openSource, limit, offset, packID),
  BrowserSearchCurseForge: (query: string, projectType: string, mcVersion: string, loader: string, categories: string, sort: string, limit: number, offset: number, packID: string): Promise<BrowserSearchResult> =>
    call('BrowserSearchCurseForge', query, projectType, mcVersion, loader, categories, sort, limit, offset, packID),
  BrowserSearchCurseForgeForServer: (query: string, projectType: string, mcVersion: string, loader: string, categories: string, sort: string, limit: number, offset: number, packID: string): Promise<BrowserSearchResult> =>
    call('BrowserSearchCurseForgeForServer', query, projectType, mcVersion, loader, categories, sort, limit, offset, packID),
  BrowserSearchModrinthFiltered: (query: string, projectType: string, mcVersion: string, loader: string, sort: string, client: boolean, server: boolean, openSource: boolean, limit: number, offset: number, packID: string, filters: BrowserAdvancedFilters): Promise<BrowserSearchResult> =>
    call('BrowserSearchModrinthFiltered', query, projectType, mcVersion, loader, sort, client, server, openSource, limit, offset, packID, filters),
  GetBrowserProjectDetail: (source: string, projectId: string): Promise<BrowserProjectDetail> =>
    call('GetBrowserProjectDetail', source, projectId),
  GetBrowserProjectVersions: (source: string, projectId: string, projectType: string, mcVersion: string, loader: string): Promise<BrowserVersionView[]> =>
    call('GetBrowserProjectVersions', source, projectId, projectType, mcVersion, loader),
  GetBrowserPackVersions: (packId: string, source: string, projectId: string, projectType: string, mcVersion: string, loader: string): Promise<BrowserVersionView[]> =>
    call('GetBrowserPackVersions', packId, source, projectId, projectType, mcVersion, loader),
  GetBrowserVersionSummaries: (source: string, projectId: string, projectType: string, mcVersion: string, loader: string): Promise<BrowserVersionView[]> =>
    call('GetBrowserVersionSummaries', source, projectId, projectType, mcVersion, loader),
  GetBrowserVersionDetail: (source: string, projectId: string, versionId: string): Promise<BrowserVersionDetail> =>
    call('GetBrowserVersionDetail', source, projectId, versionId),
  GetBrowserVersionChangelog: (source: string, projectId: string, versionId: string): Promise<string> =>
    call('GetBrowserVersionChangelog', source, projectId, versionId),
  GetInstalledBrowserModpacks: (): Promise<Record<string, string[]>> => call('GetInstalledBrowserModpacks'),
  ResolveBrowserCurseForgeProject: (projectType: string, slug: string): Promise<string> =>
    call('ResolveBrowserCurseForgeProject', projectType, slug),
  GetBrowserRecommendedVersion: (source: string, projectId: string, projectType: string, mcVersion: string, loader: string): Promise<BrowserVersionView | null> =>
    call('GetBrowserRecommendedVersion', source, projectId, projectType, mcVersion, loader),
  GetBrowserCatalogVersion: (source: string, projectId: string, projectType: string, packId: string, mcVersion: string, loader: string, games: string[], loaders: string[], excludedLoaders: string[]): Promise<BrowserVersionView | null> =>
    call('GetBrowserCatalogVersion', source, projectId, projectType, packId, mcVersion, loader, games, loaders, excludedLoaders),
  GetBrowserCompatiblePacks: (source: string, projectId: string, projectType: string, contentDir: string, versionId?: string): Promise<BrowserCompatiblePack[]> =>
    call('GetBrowserCompatiblePacks', source, projectId, projectType, contentDir, versionId ?? ''),
  GetBrowserServerCompat: (source: string, projectId: string, projectType: string): Promise<BrowserServerCompat> =>
    call('GetBrowserServerCompat', source, projectId, projectType),
  GetBrowserCategories: (projectType: string): Promise<BrowserCategory[]> =>
    call('GetBrowserCategories', projectType),
  GetBrowserGameVersions: (): Promise<BrowserGameVersion[]> =>
    call('GetBrowserGameVersions'),
  GetBrowserLoaders: (): Promise<BrowserLoaderTag[]> =>
    call('GetBrowserLoaders'),
  GetBrowserInstalledMap: (packId: string): Promise<Record<string, BrowserInstalledItem>> =>
    call('GetBrowserInstalledMap', packId),
  GetServerBrowserInstalledMap: (serverId: string): Promise<Record<string, BrowserInstalledItem>> =>
    call('GetServerBrowserInstalledMap', serverId),
  GetBrowserProjectInstalledPacks: (projectId: string): Promise<BrowserInstalledInPack[]> =>
    call('GetBrowserProjectInstalledPacks', projectId),

  IsBookmarked: (source: string, projectId: string): Promise<boolean> =>
    call('IsBookmarked', source, projectId),
  GetBookmarkedKeys: (): Promise<string[]> =>
    call('GetBookmarkedKeys'),
  ToggleBookmark: (entry: BrowserEntry): Promise<boolean> =>
    call('ToggleBookmark', entry),
  GetBookmarkedEntries: (): Promise<BrowserEntry[]> =>
    call('GetBookmarkedEntries'),
  GetCollections: (): Promise<BrowserCollection[]> =>
    call('GetCollections'),
  GetEntryCollectionIDs: (source: string, projectId: string): Promise<string[]> =>
    call('GetEntryCollectionIDs', source, projectId),
  CreateCollection: (name: string, description: string, icon: string, color: string): Promise<BrowserCollection> =>
    call('CreateCollection', name, description, icon, color),
  RenameCollection: (id: string, name: string, description: string, icon: string, color: string): Promise<BrowserCollection> =>
    call('RenameCollection', id, name, description, icon, color),
  DeleteCollection: (id: string): Promise<void> =>
    call('DeleteCollection', id),
  GetCollectionItems: (collectionId: string): Promise<BrowserEntry[]> =>
    call('GetCollectionItems', collectionId),
  GetCollectionVersionInfo: (collectionId: string): Promise<Record<string, CollectionItemVersion>> =>
    call('GetCollectionVersionInfo', collectionId),
  AddToCollection: (collectionId: string, entry: BrowserEntry, versionId: string, versionNumber: string): Promise<void> =>
    call('AddToCollection', collectionId, entry, versionId, versionNumber),
  RemoveFromCollection: (collectionId: string, source: string, projectId: string): Promise<void> =>
    call('RemoveFromCollection', collectionId, source, projectId),
  PlanCollectionInstall: (collectionId: string, packId: string): Promise<CollectionInstallPlanItem[]> =>
    call('PlanCollectionInstall', collectionId, packId),
  InstallCollectionToPack: (collectionId: string, packId: string, skipProjectIds: string[]): Promise<BrowserInstallResult[]> =>
    call('InstallCollectionToPack', collectionId, packId, skipProjectIds),
  PlanCollectionInstallToServer: (collectionId: string, serverId: string): Promise<CollectionInstallPlanItem[]> =>
    call('PlanCollectionInstallToServer', collectionId, serverId),
  InstallCollectionToServer: (collectionId: string, serverId: string, skipProjectIds: string[]): Promise<BrowserInstallResult[]> =>
    call('InstallCollectionToServer', collectionId, serverId, skipProjectIds),

  GetTempMods: (packId: string): Promise<TempModInfo[]> =>
    call('GetTempMods', packId),
  SetModExpiry: (packId: string, fileName: string, expiresAtISO: string, action: string, includeDependencies: boolean): Promise<void> =>
    call('SetModExpiry', packId, fileName, expiresAtISO, action, includeDependencies),
  RemoveModExpiry: (packId: string, fileName: string): Promise<void> =>
    call('RemoveModExpiry', packId, fileName),

  InvalidateBrowserInstalledCache: (packId: string): Promise<void> =>
    call('InvalidateBrowserInstalledCache', packId),

  GetSearchHistory: (): Promise<SearchHistoryItem[]> =>
    call('GetSearchHistory'),
  AddSearchHistory: (query: string, projectType: string, resultCount: number): Promise<void> =>
    call('AddSearchHistory', query, projectType, resultCount),
  RemoveSearchHistoryEntry: (query: string, projectType: string): Promise<void> =>
    call('RemoveSearchHistoryEntry', query, projectType),
  ClearSearchHistory: (): Promise<void> =>
    call('ClearSearchHistory'),

  CheckBrowserModpackInstalled: (source: string, projectId: string): Promise<BrowserModpackInstallCheck> =>
    call('CheckBrowserModpackInstalled', source, projectId),
  CreateBrowserModpack: (source: string, projectId: string, versionId: string, force: boolean): Promise<CustomPack> =>
    call('CreateBrowserModpack', source, projectId, versionId, force),
  DownloadBrowserModpack: (packId: string): Promise<CustomPack> =>
    call('DownloadBrowserModpack', packId),
  InstallBrowserContent: (packId: string, source: string, projectId: string, contentDir: string, replace: boolean): Promise<BrowserInstallResult> =>
    call('InstallBrowserContent', packId, source, projectId, contentDir, replace),
  InstallBrowserContentVersion: (packId: string, source: string, projectId: string, versionId: string, contentDir: string, replace: boolean): Promise<BrowserInstallResult> =>
    call('InstallBrowserContentVersion', packId, source, projectId, versionId, contentDir, replace),
  InstallDatapackToWorlds: (packId: string, worlds: string[], source: string, projectId: string, versionId: string): Promise<BrowserInstallResult> =>
    call('InstallDatapackToWorlds', packId, worlds, source, projectId, versionId),
  GetPackSourceVersions: (packId: string): Promise<BrowserVersionView[]> => call('GetPackSourceVersions', packId),
  LaunchInstanceInWorld: (packId: string, world: string, accountId: string): Promise<void> => call('LaunchInstanceInWorld', packId, world, accountId),
  GetWorldLaunchLink: (packId: string, world: string): Promise<string> => call('GetWorldLaunchLink', packId, world),
  CreateWorldShortcut: (packId: string, world: string, opts: ShortcutOptions): Promise<DesktopShortcut> => call('CreateWorldShortcut', packId, world, opts),
  GetWorldShortcut: (packId: string, world: string): Promise<DesktopShortcut> => call('GetWorldShortcut', packId, world),
  RemoveWorldShortcut: (packId: string, world: string): Promise<void> => call('RemoveWorldShortcut', packId, world),
  TakeLaunchLink: (): Promise<LaunchLink | null> => call('TakeLaunchLink'),
  GetSyncGroups: (): Promise<SyncGroup[]> => call('GetSyncGroups'),
  SaveSyncGroups: (groups: SyncGroup[], sourcePack: string): Promise<SyncGroup[]> => call('SaveSyncGroups', groups, sourcePack),
  GetSyncHistory: (groupId: string): Promise<SyncEntry[]> => call('GetSyncHistory', groupId),
  UndoSync: (groupId: string, rev: number): Promise<void> => call('UndoSync', groupId, rev),
  GetSyncConfigCandidates: (packIds: string[]): Promise<string[]> => call('GetSyncConfigCandidates', packIds),
  GetModGroups: (packId: string): Promise<ModGroup[]> => call('GetModGroups', packId),
  SaveModGroups: (packId: string, groups: ModGroup[]): Promise<ModGroup[]> => call('SaveModGroups', packId, groups),
  GetHiddenPacks: (): Promise<string[]> => call('GetHiddenPacks'),
  SetPackHidden: (packId: string, hidden: boolean): Promise<void> => call('SetPackHidden', packId, hidden),
  GetPackSizes: (ids: string[]): Promise<Record<string, number>> => call('GetPackSizes', ids),
  GetPackSandbox: (packId: string): Promise<PackSandboxState> => call('GetPackSandbox', packId),
  SetPackSandbox: (packId: string, mode: string): Promise<void> => call('SetPackSandbox', packId, mode),
  CheckModFiles: (paths: string[]): Promise<UnknownResult> => call('CheckModFiles', paths),
  CheckModpackFiles: (archivePath: string): Promise<UnknownResult> => call('CheckModpackFiles', archivePath),
  TrustMods: (files: UnknownFile[]): Promise<void> => call('TrustMods', files),
  UntrustMod: (sha1: string): Promise<void> => call('UntrustMod', sha1),
  GetModTrust: (): Promise<ModTrustView> => call('GetModTrust'),
  PickSandboxFolder: (): Promise<string> => call('PickSandboxFolder'),
  AddTrustedFolder: (): Promise<ModTrustView> => call('AddTrustedFolder'),
  RemoveTrustedFolder: (dir: string): Promise<ModTrustView> => call('RemoveTrustedFolder', dir),
  ListInstalls: (): Promise<InstallJob[]> => call('ListInstalls'),
  RetryInstall: (id: string): Promise<void> => call('RetryInstall', id),
  ClearInstalls: (): Promise<void> => call('ClearInstalls'),
  GetInstallReport: (id: string): Promise<string> => call('GetInstallReport', id),
  GetPackRollback: (packId: string): Promise<{ versionId: string; mcVersion: string; at: string } | null> => call('GetPackRollback', packId),
  RollbackPackUpdate: (packId: string): Promise<CustomPack> => call('RollbackPackUpdate', packId),
  UpdatePackFromSource: (packId: string, versionId: string): Promise<CustomPack> => call('UpdatePackFromSource', packId, versionId),

  ScanContentFiles: (packID: string, contentDir: string): Promise<ContentFileEntry[]> =>
    call('ScanContentFiles', packID, contentDir),
  ToggleContentFile: (packID: string, contentDir: string, fileName: string, enabled: boolean): Promise<void> =>
    call('ToggleContentFile', packID, contentDir, fileName, enabled),
  DeleteContentFile: (packID: string, contentDir: string, fileName: string): Promise<void> =>
    call('DeleteContentFile', packID, contentDir, fileName),
  TransferContentFile: (packID: string, contentDir: string, fileName: string, targetPackID: string, overwrite: boolean): Promise<void> =>
    call('TransferContentFile', packID, contentDir, fileName, targetPackID, overwrite),
  OpenContentFolder: (packID: string, contentDir: string): Promise<void> =>
    call('OpenContentFolder', packID, contentDir),
  RefreshContentUpdates: (packID: string, contentDir: string, mcVersion: string): Promise<ContentFileEntry[]> =>
    call('RefreshContentUpdates', packID, contentDir, mcVersion),
  GetContentVersions: (packID: string, contentDir: string, fileName: string, mcVersion: string): Promise<ModVersionOption[]> =>
    call('GetContentVersions', packID, contentDir, fileName, mcVersion),
  InstallContentVersion: (packID: string, contentDir: string, fileName: string, opt: ModVersionOption): Promise<void> =>
    call('InstallContentVersion', packID, contentDir, fileName, opt),
  GetContentFileLink: (packID: string, contentDir: string, fileName: string, mcVersion: string): Promise<string> =>
    call('GetContentFileLink', packID, contentDir, fileName, mcVersion),
  GetContentProjectRef: (packID: string, contentDir: string, fileName: string, mcVersion: string): Promise<{ source: string; projectId: string }> =>
    call('GetContentProjectRef', packID, contentDir, fileName, mcVersion),
  RunPackHealthCheck: (packID: string): Promise<HealthCheckReport> =>
    call('RunPackHealthCheck', packID),
  DiagnosePack: (packID: string): Promise<RepairReport> => call('DiagnosePack', packID),
  ApplyPackRepairs: (packID: string, fixes: RepairFix[]): Promise<RepairFixResult[]> =>
    call('ApplyPackRepairs', packID, fixes),
  GetRepairIssueKinds: (): Promise<RepairIssueKind[]> => call('GetRepairIssueKinds'),
  GetRepairMuted: (): Promise<string[]> => call('GetRepairMuted'),
  SetRepairMuted: (kinds: string[], muted: boolean): Promise<string[]> => call('SetRepairMuted', kinds, muted),
  GetModDependencyGraph: (packID: string): Promise<ModDependencyGraph> => call('GetModDependencyGraph', packID),
  GetModRemovalImpact: (packID: string, modID: string): Promise<ModRemovalImpact> =>
    call('GetModRemovalImpact', packID, modID),
  GetPackMetrics: (packID: string): Promise<PackMetrics> => call('GetPackMetrics', packID),
  RunHealthCheckFix: (packID: string, actionID: string): Promise<void> =>
    call('RunHealthCheckFix', packID, actionID),

  PickContentFiles: (contentDir: string): Promise<string[]> =>
    call('PickContentFiles', contentDir),
  ImportContentFiles: (packID: string, contentDir: string, paths: string[]): Promise<ModImportResult> =>
    call('ImportContentFiles', packID, contentDir, paths),
  CheckContentInBuilds: (fileName: string, contentDir: string): Promise<Record<string, boolean>> =>
    call('CheckContentInBuilds', fileName, contentDir),
  SmartCopyContentFile: (srcPackID: string, contentDir: string, fileName: string, targetPackID: string, targetMcVersion: string): Promise<void> =>
    call('SmartCopyContentFile', srcPackID, contentDir, fileName, targetPackID, targetMcVersion),

  // Копії світів (збірки та локальні сервери).
  GetWorldBackups: (kind: CloudKind, id: string): Promise<WorldBackupsView> => call('GetWorldBackups', kind, id),
  SetWorldBackupConfig: (kind: CloudKind, id: string, world: string, config: WorldBackupConfig): Promise<void> => call('SetWorldBackupConfig', kind, id, world, config),
  BackupWorldNow: (kind: CloudKind, id: string, world: string): Promise<boolean> => call('BackupWorldNow', kind, id, world),
  ListWorldCopies: (kind: CloudKind, id: string, world: string): Promise<BackupInfo[] | null> => call('ListWorldCopies', kind, id, world),
  InspectWorldCopy: (kind: CloudKind, id: string, world: string, copyID: string): Promise<WorldCopyPreview> => call('InspectWorldCopy', kind, id, world, copyID),
  RestoreWorldCopy: (kind: CloudKind, id: string, world: string, copyID: string, asNewName: string): Promise<{ undoId?: string; newName?: string }> =>
    call('RestoreWorldCopy', kind, id, world, copyID, asNewName),
  DeleteWorldCopy: (kind: CloudKind, id: string, world: string, copyID: string): Promise<void> => call('DeleteWorldCopy', kind, id, world, copyID),
  ExportWorldCopy: (kind: CloudKind, id: string, world: string, copyID: string): Promise<string> => call('ExportWorldCopy', kind, id, world, copyID),
  PickBackupFolder: (): Promise<{ path: string; freeBytes: number }> => call('PickBackupFolder'),
  MoveWorldBackups: (kind: CloudKind, id: string, world: string): Promise<number> => call('MoveWorldBackups', kind, id, world),
  GetBackupDefaultDir: (): Promise<string> => call('GetBackupDefaultDir'),
  SetBackupDefaultDir: (dir: string): Promise<void> => call('SetBackupDefaultDir', dir),

  // Хмара (Google Диск).
  CloudStatus: (): Promise<CloudStatusView> => call('CloudStatus'),
  CloudConnect: (): Promise<CloudAccount> => call('CloudConnect'),
  CloudCancelConnect: (): Promise<void> => call('CloudCancelConnect'),
  CloudDisconnect: (accountID: string): Promise<void> => call('CloudDisconnect', accountID),
  CloudSetAccount: (accountID: string): Promise<void> => call('CloudSetAccount', accountID),
  CloudSetSpeedLimit: (kbs: number): Promise<void> => call('CloudSetSpeedLimit', kbs),
  CloudQuota: (accountID: string): Promise<{ limit: number; used: number }> => call('CloudQuota', accountID),
  CloudScanFolder: (kind: CloudKind, id: string, folder: string): Promise<ExportCandidate[] | null> => call('CloudScanFolder', kind, id, folder),
  CloudPushStart: (list: CloudPushRequest[]): Promise<void> => call('CloudPushStart', list),
  CloudSync: (kind: CloudKind, id: string): Promise<boolean> => call('CloudSync', kind, id),
  CloudCancel: (kind: CloudKind | 'install', id: string): Promise<void> => call('CloudCancel', kind, id),
  CloudCheck: (kind: CloudKind, id: string, online: boolean): Promise<CloudState> => call('CloudCheck', kind, id, online),
  CloudNewer: (kind: CloudKind, id: string): Promise<string> => call('CloudNewer', kind, id),
  CloudBadges: (): Promise<Record<string, CloudBadge> | null> => call('CloudBadges'),
  CloudUnlink: (kind: CloudKind, id: string): Promise<void> => call('CloudUnlink', kind, id),
  CloudReview: (kind: CloudKind, id: string, snapshot: string, restore: boolean): Promise<CloudReviewView> => call('CloudReview', kind, id, snapshot, restore),
  CloudApply: (kind: CloudKind, id: string, snapshot: string, restore: boolean, paths: string[], merge: string[]): Promise<{ undoId?: string; files: number; merge?: boolean }> =>
    call('CloudApply', kind, id, snapshot, restore, paths, merge),
  CloudUndo: (kind: CloudKind, id: string, undoID: string): Promise<void> => call('CloudUndo', kind, id, undoID),
  CloudVersions: (account: string, cloudID: string, kind: CloudKind, id: string): Promise<CloudVersionsView> => call('CloudVersions', account, cloudID, kind, id),
  CloudVersionDiff: (account: string, cloudID: string, snapshot: string, against: string): Promise<CloudDiffView> => call('CloudVersionDiff', account, cloudID, snapshot, against),
  CloudFileDiff: (req: { account: string; cloudId: string; kind: CloudKind; id: string; path: string; old: string; new: string }): Promise<CloudFileDiffView> => call('CloudFileDiff', req),
  CloudUsage: (accountID: string): Promise<CloudUsage> => call('CloudUsage', accountID),
  CloudList: (accountID: string): Promise<CloudEntry[] | null> => call('CloudList', accountID),
  CloudDelete: (accountID: string, cloudID: string): Promise<void> => call('CloudDelete', accountID, cloudID),
  CloudInstall: (account: string, cloudId: string, snapshot: string): Promise<string> => call('CloudInstall', account, cloudId, snapshot),
  CloudExtract: (account: string, cloudId: string): Promise<string> => call('CloudExtract', account, cloudId),
  CloudWorldSend: (kind: CloudKind, id: string, world: string): Promise<void> => call('CloudWorldSend', kind, id, world),
  CloudWorldCopies: (kind: CloudKind, id: string, world: string): Promise<CloudWorldCopy[] | null> => call('CloudWorldCopies', kind, id, world),
  CloudWorldDelete: (kind: CloudKind, id: string, world: string, cloudID: string, snapshot: string): Promise<void> => call('CloudWorldDelete', kind, id, world, cloudID, snapshot),
  CloudWorldSetAccount: (kind: CloudKind, id: string, world: string, account: string): Promise<void> => call('CloudWorldSetAccount', kind, id, world, account),
  // Менеджер світів: карта, правки, блоки, параметри, перенесення.
  DeleteWorld: (req: { kind: CloudKind; id: string; world: string; keepLocal: boolean; account: string }): Promise<void> => call('DeleteWorld', req),
  ListDeletedWorlds: (kind: CloudKind, id: string): Promise<DeletedWorld[]> => call('ListDeletedWorlds', kind, id),
  ListWorldSources: (exceptKind: CloudKind, exceptID: string): Promise<WorldSource[]> => call('ListWorldSources', exceptKind, exceptID),
  CheckWorldCopy: (fromKind: CloudKind, fromID: string, world: string, kind: CloudKind, id: string): Promise<WorldCheck> => call('CheckWorldCopy', fromKind, fromID, world, kind, id),
  CopyWorldTo: (fromKind: CloudKind, fromID: string, world: string, kind: CloudKind, id: string, name: string): Promise<{ name: string }> => call('CopyWorldTo', fromKind, fromID, world, kind, id, name),
  GetCloudOverview: (account: string): Promise<CloudOverview> => call('GetCloudOverview', account),
  CloudItemHistory: (account: string, cloudID: string): Promise<{ id: string; at: string }[]> => call('CloudItemHistory', account, cloudID),
  CloudDeleteVersion: (account: string, cloudID: string, snapshot: string): Promise<void> => call('CloudDeleteVersion', account, cloudID, snapshot),
  CheckCloudWorld: (account: string, cloudID: string, snapshot: string, kind: CloudKind, id: string): Promise<WorldCheck> => call('CheckCloudWorld', account, cloudID, snapshot, kind, id),
  ImportCloudWorld: (account: string, cloudID: string, snapshot: string, kind: CloudKind, id: string, name: string): Promise<{ name: string }> => call('ImportCloudWorld', account, cloudID, snapshot, kind, id, name),
  OpenWorldMap: (kind: CloudKind, id: string, world: string, dim: string): Promise<WorldMapView> => call('OpenWorldMap', kind, id, world, dim),
  GetWorldMapRegion: (kind: CloudKind, id: string, world: string, dim: string, x: number, z: number): Promise<{ structures: MapStructure[]; broken: number }> => call('GetWorldMapRegion', kind, id, world, dim, x, z),
  WorldChunkInfo: (kind: CloudKind, id: string, world: string, dim: string, x: number, z: number): Promise<ChunkInfo> => call('WorldChunkInfo', kind, id, world, dim, x, z),
  SaveWorldPhoto: (req: { kind: CloudKind; id: string; world: string; dim: string; x0: number; z0: number; x1: number; z1: number; scale: number; flat: boolean; cut: boolean; y: number }): Promise<string> => call('SaveWorldPhoto', req),
  CancelWorldPhoto: (kind: CloudKind, id: string, world: string): Promise<void> => call('CancelWorldPhoto', kind, id, world),
  WorldEditChunks: (req: ChunkEdit): Promise<EditResult> => call('WorldEditChunks', req),
  WorldUndoList: (kind: CloudKind, id: string, world: string): Promise<UndoPoint[]> => call('WorldUndoList', kind, id, world),
  WorldUndo: (kind: CloudKind, id: string, world: string, undoID: string, force: boolean): Promise<void> => call('WorldUndo', kind, id, world, undoID, force),
  ScanWorldBlocks: (kind: CloudKind, id: string, world: string, lang: string): Promise<WorldBlocksView> => call('ScanWorldBlocks', kind, id, world, lang),
  CancelWorldBlocks: (kind: CloudKind, id: string, world: string): Promise<void> => call('CancelWorldBlocks', kind, id, world),
  WorldBlockIcons: (kind: CloudKind, id: string, blocks: string[]): Promise<Record<string, string>> => call('WorldBlockIcons', kind, id, blocks),
  WorldBlockChoices: (kind: CloudKind, id: string, query: string, lang: string): Promise<BlockInfo[]> => call('WorldBlockChoices', kind, id, query, lang),
  FindWorldBlock: (kind: CloudKind, id: string, world: string, dim: string, block: string): Promise<{ chunks: FoundChunk[]; total: number }> => call('FindWorldBlock', kind, id, world, dim, block),
  ReplaceWorldBlocks: (req: { kind: CloudKind; id: string; world: string; from: string[]; to: string; dims: string[]; backup: boolean }): Promise<EditResult> => call('ReplaceWorldBlocks', req),
  WorldTexts: (kind: CloudKind, id: string, lang: string): Promise<Record<string, string>> => call('WorldTexts', kind, id, lang),
  GetWorldState: (kind: CloudKind, id: string, world: string): Promise<{ busy: boolean; inside: boolean }> => call('GetWorldState', kind, id, world),
  WorldsInUse: (kind: CloudKind, id: string): Promise<string[]> => call('WorldsInUse', kind, id),
  WorldBiomes: (kind: CloudKind, id: string, world: string, lang: string): Promise<WorldBiome[]> => call('WorldBiomes', kind, id, world, lang),
  WorldPlayers: (kind: CloudKind, id: string, world: string): Promise<MapPlayer[]> => call('WorldPlayers', kind, id, world),
  GetWorldPlayer: (kind: CloudKind, id: string, world: string, file: string): Promise<WorldField[]> => call('GetWorldPlayer', kind, id, world, file),
  SaveWorldPlayer: (kind: CloudKind, id: string, world: string, file: string, name: string, changes: Record<string, string>, backup: boolean): Promise<EditResult> => call('SaveWorldPlayer', kind, id, world, file, name, changes, backup),
  GetWorldInventory: (kind: CloudKind, id: string, world: string, file: string, lang: string): Promise<WorldInventoryView> => call('GetWorldInventory', kind, id, world, file, lang),
  SaveWorldInventory: (req: { kind: CloudKind; id: string; world: string; file: string; name: string; rev: string; layout: Record<string, string>; backup: boolean }): Promise<EditResult> => call('SaveWorldInventory', req),
  DeleteWorldPlayer: (kind: CloudKind, id: string, world: string, file: string, name: string, stats: boolean, backup: boolean): Promise<EditResult> => call('DeleteWorldPlayer', kind, id, world, file, name, stats, backup),
  MoveWorldPlayer: (req: { kind: CloudKind; id: string; world: string; file: string; name: string; dim: string; x: number; z: number }): Promise<{ undoId: string; y: number }> => call('MoveWorldPlayer', req),
  GetWorldSettings: (kind: CloudKind, id: string, world: string): Promise<{ info: WorldInfoDat; fields: WorldField[] }> => call('GetWorldSettings', kind, id, world),
  SaveWorldSettings: (kind: CloudKind, id: string, world: string, changes: Record<string, string>, backup: boolean): Promise<EditResult> => call('SaveWorldSettings', kind, id, world, changes, backup),
  WorldNBTFiles: (kind: CloudKind, id: string, world: string): Promise<DatFile[]> => call('WorldNBTFiles', kind, id, world),
  OpenWorldNBT: (kind: CloudKind, id: string, world: string, path: string): Promise<string> => call('OpenWorldNBT', kind, id, world, path),
  WorldNBTChildren: (session: string, path: string[], offset: number): Promise<NbtNodeData[]> => call('WorldNBTChildren', session, path, offset),
  SetWorldNBT: (session: string, path: string[], value: string): Promise<NbtNodeData> => call('SetWorldNBT', session, path, value),
  RemoveWorldNBT: (session: string, path: string[]): Promise<void> => call('RemoveWorldNBT', session, path),
  AddWorldNBT: (session: string, path: string[], name: string, type: string, value: string): Promise<void> => call('AddWorldNBT', session, path, name, type, value),
  SaveWorldNBT: (session: string, backup: boolean): Promise<EditResult> => call('SaveWorldNBT', session, backup),
  CloseWorldNBT: (session: string): Promise<void> => call('CloseWorldNBT', session),
  StructureIcons: (): Promise<Record<string, string>> => call('StructureIcons'),
  ParseSeed: (text: string): Promise<string> => call('ParseSeed', text),
  SeedVersions: (): Promise<{ name: string; data: number }[]> => call('SeedVersions'),
  SeedSets: (seed: string, ver: number, dim: string): Promise<string[]> => call('SeedSets', seed, ver, dim),
  SeedStructures: (q: SeedQuery): Promise<Record<string, MapStructure[]>> => call('SeedStructures', q),
  SeedNearest: (q: SeedQuery, x: number, z: number): Promise<MapStructure[]> => call('SeedNearest', q, x, z),
  SeedBiomeAt: (q: SeedQuery, x: number, z: number): Promise<string> => call('SeedBiomeAt', q, x, z),
  GetMultiBuild: (id: string): Promise<MultiView> => call('GetMultiBuild', id),
  SetVariantDefault: (root: string, use: 'export' | 'share', id: string): Promise<void> => call('SetVariantDefault', root, use, id),
  SetVariantSidebar: (id: string, on: boolean): Promise<void> => call('SetVariantSidebar', id, on),
  TakeOnce: (id: string, paths: string[]): Promise<number> => call('TakeOnce', id, paths),
  SyncVariant: (id: string): Promise<boolean> => call('SyncVariant', id),
  PreviewVariant: (parent: string): Promise<VariantPreview> => call('PreviewVariant', parent),
  CreateVariant: (req: CreateVariantRequest): Promise<string> => call('CreateVariant', req),
  CopyWorldFrom: (id: string, from: string, world: string): Promise<void> => call('CopyWorldFrom', id, from, world),
  ListVariantWorlds: (id: string): Promise<string[]> => call('ListVariantWorlds', id),
  RenameVariant: (id: string, label: string): Promise<void> => call('RenameVariant', id, label),
  GetVariantRules: (id: string): Promise<InheritRules> => call('GetVariantRules', id),
  PreviewRulesChange: (id: string, rules: InheritRules): Promise<VariantReport> => call('PreviewRulesChange', id, rules),
  UpdateVariantRules: (id: string, rules: InheritRules): Promise<void> => call('UpdateVariantRules', id, rules),
  SkipInheritedMods: (id: string, fileNames: string[]): Promise<void> => call('SkipInheritedMods', id, fileNames),
  SetInheritedMod: (id: string, fileName: string, action: 'off' | 'mine'): Promise<void> => call('SetInheritedMod', id, fileName, action),
  ResolveInheritConflict: (id: string, path: string, take: boolean): Promise<void> => call('ResolveInheritConflict', id, path, take),
  ResolveMissing: (id: string, path: string, restore: boolean): Promise<void> => call('ResolveMissing', id, path, restore),
  ResolveOwnMod: (id: string, path: string, take: boolean): Promise<void> => call('ResolveOwnMod', id, path, take),
  RollbackVariant: (id: string): Promise<void> => call('RollbackVariant', id),
  DetachVariant: (id: string): Promise<void> => call('DetachVariant', id),
  DeleteVariants: (id: string, mode: 'reparent' | 'detach' | 'all'): Promise<void> => call('DeleteVariants', id, mode),
  GetMascots: (): Promise<MascotView> => call('GetMascots'),
  SaveMascotSettings: (s: MascotSettings): Promise<MascotView> => call('SaveMascotSettings', s),
  SaveMascotCharacter: (item: MascotItem, skin: string, cape: string, dropCape: boolean): Promise<MascotView> => call('SaveMascotCharacter', item, skin, cape, dropCape),
  PickMascotFile: (): Promise<string> => call('PickMascotFile'),
  AddMascotFile: (path: string): Promise<MascotView> => call('AddMascotFile', path),
  EditMascot: (item: MascotItem): Promise<MascotView> => call('EditMascot', item),
  DeleteMascot: (id: string): Promise<MascotView> => call('DeleteMascot', id),
  AskMascot: (ask: { name: string; lang: string; mood: string; packs: string[]; talk: { mine: boolean; text: string }[] }): Promise<{ say: string; pack: string }> => call('AskMascot', ask),
  SaveMascotPicture: (dataUrl: string, name: string): Promise<string> => call('SaveMascotPicture', dataUrl, name),
  ListVariantTrash: (): Promise<TrashedVariant[]> => call('ListVariantTrash'),
  RestoreVariant: (key: string): Promise<string> => call('RestoreVariant', key),
  SetSameOptions: (id: string, on: boolean): Promise<void> => call('SetSameOptions', id, on),
  GetConflictDiff: (root: string, path: string): Promise<ConflictRow[]> => call('GetConflictDiff', root, path),
  ResolveConflict: (root: string, path: string, picks: Record<string, string>): Promise<void> => call('ResolveConflict', root, path, picks),
  UndoSharedChange: (root: string, path: string): Promise<void> => call('UndoSharedChange', root, path),
  CloudWorldDownload: (kind: CloudKind, id: string, world: string, cloudID: string, snapshot: string): Promise<BackupInfo> =>
    call('CloudWorldDownload', kind, id, world, cloudID, snapshot),
}

// Підписка на подію бекенду.
export function on(event: string, cb: (data: any) => void): () => void {
  return RtEvents.On(event, (e: { name: string; data: any }) => cb(e.data))
}

// Відправити подію на бекенд.
export function emit(event: string, data?: unknown): void {
  RtEvents.Emit(event, data)
}

export const Application = {
  Quit: (): Promise<void> => RtApp.Quit() as Promise<void>,
  Hide: (): Promise<void> => RtApp.Hide() as Promise<void>,
  Show: (): Promise<void> => RtApp.Show() as Promise<void>,
}

export const Window = {
  Minimise: (): Promise<void> => RtWindow.Minimise() as Promise<void>,
  Maximise: (): Promise<void> => RtWindow.Maximise() as Promise<void>,
  UnMaximise: (): Promise<void> => RtWindow.UnMaximise() as Promise<void>,
  IsMaximised: (): Promise<boolean> => RtWindow.IsMaximised() as Promise<boolean>,
  UnMinimise: (): Promise<void> => RtWindow.UnMinimise() as Promise<void>,
  Hide: (): Promise<void> => RtWindow.Hide() as Promise<void>,
  Show: (): Promise<void> => RtWindow.Show() as Promise<void>,
  SetZoom: (zoom: number): Promise<void> => (RtWindow as any).SetZoom(zoom) as Promise<void>,
  Fullscreen: (): Promise<void> => (RtWindow as any).Fullscreen() as Promise<void>,
  UnFullscreen: (): Promise<void> => (RtWindow as any).UnFullscreen() as Promise<void>,
  IsFullscreen: (): Promise<boolean> => (RtWindow as any).IsFullscreen() as Promise<boolean>,
}
