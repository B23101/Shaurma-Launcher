<script lang="ts">
  import { t } from '../../i18n.svelte'
  import { tip as launcherTip } from '../../friends/tooltip'

  import { App } from '../../wails'
  import { toast, confirmDialog } from '../../ui/toast.svelte'
  import WorldBackupsPanel from '../../worlds/WorldBackupsPanel.svelte'

  let {
    serverId = '',
    owner = '',
    running = false,
  }: {
    serverId?: string
    owner?: string
    running?: boolean
  } = $props()

  let panel = $state<ReturnType<typeof WorldBackupsPanel> | null>(null)
  let restartPending = $state(false)

  async function activateWorld(w: { name: string; active: boolean }) {
    if (w.active) return
    const proceed = await confirmDialog(
      `Зробити світ «${w.name}» активним?`,
      running
        ? 'Сервер зараз працює: світ зміниться після його перезапуску. Поточний світ і його бекапи нікуди не зникнуть.'
        : 'Наступний запуск сервера завантажить цей світ. Попередній світ і його бекапи лишаються на місці.',
      { confirmLabel: 'Зробити активним', cancelLabel: t('cancel') },
    )
    if (!proceed) return
    try {
      await App.SetActiveWorld(serverId, w.name)
      await panel?.reload()
      if (running) restartPending = true
      toast(running ? `«${w.name}» стане активним після перезапуску сервера` : `Активний світ: «${w.name}»`, 'success')
    } catch (e: any) { toast(String(e), 'error') }
  }

  $effect(() => { if (!running) restartPending = false })

</script>

<WorldBackupsPanel bind:this={panel} kind="server" id={serverId} {owner} {running}>
  {#snippet worldActions(w)}
    {#if !w.active}
      <button class="btn btn-ghost btn-sm" onclick={() => activateWorld(w)}
              use:launcherTip={running ? 'Зробити активним (після перезапуску сервера)' : 'Зробити цей світ активним'}>
        <i class="ti ti-player-play"></i> Активувати
      </button>
    {/if}
  {/snippet}
  {#snippet above()}
    {#if restartPending}
      <div class="swt-banner" role="status">
        <i class="ti ti-refresh-alert"></i>
        <span><b>Активний світ змінено.</b> Перезапустіть сервер, щоб він завантажив новий світ.</span>
      </div>
    {/if}
  {/snippet}
</WorldBackupsPanel>

<style>
  .swt-banner {
    display: flex; align-items: center; gap: 10px; padding: 10px 14px; border-radius: 12px;
    font: 500 12.5px/1.4 var(--font-ui); color: var(--text-mute);
    background: rgba(234,179,8,.08); border: 1px solid rgba(234,179,8,.22);
  }
  .swt-banner i { color: var(--yellow, #eab308); font-size: 15px; }
  .swt-banner b { color: var(--text); }
</style>
