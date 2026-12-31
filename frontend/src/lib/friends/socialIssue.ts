import { t } from '../i18n.svelte'

/** Чому друзі недоступні: справжня причина, а якщо її немає — запрошення увійти (fallback). */
export function socialIssue(st: { error?: string } | null | undefined, fallback: string): string {
  const code = st?.error
  if (!code || code === 'not_logged_in') return fallback
  const key = `social.err.${code}`
  const text = t(key)
  return text !== key ? text : t('social.err.unknown')
}
