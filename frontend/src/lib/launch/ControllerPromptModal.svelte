<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import ControllerAnim from '../ui/ControllerAnim.svelte'
  import { t } from '../i18n.svelte'

  let {
    installing = false,
    oninstall = null as null | (() => void),
    onno = null as null | (() => void),
    onlater = null as null | (() => void)
  }: {
    installing?: boolean
    oninstall?: null | (() => void)
    onno?: null | (() => void)
    onlater?: null | (() => void)
  } = $props()
</script>

<UiModal
  open={true}
  size="sm"
  noHeader={true}
  locked={installing}
  color="var(--blue)"
  onclose={() => onlater?.()}
>
  <div class="cp-body">
    <div class="cp-anim"><ControllerAnim size={132} /></div>
    <div class="cp-title">{t('controller.title')}</div>
    <div class="cp-hint">{t('controller.hint')}</div>
  </div>
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={() => onno?.()} disabled={installing}>{t('controller.no')}</button>
    <button class="btn btn-primary" onclick={() => oninstall?.()} disabled={installing}>
      {#if installing}
        <i class="ti ti-loader-2 cp-spin"></i> {t('controller.installing')}
      {:else}
        <i class="ti ti-download"></i> {t('controller.install')}
      {/if}
    </button>
  {/snippet}
</UiModal>

<style>
  .cp-body { display: flex; flex-direction: column; align-items: center; gap: 6px; text-align: center; padding: 6px 0 2px; }
  .cp-anim { margin-bottom: 6px; }
  .cp-title { font-size: 16px; font-weight: 800; color: var(--text); }
  .cp-hint { font-size: 12.5px; color: var(--text-mute); }
  .cp-spin { animation: cp-spin 1s linear infinite; }
  @keyframes cp-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .cp-spin { animation-duration: 3s; } }
</style>
