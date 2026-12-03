<script lang="ts">
  // Вимкнення без гравців і запуск, коли хтось заходить. Зберігається одразу.
  import SCard from '../../settings/SCard.svelte'
  import StSelect from '../../ui/StSelect.svelte'
  import { App } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { toast } from '../../ui/toast.svelte'
  import type { ServerView } from '../../types'

  let { srv }: { srv: ServerView } = $props()

  // svelte-ignore state_referenced_locally
  let idle = $state(String(srv.idleStopMin ?? 0))
  // svelte-ignore state_referenced_locally
  let wake = $state(!!srv.wakeOnJoin)

  const idleOptions = $derived([0, 5, 10, 15, 30, 60].map((m) => ({
    value: String(m), label: m === 0 ? t('srvPower.never') : t('srvPower.min', { n: m }), icon: m === 0 ? 'ti-infinity' : 'ti-clock',
  })))

  async function save(patch: { idleStopMin?: number; wakeOnJoin?: boolean }) {
    try { await App.SaveServerConfig(srv.id, patch) } catch (e: any) { toast(String(e?.message ?? e), 'error') }
  }
</script>

<SCard icon="ti-power" tone="green" title={t('srvPower.title')}>
  <div class="st-row">
    <div class="st-row-text">
      <div class="st-row-name">{t('srvPower.idle')}</div>
      <div class="st-row-hint">{t('srvPower.idleDesc')}</div>
    </div>
    <div class="st-row-ctl">
      <StSelect value={idle} options={idleOptions} minWidth="170px" ariaLabel={t('srvPower.idle')}
                onchange={(v) => { idle = v; save({ idleStopMin: Number(v) }) }} />
    </div>
  </div>
  <div class="st-row">
    <div class="st-row-text">
      <div class="st-row-name">{t('srvPower.wake')}</div>
      <div class="st-row-hint">{t('srvPower.wakeDesc')}</div>
    </div>
    <div class="st-row-ctl">
      <button type="button" class="st-switch" class:on={wake} role="switch" aria-checked={wake} aria-label={t('srvPower.wake')}
              onclick={() => { wake = !wake; save({ wakeOnJoin: wake }) }}></button>
    </div>
  </div>
</SCard>
