
import { normalizeHandle } from './handle'

export interface FriendLink {
  accountId: string
  handle: string
  nickname: string
}

const LINK_HOSTS = ['shaurma-launcher.org', 'shaurma.app']

const ACCOUNT_ID = /^[A-Za-z0-9_-]{6,64}$/

const LINK_RE = new RegExp(
  String.raw`https?://(?:www\.)?(?:` +
    LINK_HOSTS.map((h) => h.replace(/\./g, '\\.')).join('|') +
    String.raw`)/friend/(?:@([A-Za-z0-9_.]{3,32})|([A-Za-z0-9_-]{6,64}))(\?[^\s<>"']*)?`,
  'i'
)

// Формує посилання-запрошення.
export function buildFriendLink(accountId: string, nickname = '', handle = ''): string {
  const h = normalizeHandle(handle)
  const base = h
    ? `https://${LINK_HOSTS[0]}/friend/@${h}`
    : `https://${LINK_HOSTS[0]}/friend/${encodeURIComponent(accountId)}`
  const n = nickname.trim()
  return n ? `${base}?n=${encodeURIComponent(n)}` : base
}

// Розпізнає посилання-запрошення (за потреби — всередині довшого тексту).
export function parseFriendLink(text: string | undefined | null): FriendLink | null {
  if (!text) return null
  const m = LINK_RE.exec(text)
  if (!m) return null
  let accountId = ''
  let handle = ''
  if (m[1]) {
    handle = normalizeHandle(m[1].replace(/\.+$/, ''))
    if (!handle) return null
  } else {
    accountId = m[2]
    if (!ACCOUNT_ID.test(accountId)) return null
  }
  let nickname = ''
  if (m[3]) {
    try {
      nickname = (new URLSearchParams(m[3].slice(1)).get('n') ?? '').trim()
    } catch {
      nickname = ''
    }
  }
  nickname = nickname.replace(/[\u0000-\u001f\u007f\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g, '').slice(0, 32)
  return { accountId, handle, nickname }
}
