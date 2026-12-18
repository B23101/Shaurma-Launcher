// Остання сторінка кожного відкритого чату в пам'яті: повторне відкриття показує її миттєво, поки вантажиться свіжа.
type Page = { messages: unknown[]; pinned: unknown[]; hasMore: boolean }

const pages = new Map<string, Page>()
const MAX_CHATS = 30
const MAX_MESSAGES = 80

export function getChatPage<T>(key: string): { messages: T[]; pinned: T[]; hasMore: boolean } | undefined {
  return pages.get(key) as any
}

export function putChatPage(key: string, messages: unknown[], pinned: unknown[], hasMore: boolean) {
  if (!key) return
  pages.delete(key)
  pages.set(key, { messages: messages.slice(-MAX_MESSAGES), pinned, hasMore: hasMore || messages.length > MAX_MESSAGES })
  while (pages.size > MAX_CHATS) pages.delete(pages.keys().next().value as string)
}
