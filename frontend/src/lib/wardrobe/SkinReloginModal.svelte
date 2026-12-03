<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import { t } from '../i18n.svelte'
  import Callout from '../ui/Callout.svelte'

  let {
    open = false,
    waiting = false,
    email = '',
    link = false,
    onlogin = null as null | (() => void),
    oncancel = null as null | (() => void),
    onlater = null as null | (() => void)
  }: {
    open?: boolean
    waiting?: boolean
    email?: string
    link?: boolean
    onlogin?: null | (() => void)
    oncancel?: null | (() => void)
    onlater?: null | (() => void)
  } = $props()
</script>

<UiModal {open} dismissible={false} icon="ti-brand-google" width="430px"
         title={link ? t('skinLink.title') : t('skinRelogin.title')}>
  <Callout icon="ti-brand-google">{link ? t('skinLink.hint') : t('skinRelogin.hint')}{#if email} <b>{email}</b>{/if}</Callout>
  {#if waiting}
    <div class="rl-wait"><i class="ti ti-loader-2 spin"></i> {t('skinRelogin.waiting')}</div>
  {/if}
  {#snippet footer()}
    {#if waiting}
      <button class="btn btn-ghost" onclick={oncancel}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={onlogin}>
        <i class="ti ti-refresh"></i> {t('skinRelogin.retry')}
      </button>
    {:else}
      <button class="btn btn-ghost" onclick={onlater}>{t('skinRelogin.later')}</button>
      <button class="btn btn-primary" onclick={onlogin}>
        <i class="ti ti-brand-google"></i> {t('skinRelogin.btn')}
      </button>
    {/if}
  {/snippet}
</UiModal>

<style>
  .rl-wait { display:flex; align-items:center; gap:8px; margin-top:12px; font-size:12.5px; color:var(--text-mute); }
</style>
