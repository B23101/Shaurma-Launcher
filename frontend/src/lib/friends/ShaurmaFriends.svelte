<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { windowActive } from '../ui/windowActive.svelte'
  import { t } from '../i18n.svelte'
  import { FriendsStore, provideFriendsStore } from './FriendsStore.svelte'
  import FriendsToolbar from './FriendsToolbar.svelte'
  import FriendsList from './FriendsList.svelte'
  import ChatStage from './ChatStage.svelte'
  import { GroupsStore, provideGroupsStore } from '../groups/GroupsStore.svelte'
  import GroupCreateModal from '../groups/GroupCreateModal.svelte'
  import AddFriendDialog from './AddFriendDialog.svelte'
  import PrivacyDialog from './PrivacyDialog.svelte'
  import ProfileModal from '../account/ProfileModal.svelte'
  import TempInviteModal from './TempInviteModal.svelte'
  import EmptyState from './EmptyState.svelte'
  import './ff.css'

  let { openAccountId = '', licensed = false, activeId = $bindable(''), onOpenMod, lead }: {
    openAccountId?: string
    licensed?: boolean
    activeId?: string
    onOpenMod?: (source: string, projectId: string) => void
    lead?: import('svelte').Snippet
  } = $props()

  const g = provideGroupsStore(new GroupsStore(
    (id) => s.peerById(id)?.nickname ?? '',
    () => windowActive.active,
    () => { activeId = '' },
  ))
  const s = provideFriendsStore(new FriendsStore((id) => { activeId = id; if (id) g.close() }))
  let createGroupOpen = $state(false)
  const activeGroup = $derived(g.active)
  $effect(() => { g.me = s.me })

  const localIssue = $derived(['offline', 'untrusted_network', 'clock_skew', 'storage_unavailable', 'no_hwid'].includes(s.st.error ?? ''))
  const broken = $derived((s.st.error ?? '').startsWith('launcher_'))
  const disabled = $derived(s.st.error === 'account_disabled')
  // Акаунт Шаурми на цьому ПК є, але сервер не пустив — це збій сервера, а не привід створювати акаунт.
  const serverIssue = $derived(s.st.diag !== 'no_shaurma_account'
    && !['not_logged_in', 'device_revoked', 'wrong_device'].includes(s.st.error ?? ''))
  let retrying = $state(false)
  async function retry() {
    retrying = true
    try { await s.load(true) } finally { retrying = false }
  }

  let addOpen = $state(false)
  let privacyOpen = $state(false)
  let width = $state(0)

  const activePeer = $derived(activeId ? s.peerById(activeId) : null)
  $effect(() => {
    const grp = g.active
    window.dispatchEvent(new CustomEvent('friends:meta', { detail: grp
      ? { kind: 'group', id: grp.id, name: grp.title ?? '' }
      : activePeer ? { kind: 'friend', id: activePeer.accountId, name: activePeer.nickname } : null }))
  })
  $effect(() => {
    const close = () => { if (g.active) g.close(); activeId = '' }
    window.addEventListener('friends:close', close)
    return () => { window.removeEventListener('friends:close', close); window.dispatchEvent(new CustomEvent('friends:meta', { detail: null })) }
  })

  onMount(() => { const offGroups = g.start(); const offFriends = s.start(); return () => { offGroups(); offFriends?.() } })

  $effect(() => { s.syncHeads() })
  $effect(() => { void s.st.me; s.syncFormer() })
  $effect(() => { s.syncStrangers() })

  $effect(() => {
    const id = activeGroup?.id ?? activePeer?.accountId ?? ''
    App.SetSocialView(windowActive.active, id).catch(() => {})
  })

  $effect(() => {
    const need = s.st.loggedIn && (s.listTab === 'requests' || s.rail)
    void s.st.friends.length
    if (need) void s.loadSent()
  })

  $effect(() => {
    if (s.st.loggedIn && s.profileId && !s.profileIsFriend) void s.loadSent()
  })

  $effect(() => { if (!s.profileId && s.profileBack.length) s.profileBack = [] })

  $effect(() => { if (width > 0) s.narrow = width <= 720 })

  let consumed = ''
  $effect(() => {
    if (openAccountId && openAccountId !== consumed) {
      consumed = openAccountId
      if (/^g[a-f0-9]{32}$/.test(openAccountId)) void g.open(openAccountId)
      else { g.close(); activeId = openAccountId }
    }
  })
</script>

