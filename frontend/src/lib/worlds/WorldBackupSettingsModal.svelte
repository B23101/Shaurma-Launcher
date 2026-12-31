<script lang="ts">
  import '../settings/settings.css'
  import UiModal from '../ui/UiModal.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { formatBytes } from '../ui/format'
  import { cloud, connectGoogle, cancelConnect, hasCloudAccount } from '../cloud/cloudStore.svelte'
  import type { CloudKind, WorldBackupConfig, WorldBackupWorld } from '../types'

  let {
    kind, id, world, onclose, onchanged,
  }: {
    kind: CloudKind
    id: string
    world: WorldBackupWorld
    onclose: () => void
    onchanged: () => void
  } = $props()

  // svelte-ignore state_referenced_locally
  let config = $state<WorldBackupConfig>({ ...world.config })
  let freeBytes = $state(0)
  let moving = $state(false)
  // svelte-ignore state_referenced_locally
  let chosen = $state(world.cloudAccount ?? '')

  const accounts = $derived(cloud.status?.accounts ?? [])
  const account = $derived(chosen || cloud.status?.active || '')
  // Список потрібен, коли є з чого вибирати або світ прив'язаний до від'єднаного акаунта.
  const pickAccount = $derived(accounts.length > 1 || (accounts.length > 0 && !accounts.some((a) => a.id === account)))

  async function setAccount(value: string) {
    try {
      await App.CloudWorldSetAccount(kind, id, world.name, value)
      chosen = value
      onchanged()
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
  }

  // Кожна зміна зберігається одразу — без кнопки «Зберегти».
  async function set(patch: Partial<WorldBackupConfig>) {
    const before = config
    config = { ...config, ...patch }
    try {
      await App.SetWorldBackupConfig(kind, id, world.name, config)
      onchanged()
    } catch (e: any) {
      config = before
      toast(String(e?.message ?? e), 'error', 6000)
    }
  }

  const active = $derived(config.enabled && (config.onExit || config.onStart || config.intervalMin > 0))
  function sub(patch: Partial<WorldBackupConfig>) {
    void set({ ...(active ? {} : { onExit: false, onStart: false, intervalMin: 0 }), ...patch, enabled: true })
  }

  async function pickFolder() {
    try {
      const choice = await App.PickBackupFolder()
      if (!choice.path) return
      freeBytes = choice.freeBytes
      await set({ dir: choice.path })
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
  }

  async function move() {
    moving = true
    try {
      const moved = await App.MoveWorldBackups(kind, id, world.name)
      toast(t('wb.moved', { n: moved }), 'success')
      onchanged()
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
    finally { moving = false }
  }

  const option = (value: number, label: string) => ({ value: String(value), label })
  const keepCount = $derived([option(0, t('wb.noLimit')), ...[3, 5, 10, 20, 50].map((n) => option(n, t('wb.keepLast', { n })))])
  const keepDays = $derived([option(0, t('wb.noLimit')), ...[7, 14, 30, 90, 180].map((n) => option(n, t('wb.olderDays', { n })))])
  const perDay = $derived([option(0, t('wb.noLimit')), ...[1, 2, 4, 8, 24].map((n) => option(n, t('wb.perDayN', { n })))])
  const interval = $derived([option(0, t('wb.off')), ...[15, 30].map((n) => option(n, t('wb.everyMin', { n }))), ...[1, 2, 4, 8, 12].map((n) => option(n * 60, t('wb.everyHour', { n }))), option(1440, t('wb.daily'))])
</script>

{#snippet toggle(label: string, on: boolean, change: () => void, off = false)}
  <button type="button" class="st-switch" class:on role="switch" aria-checked={on} aria-label={label} disabled={off} onclick={change}></button>
{/snippet}

<UiModal open title={t('wb.settingsTitle', { world: world.name })} icon="ti-settings" size="lg" bodyClass="no-pad" {onclose}>
  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name">{t('wb.auto')}</div></div>
    <div class="st-row-ctl">{@render toggle(t('wb.auto'), active, () => {
      const none = !config.onExit && !config.onStart && !config.intervalMin
      void set(active ? { enabled: false } : { enabled: true, onExit: config.onExit || none })
    })}</div>
  </div>
  <div class="st-row sub">
    <div class="st-row-text"><div class="st-row-name">{t(kind === 'server' ? 'wb.onStop' : 'wb.onExit')}</div></div>
    <div class="st-row-ctl">{@render toggle(t(kind === 'server' ? 'wb.onStop' : 'wb.onExit'), active && config.onExit, () => sub({ onExit: !(active && config.onExit) }))}</div>
  </div>
  <div class="st-row sub">
    <div class="st-row-text"><div class="st-row-name">{t('wb.onStart')}</div></div>
    <div class="st-row-ctl">{@render toggle(t('wb.onStart'), active && config.onStart, () => sub({ onStart: !(active && config.onStart) }))}</div>
  </div>
  {#if kind === 'server'}
    <div class="st-row sub">
      <div class="st-row-text"><div class="st-row-name">{t('wb.whileRunning')}</div></div>
      <div class="st-row-ctl"><StSelect ariaLabel={t('wb.whileRunning')} value={String(active ? config.intervalMin : 0)} options={interval} onchange={(v) => sub({ intervalMin: Number(v) })} /></div>
    </div>
  {/if}
  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name">{t('wb.keep')}</div></div>
    <div class="st-row-ctl"><StSelect ariaLabel={t('wb.keep')} value={String(config.keepCount)} options={keepCount} onchange={(v) => void set({ keepCount: Number(v) })} /></div>
  </div>
  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name">{t('wb.prune')}</div></div>
    <div class="st-row-ctl"><StSelect ariaLabel={t('wb.prune')} value={String(config.keepDays)} options={keepDays} onchange={(v) => void set({ keepDays: Number(v) })} /></div>
  </div>
  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name">{t('wb.perDay')}</div></div>
    <div class="st-row-ctl"><StSelect ariaLabel={t('wb.perDay')} value={String(config.maxPerDay)} options={perDay} onchange={(v) => void set({ maxPerDay: Number(v) })} /></div>
  </div>
  <div class="st-row stack">
    <div class="st-row-text">
      <div class="st-row-name">{t('wb.folder')}</div>
      <div class="st-row-hint path">{config.dir || world.dir}{#if freeBytes > 0} · {t('wb.free', { size: formatBytes(freeBytes) })}{/if}</div>
      {#if world.sameDisk && !config.dir}<div class="st-row-hint">{t('wb.sameDisk')}</div>{/if}
    </div>
    <div class="st-row-ctl">
      <button class="btn btn-ghost btn-sm" onclick={pickFolder}><i class="ti ti-folder-open"></i> {t('wb.pickFolder')}</button>
      {#if config.dir}<button class="btn btn-ghost btn-sm" onclick={() => void set({ dir: '' })}>{t('wb.defaultFolder')}</button>{/if}
      {#if world.movable > 0}
        <button class="btn btn-ghost btn-sm" onclick={move} disabled={moving}>
          <i class="ti {moving ? 'ti-loader spin' : 'ti-transfer'}"></i> {t('wb.move', { n: world.movable })}
        </button>
      {/if}
    </div>
  </div>
  <div class="st-row">
    <div class="st-row-text">
      <div class="st-row-name">{t('wb.where')}</div>
      <div class="st-row-hint">{t(!hasCloudAccount() ? 'wb.toCloudNoAccount' : config.cloudOnly ? 'wb.where.cloudHint' : 'wb.toCloudHint')}</div>
    </div>
    <div class="st-row-ctl">
      {#if hasCloudAccount()}
        <StSelect ariaLabel={t('wb.where')} value={!config.cloud ? 'local' : config.cloudOnly ? 'cloud' : 'both'}
                  options={['local', 'both', 'cloud'].map((v) => ({ value: v, label: t('wb.where.' + v) }))}
                  onchange={(v) => void set({ cloud: v !== 'local', cloudOnly: v === 'cloud' })} />
      {:else if cloud.connecting}
        <button class="btn btn-ghost btn-sm" onclick={cancelConnect}><i class="ti ti-loader spin"></i> {t('cancel')}</button>
      {:else}
        <button class="btn btn-ghost btn-sm" onclick={() => void connectGoogle()}><i class="ti ti-brand-google-drive"></i> {t('cloud.connect')}</button>
      {/if}
    </div>
  </div>

  {#if config.cloud && hasCloudAccount()}
    <div class="st-row">
      <div class="st-row-text">
        <div class="st-row-name">{t('wb.extra')}</div>
        {#if config.cloudPurge}<div class="st-row-hint">{t('wb.extra.purgeHint')}</div>{/if}
      </div>
      <div class="st-row-ctl">
        <StSelect ariaLabel={t('wb.extra')} value={config.cloudPurge ? 'purge' : 'trash'}
                  options={['trash', 'purge'].map((v) => ({ value: v, label: t('wb.extra.' + v) }))}
                  onchange={(v) => void set({ cloudPurge: v === 'purge' })} />
      </div>
    </div>
  {/if}

  {#if pickAccount}
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t('cloud.account')}</div></div>
      <div class="st-row-ctl">
        <StSelect ariaLabel={t('cloud.account')} value={account}
                  options={accounts.map((a) => ({ value: a.id, label: a.email }))} onchange={(v) => void setAccount(v)} />
      </div>
    </div>
  {/if}

  {#snippet footer()}
    <button class="btn btn-primary" onclick={onclose}>{t('wb.done')}</button>
  {/snippet}
</UiModal>

<style>
  .path { overflow-wrap: anywhere; font-family: var(--font-mono); }
</style>
