<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  import type { Snippet } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { t } from '../i18n.svelte'
  import { safeFolderIcon } from './folderMeta'
  import EmptyState from '../ui/EmptyState.svelte'

  export interface FolderAction {
    icon: string
    label: string
    onclick: () => void
    danger?: boolean
  }

  let {
    name = '',
    color = '#ff8a00',
    icon = '',
    count = 0,
    countLabel = '',
    managed = false,
    managedHint = '',
    footHint = '',
    emptyText = '',
    actions = [],
    onclose = () => {},
    children,
  }: {
    name?: string
    color?: string
    icon?: string
    count?: number
    countLabel?: string
    managed?: boolean
    managedHint?: string
    footHint?: string
    emptyText?: string
    actions?: FolderAction[]
    onclose?: () => void
    children?: Snippet
  } = $props()

  const ic = $derived(safeFolderIcon(icon))
</script>

<UiModal open={true} {onclose} icon={ic} {color} title={name}
         subtitle={managed ? `${count} ${countLabel} · ${t('folder.managed')}` : `${count} ${countLabel}`}
         width="780px" maxHeight="min(84vh, 800px)" modalClass="folder-modal"
         actions={actions.length ? acts : null} footer={footHint && count > 0 ? foot : null}>
  {#if managed && managedHint}
    <div class="fm-hint fm-hint-top"><i class="ti ti-info-circle"></i> {managedHint}</div>
  {/if}
  {#if count === 0}
    <EmptyState icon="ti-folder-off" title={emptyText} />
  {:else}
    {@render children?.()}
  {/if}
</UiModal>

{#snippet acts()}
  {#each actions as a (a.label)}
    <button class="btn btn-ghost fm-btn" class:danger={a.danger} onclick={a.onclick} use:launcherTip={a.label} aria-label={a.label}>
      <i class="ti {a.icon}"></i><span>{a.label}</span>
    </button>
  {/each}
{/snippet}

{#snippet foot()}
  <div class="fm-hint pad-hide"><i class="ti ti-hand-grab"></i> {footHint}</div>
{/snippet}
