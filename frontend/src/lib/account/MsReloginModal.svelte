<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import Callout from '../ui/Callout.svelte'
  import { t } from '../i18n.svelte'

  let {
    open = false,
    waiting = false,
    username = '',
    onlogin = null as null | (() => void),
    oncancel = null as null | (() => void),
    onlater = null as null | (() => void)
  }: {
    open?: boolean
    waiting?: boolean
    username?: string
    onlogin?: null | (() => void)
    oncancel?: null | (() => void)
    onlater?: null | (() => void)
  } = $props()
</script>

<UiModal {open} dismissible={false} icon="ti-brand-windows" width="430px" title={t('msRelogin.title')}>
  <Callout icon="ti-brand-windows">{t('msRelogin.hint')}</Callout>
  {#if username}
    <div class="rl-acc"><i class="ti ti-user"></i> {t('msRelogin.account')}: <b>{username}</b></div>
  {/if}
  {#if waiting}
    <div class="rl-wait"><i class="ti ti-loader-2 spin"></i> {t('msRelogin.waiting')}</div>
  {/if}
  {#snippet footer()}
    {#if waiting}
      <button class="btn btn-ghost" onclick={oncancel}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={onlogin}>
        <i class="ti ti-refresh"></i> {t('msRelogin.retry')}
      </button>
    {:else}
      <button class="btn btn-ghost" onclick={onlater}>{t('msRelogin.later')}</button>
      <button class="btn btn-primary" onclick={onlogin}>
        <i class="ti ti-brand-windows"></i> {t('msRelogin.btn')}
      </button>
    {/if}
  {/snippet}
</UiModal>

<style>
  .rl-acc { display:flex; align-items:center; gap:8px; margin-top:12px; font-size:13.5px; }
  .rl-wait { display:flex; align-items:center; gap:8px; margin-top:12px; font-size:12.5px; color:var(--text-mute); }
</style>