<div class="sf" class:chat-open={!!activePeer || !!activeGroup} bind:clientWidth={width}>
  {#if s.loading}
    <FriendsToolbar minimal {lead} onAdd={() => {}} onPrivacy={() => {}} />
    <SkeletonRows count={7} height={56} icon={36} label={t('friends.loading')} />

  {:else if !s.st.loggedIn && serverIssue}
    <FriendsToolbar minimal {lead} onAdd={() => {}} onPrivacy={() => {}} />
    <div class="sf-state">
      <EmptyState icon={disabled ? 'ti-ban' : broken ? 'ti-bug' : localIssue ? 'ti-plug-off' : 'ti-server-off'}
                  title={t(disabled ? 'social.disabledTitle' : broken ? 'social.launcherTitle' : localIssue ? 'social.localTitle' : 'social.serverTitle')}
                  hint={s.st.error ? '' : t('social.serverHint')}>
        <button class="btn btn-primary btn-sm" disabled={retrying} onclick={retry}>
          <i class="ti ti-refresh" class:ff-spin={retrying}></i> {t('social.serverRetry')}
        </button>
      </EmptyState>
      {#if s.st.error}
        <div class="sf-note warn"><i class="ti ti-alert-triangle"></i><span>{s.codeText(s.st.error)}</span></div>
      {/if}
    </div>

  {:else if !s.st.loggedIn}
    <FriendsToolbar minimal {lead} onAdd={() => {}} onPrivacy={() => {}} />
    <div class="sf-state">
      <EmptyState icon="ti-user-shield" title={t('social.loginTitle')} hint={t('social.loginHint')}>
        <button class="btn btn-primary btn-sm" onclick={() => window.dispatchEvent(new CustomEvent('open-settings-skin-account'))}>
          <i class="ti ti-user-plus"></i> {t('social.loginBtn')}
        </button>
      </EmptyState>
      {#if s.st.error === 'device_revoked'}
        <div class="sf-note">
          <b><i class="ti ti-device-desktop-off"></i> {t('dev.revokedNotice.title')}</b>
          <span>{t('dev.revokedNotice.text')}</span>
        </div>
      {:else if s.st.error}
        <div class="sf-note warn"><i class="ti ti-alert-triangle"></i><span>{s.codeText(s.st.error)}</span></div>
      {/if}
    </div>

  {:else}
    <div class="sf-body">
      <FriendsList {activeId} onAdd={() => (addOpen = true)} onCreateGroup={() => (createGroupOpen = true)} onPrivacy={() => (privacyOpen = true)} />
      <ChatStage peer={activePeer} group={activeGroup ?? null} onBack={() => (activeGroup ? g.close() : (activeId = ''))} {onOpenMod}
                 onAdd={() => (addOpen = true)} onPrivacy={() => (privacyOpen = true)} />
    </div>
  {/if}
</div>

<AddFriendDialog open={addOpen} onclose={() => (addOpen = false)} />
{#if createGroupOpen}
  <GroupCreateModal friends={s.st.friends} onclose={() => (createGroupOpen = false)} />
{/if}
<PrivacyDialog open={privacyOpen} onclose={() => (privacyOpen = false)} />

<ProfileModal mode="friend" friend={s.profilePeer} isFriend={s.profileIsFriend} requestSent={!!s.profileId && s.sent.some((i) => i.fromAccountId === s.profileId)}
  heads={s.heads} onwanthead={(n) => s.wantHead(n)} groupLook={(id) => g.group(id)?.settings}
  head={s.profilePeer ? (s.heads[s.profilePeer.nickname] ?? '') : ''}
  busy={!!s.profilePeer && s.busy === s.profilePeer.accountId}
  muted={!!s.profilePeer && s.isMuted(s.profilePeer.accountId)}
  blocked={!!s.profilePeer && s.blocked.some((b) => b.accountId === s.profilePeer?.accountId)}
  onopenfriend={(id, nick) => s.openProfileFromProfile(id, nick)}
  onopenself={() => { s.profileId = ''; s.profileBack = []; window.dispatchEvent(new CustomEvent('open-account-modal', { detail: { tab: 'profile' } })) }}
  backName={s.profileBack.length ? s.profileBack[s.profileBack.length - 1].nickname : ''}
  onback={() => s.profileGoBack()}
  onopengroup={(gid) => { s.profileId = ''; void g.open(gid) }}
  onmute={(f) => s.toggleMutePeer(f)}
  onblock={(f) => s.blockPeer(f)}
  onclose={() => (s.profileId = '')}
  onmessage={(f) => { s.profileId = ''; s.openChat(f) }}
  onadd={(f) => s.inviteFromProfile(f)}
  onremove={(f) => s.remove(f)} />

{#if s.tempInviteFor}
  <TempInviteModal friends={s.st.friends} preselect={s.tempInviteFor} onclose={() => (s.tempInviteFor = '')} />
{/if}

<style>
  .sf { container: sf / inline-size; display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; min-height: 0; height: 100%; }

  .sf-body { flex: 1 1 0; min-height: 0; min-width: 0; display: flex; gap: 10px; animation: sf-in .18s ease-out both; }
  @keyframes sf-in { from { opacity: 0; } to { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .sf-body { animation: none; } }
  :global([data-animations="off"]) .sf-body { animation: none; }
  .sf-body > :global(.fl) { flex: 0 0 275px; width: 275px; }
  .sf-body > :global(.cs) { flex: 1 1 0; }
  .sf-body > :global(*) { min-width: 0; min-height: 0; }

  .sf-state { flex: 1 1 0; min-height: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; padding: 20px; overflow-y: auto; color: var(--text-mute); font: 500 13px/1.4 var(--font-ui); }
  .sf-note { display: flex; flex-direction: column; gap: 4px; max-width: 420px; padding: 10px 12px; border-radius: 11px; font: 400 11.5px/1.5 var(--font-ui); color: var(--text);
    border: 1px solid rgba(var(--orange-rgb), .3); background: rgba(var(--orange-rgb), .07); }
  .sf-note b { display: flex; align-items: center; gap: 6px; } .sf-note i { color: var(--orange); }
  .sf-note.warn { flex-direction: row; align-items: flex-start; gap: 8px; border-color: color-mix(in srgb, var(--ff-warn) 40%, transparent); background: color-mix(in srgb, var(--ff-warn) 9%, transparent); }
  .sf-note.warn i { color: var(--ff-warn); }

  @container sf (max-width: 720px) {
    .sf-body { gap: 0; }
    .sf-body > :global(.fl) { flex: 1 1 0; width: auto; }
    .sf-body > :global(.cs) { display: none; }
    .sf.chat-open .sf-body > :global(.fl) { display: none; }
    .sf.chat-open .sf-body > :global(.cs) { display: flex; }
  }
</style>
