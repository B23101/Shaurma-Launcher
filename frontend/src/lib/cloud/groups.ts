import { t } from '../i18n.svelte'

interface Row { id: string; name: string; meta?: Record<string, string> }

/** Запис списку хмари: збірка та варіанти її мультизбірки. */
export interface CloudGroup<T> { item: T; variants: T[] }

/** Варіанти складаються під свою головну збірку; без неї в списку варіант стоїть окремо. */
export function groupCloud<T extends Row>(items: T[]): CloudGroup<T>[] {
  const roots = new Set(items.filter((i) => !i.meta?.variantOf).map((i) => i.id))
  const nested = (i: T) => !!i.meta?.variantOf && roots.has(i.meta.variantOf)
  const order = (i: T) => Number(i.meta?.variantOrder ?? 0)
  return items.filter((i) => !nested(i)).map((item) => ({
    item,
    variants: items.filter((v) => nested(v) && v.meta!.variantOf === item.id).sort((a, b) => order(a) - order(b) || a.name.localeCompare(b.name)),
  }))
}

export const variantName = (i: Row): string => i.meta?.variant || i.name

export function originLabel(name: string, variant?: string): string {
  return variant ? t('cloud.variantOf', { name, variant }) : t('cloud.variantOfBase', { name })
}

/** Підпис окремого запису, який виріс із варіанта; "" — звичайна збірка. */
export function originOf(i: Row): string {
  if (i.meta?.origin) return originLabel(i.meta.origin, i.meta.originVariant)
  return i.meta?.variantOf ? originLabel(i.name.split(' · ')[0], i.meta.variant) : ''
}
