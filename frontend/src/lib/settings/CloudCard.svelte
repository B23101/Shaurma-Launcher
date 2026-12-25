<script lang="ts">
  import { onMount } from 'svelte'
  import SCard from './SCard.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import { App, on } from '../wails'
  import type { CloudUsage } from '../types'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { formatBytes } from '../ui/format'
  import { cloud, connectGoogle, cancelConnect, refreshCloudStatus } from '../cloud/cloudStore.svelte'

  let usage = $state<Record<string, CloudUsage | 'failed'>>({})
  let version = $state(0)

  const accounts = $derived(cloud.status?.accounts ?? [])
  const fail = (e: any) => toast(String(e?.message ?? e), 'error', 8000)

  const speed = $derived([
    { value: '0', label: t('cloud.speedNoLimit') },
    ...[512, 1024, 2048, 5120, 10240].map((n) => ({ value: String(n), label: `${formatBytes(n * 1024)}/${t('unit.sec')}` })),
  ])

  onMount(() => {
    void refreshCloudStatus()
    return on('cloud:changed', () => version++)
  })

  const icons = { build: 'ti-puzzle', server: 'ti-server', world: 'ti-world' } as const

  // Перераховується при вході й після кожної зміни в хмарі.
  $effect(() => {
    void version
    for (const a of accounts) {
      App.CloudUsage(a.id).then((u) => (usage[a.id] = u)).catch(() => (usage[a.id] = 'failed'))
    }
  })

  const share = (bytes: number, limit: number) => Math.min(100, (bytes / limit) * 100)

  async function use(id: string) {
    try { await App.CloudSetAccount(id); await refreshCloudStatus() } catch (e) { fail(e) }
  }

  async function disconnect(id: string, email: string) {
    const ok = await confirmDialog(t('cloud.disconnectTitle', { email }), t('cloud.disconnectMsg'),
      { confirmLabel: t('cloud.disconnect'), cancelLabel: t('cancel'), danger: false })
    if (!ok) return
    try { await App.CloudDisconnect(id); delete usage[id]; await refreshCloudStatus() } catch (e) { fail(e) }
  }

  async function setSpeed(value: string) {
    try { await App.CloudSetSpeedLimit(Number(value)); await refreshCloudStatus() } catch (e) { fail(e) }
  }
</script>

<SCard id="x:cloud" icon="ti-cloud" tone="blue" title={t('cloud.card')} desc={t('cloud.card.d')}>
  {#each accounts as a (a.id)}
    {@const u = usage[a.id]}
    <div class="st-row">
      <div class="st-row-text">
        <div class="st-row-name">{a.email}</div>
        {#if u === undefined}
          <div class="st-row-hint">{t('cloud.counting')}</div>
        {:else if u !== 'failed'}
          {#if u.limit > 0}
            <div class="st-row-hint">{t('cloud.quota', { used: formatBytes(u.used), total: formatBytes(u.limit) })}</div>
            <div class="bar" aria-hidden="true">
              <i style="width:{u.ours > 0 ? Math.max(1, share(u.ours, u.limit)) : 0}%"></i>
              <i class="other" style="width:{share(Math.max(0, u.used - u.ours), u.limit)}%"></i>
            </div>
          {/if}
          <div class="st-row-hint"><span class="dot"></span>{t('cloud.ours', { size: formatBytes(u.ours) })}</div>
        {/if}
      </div>
      <div class="st-row-ctl">
        {#if accounts.length > 1}
          {#if a.id === cloud.status?.active}<span class="main"><i class="ti ti-check"></i> {t('cloud.primary')}</span>
          {:else}<button class="btn btn-ghost btn-sm" onclick={() => use(a.id)}>{t('cloud.makePrimary')}</button>{/if}
        {/if}
        <button class="btn btn-ghost btn-sm" onclick={() => disconnect(a.id, a.email)}>{t('cloud.disconnect')}</button>
      </div>
    </div>
    {#if u && u !== 'failed' && u.items.length}
      <ul class="items" aria-label={t('cloud.byBuild')}>
        <li class="note">{t('cloud.byBuildHint')}</li>
        {#each u.items as it (it.id)}
          <li><i class="ti {icons[it.kind]}"></i><span>{it.name}</span><b>{formatBytes(it.bytes)}</b></li>
        {/each}
      </ul>
    {/if}
  {/each}

  <div class="st-row">
    <div class="st-row-text">
      <div class="st-row-name">{t(accounts.length ? 'cloud.addAccount' : 'cloud.connectTitle')}</div>
      {#if cloud.status && !cloud.status.configured}<div class="st-row-hint">{t('cloud.notConfigured')}</div>
      {:else if cloud.connecting}<div class="st-row-hint">{t('cloud.waiting')}</div>
      {:else if !accounts.length}<div class="st-row-hint">{t('cloud.connectHint')}</div>{/if}
    </div>
    <div class="st-row-ctl">
      {#if cloud.connecting}
        <button class="btn btn-ghost btn-sm" onclick={cancelConnect}><i class="ti ti-loader spin"></i> {t('cancel')}</button>
      {:else}
        <button class="btn {accounts.length ? 'btn-ghost' : 'btn-primary'} btn-sm" onclick={() => void connectGoogle()} disabled={cloud.status?.configured === false}>
          <i class="ti ti-brand-google-drive"></i> {t('cloud.connect')}
        </button>
      {/if}
    </div>
  </div>

  {#if accounts.length}
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t('cloud.speed')}</div></div>
      <div class="st-row-ctl"><StSelect ariaLabel={t('cloud.speed')} value={String(cloud.status?.limitKBs ?? 0)} options={speed} onchange={setSpeed} /></div>
    </div>
  {/if}
</SCard>

<style>
  .bar { display: flex; height: 6px; max-width: 280px; margin: 6px 0; border-radius: 999px; background: var(--hover); overflow: hidden; }
  .bar i { display: block; height: 100%; background: var(--orange); }
  .bar i.other { background: var(--text-dim); }
  .dot { display: inline-block; width: 8px; height: 8px; margin-right: 6px; border-radius: 50%; background: var(--orange); }
  .items { list-style: none; margin: 0; padding: 8px 20px 10px; max-height: 180px; overflow-y: auto; }
  .items li { display: flex; align-items: center; gap: 8px; padding: 4px 0; font-size: 12.5px; color: var(--text-mute); }
  .items span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text); }
  .items .note { font-size: 11.5px; }
  .items b { font-weight: 500; }
  .main { font-size: 12px; color: var(--green, #22c55e); }
</style>
