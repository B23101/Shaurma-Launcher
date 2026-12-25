import { t } from '../i18n.svelte'
import type { VariantInfo } from '../types'

export const errText = (e: unknown): string => String((e as any)?.message ?? e)

export const variantLabel = (v: VariantInfo): string => v.label || (v.root ? t('multi.main') : v.name)
