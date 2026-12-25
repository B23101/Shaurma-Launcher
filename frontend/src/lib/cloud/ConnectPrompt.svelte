<script lang="ts">
  import { t } from '../i18n.svelte'
  import { cloud, connectGoogle, cancelConnect } from './cloudStore.svelte'
</script>

<div class="connect">
  <span class="ic"><i class="ti ti-brand-google-drive"></i></span>
  {#if cloud.status && !cloud.status.configured}
    <b>{t('cloud.notConfigured')}</b>
  {:else}
    <b>{t('cloud.connectTitle')}</b>
    <p>{t('cloud.connectHint')}</p>
    {#if cloud.connecting}
      <p><i class="ti ti-loader spin"></i> {t('cloud.waiting')}</p>
      <button class="btn btn-ghost" onclick={cancelConnect}>{t('cancel')}</button>
    {:else}
      <button class="btn btn-primary" onclick={() => void connectGoogle()}><i class="ti ti-login-2"></i> {t('cloud.connect')}</button>
    {/if}
  {/if}
</div>

<style>
  .connect { display: flex; flex-direction: column; align-items: center; gap: 10px; text-align: center; padding: 22px 12px; }
  .connect p { margin: 0; max-width: 360px; font-size: 12.5px; line-height: 1.45; color: var(--text-mute); }
  .ic {
    width: 56px; height: 56px; border-radius: 18px; display: grid; place-items: center; font-size: 28px;
    color: var(--orange); background: color-mix(in srgb, var(--orange) 14%, transparent);
  }
  .spin { display: inline-block; animation: cp-spin 1s linear infinite; }
  @keyframes cp-spin { to { transform: rotate(360deg); } }
</style>
