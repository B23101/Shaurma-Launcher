import { settingsSections } from './registry'

export { settingsSections, settingsSectionIds, settingsSectionById, normalizeSectionId } from './registry'

export const grpTitleKeys: Record<string, string> = Object.fromEntries(settingsSections.map((s) => [s.id, s.titleKey]))
