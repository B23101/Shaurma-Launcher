// Вигляд плитки збірки: іконка, лоадер, кнопка запуску й підпис стану.
import { t } from '../i18n.svelte'
import { isGifAsset } from './packAssets.svelte'
import type { Build, BuildStatus, BuildView, LaunchProgress, PackIndexEntry } from '../types'
import { launchStageLabel, downloadStageLabel, downloadStageIcon, downloadStageGlow, launchStageIcon as sharedStageIcon } from '../launch/launchStages'
import fabricIcon from '../../assets/images/fabric_icon.png'
import forgeIcon from '../../assets/images/forge_icon.png'
import neoforgeIcon from '../../assets/images/neoforge_icon.png'
import quiltIcon from '../../assets/images/quilt_icon.png'

export function buildToPack(b: Build): PackIndexEntry {
  return {
    id: b.id, name: b.name, description: b.description,
    mc_version: b.mcVersion, loader_type: b.loaderType, loader_version: b.loaderVersion,
    icon_url: b.iconUrl, background_url: b.backgroundUrl, mrpack_url: b.source,
    updated_at: b.version, tags: b.tags, color: b.color, version: b.version, icon: b.icon,
    server_ip: b.serverIp,
  }
}


// packIconSrc вирішує, який src показувати: для анімованих повертаємо анімований src завжди — паузу виконує AnimatedIcon.
export function packIconSrc(icon: string | undefined): string {
  return icon || ''
}

// Клас кольору кнопки: під час качки — жовта «пауза», на паузі — зелена «продовжити» (як у кнопки «Грати»).
export function glowClass(bv: BuildView, lp?: LaunchProgress | null): string {
  if (lp && !lp.done) {
    if (lp.stage === 'java' || lp.stage === 'loader' || lp.stage === 'starting') return 'glow-red'
    if (lp.stage === 'worker_update') return 'glow-blue'
    return ''
  }
  if (bv.status === 'running') return 'glow-green'
  if (bv.status === 'downloading' || bv.status === 'updating') {
    return downloadStageGlow(bv.progress?.stage)
  }
  return ''
}

// Іконка стадії запуску НА картці (sidebar/тайли): поки збірка встановлює Java/лоадер/файли, кнопка дії зникає і показується «жива».
export function launchStageIcon(stage?: string): { icon: string; cls: string } | null {
  const cls: Record<string, string> = { checking: 'st-check', mod_sources: 'st-update', worker_update: 'st-update', java: 'st-java', loader: 'st-loader' }
  if (!stage || !cls[stage]) return null
  return { icon: sharedStageIcon(stage), cls: cls[stage] }
}

// Іконка стадії синхронізації файлів (downloading/manifest_fetched/ extracting/finalizing) — той самий принцип, що launchStageIcon.
export function syncStageIcon(bv: BuildView): { icon: string; cls: string } | null {
  if (bv.status !== 'downloading' && bv.status !== 'updating') return null
  if (bv.progress?.mode === 'paused') return null
  if (bv.progress?.mode === 'variant') return { icon: 'ti-versions', cls: '' }
  return downloadStageIcon(bv.progress?.stage)
}

// Іконка-IMG конкретного лоадера (для стадії loader): у збірки loader_type, тож показуємо саме її значок (як у формі створення).
export function loaderImgFor(loaderType?: string): string | undefined {
  switch (loaderType) {
    case 'fabric': return fabricIcon
    case 'forge': return forgeIcon
    case 'neoforge': return neoforgeIcon
    case 'quilt': return quiltIcon
    default: return undefined
  }
}

export function spBtnClass(bv: BuildView): string {
  const st = bv.status
  if (st === 'downloading' || st === 'updating') return 'pause'
  return statusBtnClass(st)
}

export function spBtnTitle(bv: BuildView): string {
  const st = bv.status
  if (st === 'downloading' || st === 'updating') {
    if (bv.progress?.mode === 'variant') return t(bv.installed ? 'multi.syncWait' : 'multi.cancelCreate')
    return bv.progress?.mode === 'paused' ? t('pack.resume') : t('pack.pause')
  }
  return statusTitle(st)
}

// Підпис під назвою збірки: під час качки — ЩО саме качається (поточний файл або стадія), під час запуску — стадія, інакше «лоадер · версія».
export function packSubText(bv: BuildView, lp?: LaunchProgress | null): string {
  const st = bv.status
  if (lp && !lp.done) return launchStageLabel(lp.stage)
  if (st === 'updating') {
    if (bv.progress?.mode === 'variant') return t('multi.syncing', { n: bv.progress.percent })
    const stage = bv.progress?.stage
    const cur = bv.progress?.currentFile
    if ((stage === 'extracting' || stage === 'finalizing' || stage === 'manifest_fetched') && cur) {
      return cur
    }
    if (stage === 'extracting' || stage === 'finalizing' || stage === 'manifest_fetched') {
      return downloadStageLabel(stage)
    }
    return t('build.status.updating')
  }
  if (st === 'downloading') {
    if (bv.progress?.mode === 'variant') return t('multi.creating', { n: bv.progress.percent })
    return bv.progress?.currentFile || downloadStageLabel(bv.progress?.stage)
  }
  return `${bv.build.loaderType} · ${bv.build.mcVersion}`
}

export function statusBtnClass(st: BuildStatus): string {
  switch (st) {
    case 'running': return 'stop'
    case 'ready': return 'play'
    case 'needs-update': return 'download'
    case 'not-installed': return 'download'
    default: return 'disabled'
  }
}

export function statusTitle(st: BuildStatus): string {
  switch (st) {
    case 'running': return t('pack.stop')
    case 'ready': return t('pack.play')
    case 'needs-update': return t('pack.update')
    case 'not-installed': return t('pack.download')
    case 'downloading': return t('build.status.downloading')
    case 'updating': return t('build.status.updating')
    default: return ''
  }
}
