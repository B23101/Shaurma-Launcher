<script lang="ts">
  import { errorText } from '../ui/errors'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { socialIssue } from './socialIssue'
  import { tip } from './tooltip'
  import { buildModMessage } from './modShare'
  import FriendPickerModal from './FriendPickerModal.svelte'
  import type { Group } from '../groups/groupTypes'
  import type { BrowserProjectDetail, SocialFriend } from '../types'

  let { detail, onGoFriends }: {
    detail: BrowserProjectDetail
    onGoFriends?: () => void
  } = $props()

  let pickerOpen = $state(false)
  let sending = $state(false)
  let friends = $state<SocialFriend[]>([])

  // eslint-disable-next-line no-control-regex
  const HIDDEN = /[\u0000-\u001f\u007f-\u009f\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g
  const clean = (s?: string) => (s ?? '').replace(HIDDEN, '').trim()

  async function openPicker(e: MouseEvent) {
    e.stopPropagation()
    try {
      const st = await App.GetFriendsState()
      if (!st?.loggedIn) {
        toast(socialIssue(st, t('social.mod.needLogin')), 'error')
        onGoFriends?.()
        return
      }
      friends = Array.isArray(st.friends) ? st.friends : []
    } catch {
      onGoFriends?.()
      return
    }
    pickerOpen = true
  }

  // Мод у групу — звичайне текстове повідомлення з посиланням (картку малює чат групи); сервер пропускає його лише там, де групі.
  async function shareToGroup(gr: Group) {
    if (sending) return
    sending = true
    try {
      await App.GroupRequest('send', { groupId: gr.id, body: buildModMessage(detail), clientMessageId: crypto.randomUUID().replace(/-/g, '') })
      pickerOpen = false
      toast(t('social.mod.sentTo', { name: gr.title }), 'success')
    } catch (err) {
      const m = /social:([A-Za-z_ ]+)/.exec(errorText(err))
      const code = m ? m[1].trim().replace(/ /g, '_') : ''
      const key = [`groups.err.${code}`, `social.err.${code}`].find((k) => t(k) !== k)
      toast(t(key ?? 'groups.err.unknown'), 'error')
    } finally { sending = false }
  }

  async function shareWith(friends: SocialFriend[]) {
    if (sending || friends.length === 0) return
    sending = true
    const text = buildModMessage(detail)
    let ok = 0
    for (const f of friends) {
      try {
        await App.SendChatMessage(f.accountId, text)
        ok++
      } catch (err) {
        const m = /social:([A-Za-z_ ]+)/.exec(errorText(err))
        const key = m ? `social.err.${m[1].trim().replace(/ /g, '_')}` : ''
        const txt = key ? t(key) : ''
        toast(txt && txt !== key ? txt : t('social.err.unknown'), 'error')
      }
    }
    sending = false
    pickerOpen = false
    if (ok > 0) {
      toast(ok === 1
        ? t('social.mod.sentTo', { name: clean(friends[0]?.nickname) })
        : t('social.mod.sentCount', { n: ok }), 'success')
    }
  }
</script>

<div class="sh-wrap">
  <button class="sh-btn" onclick={openPicker} disabled={sending} use:tip={t('social.pack.shareTip')}
          aria-label={t('social.pack.shareTip')} aria-haspopup="dialog">
    {#if sending}<i class="ti ti-loader-2 spin"></i>{:else}<i class="ti ti-share-3"></i>{/if}
  </button>
</div>

{#if pickerOpen}
  <FriendPickerModal groupKind="mods" ongroup={shareToGroup} busy={sending}
    title={t('social.pack.sharePick')}
    subtitle={detail.name || ''}
    confirmLabel={sending ? t('social.pack.sharing') : t('social.pack.shareAction')}
    {friends}
    onconfirm={shareWith}
    onclose={() => { if (!sending) pickerOpen = false }} />
{/if}

<style>
  .sh-wrap { position: relative; display: inline-flex; gap: 6px; }
  .sh-btn { width: 34px; height: 34px; display: inline-flex; align-items: center; justify-content: center; border-radius: 10px; border: 1px solid var(--border-hi); background: var(--bg-input); color: var(--text-mute); font-size: 16px; cursor: pointer; transition: color .14s, border-color .14s, background .14s, transform .12s; }
  .sh-btn:hover:not(:disabled) { color: var(--orange); border-color: rgba(var(--orange-rgb), .55); background: rgba(var(--orange-rgb), .1); }
  .sh-btn:active:not(:disabled) { transform: scale(.92); }
  .sh-btn:disabled { opacity: .65; cursor: default; }
</style>
