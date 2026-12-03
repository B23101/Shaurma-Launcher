import { errorText } from '../ui/errors'
import { t } from '../i18n.svelte'

// p2pErr — людський текст помилки P2P.
export function p2pErr(e: unknown): string {
  const raw = errorText(e)
  const m = raw.match(/\s*\[\[limit:([a-z]*):(\d+)\]\]/)
  if (!m) return raw
  const scope = ['account', 'device', 'network'].includes(m[1]) ? m[1] : 'account'
  return t(`servers.p2p.limit.${scope}`, { n: m[2] })
}
