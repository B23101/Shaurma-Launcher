<script lang="ts">
  import '../settings/settings.css'
  import { onMount } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import { App, on } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { formatMegabytes } from '../ui/format'
  import { cloud, connectGoogle, cancelConnect, hasCloudAccount } from '../cloud/cloudStore.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, WorldBackupWorld } from '../types'

  let { kind, id, world, onclose, ondeleted }: { kind: CloudKind; id: string; world: WorldBackupWorld; onclose: () => void; ondeleted: () => void } = $props()

  let keepLocal = $state(true)
  let toCloud = $state(false)
  // svelte-ignore state_referenced_locally
  let account = $state(world.cloudAccount || cloud.status?.active || '')
  let busy = $state(false)
  let stage = $state('')
  let percent = $state(-1)

  const title = $derived(world.info?.levelName || world.name)
  const accounts = $derived(cloud.status?.accounts ?? [])
  $effect(() => { if (accounts.length && !accounts.some((a) => a.id === account)) account = cloud.status!.active || accounts[0].id })

  onMount(() => {
    const a = on('world:job', (p: any) => { if (p?.id === id && p?.world === world.name) { stage = p.stage; percent = p.total ? Math.round((p.done / p.total) * 100) : -1 } })
    const b = on('cloud:progress', (p: any) => { if (p?.id === id && p?.stage === 'world' && p.total > 0) { stage = 'upload'; percent = Math.min(100, Math.round((p.done / p.total) * 100)) } })
    return () => { a(); b() }
  })

  async function pickCloud() {
    if (!hasCloudAccount() && !(await connectGoogle())) return
    toCloud = !toCloud
  }

  async function remove() {
    busy = true
    try {
      await App.DeleteWorld({ kind, id, world: world.name, keepLocal, account: toCloud ? account : '' })
      toast(t(keepLocal || toCloud ? 'wm.deletedKept' : 'wm.deleted', { world: title }), 'success', 6000)
      ondeleted()
      onclose()
    } catch (e) { toast(errText(e), 'error', 10000) }
    finally { busy = false; stage = '' }
  }
</script>

<UiModal open title={t('wm.deleteTitle', { world: title })} icon="ti-trash" color="var(--red)" size="md" locked={busy} {onclose}>
  <div class="who">
    {#if world.icon}<img src={world.icon} alt="" />{:else}<span class="ic"><i class="ti ti-world"></i></span>{/if}
    <div><b>{title}</b><span>{[world.info?.version, formatMegabytes(world.sizeMB), world.name !== title ? world.name : ''].filter(Boolean).join(' · ')}</span></div>
  </div>
  {#if world.active}<p class="warn"><i class="ti ti-alert-triangle"></i> {t('wm.deleteActive')}</p>{/if}

  <h4>{t('wm.keepWhere')}</h4>
  <button type="button" class="opt" class:on={keepLocal} role="switch" aria-checked={keepLocal} disabled={busy} onclick={() => (keepLocal = !keepLocal)}>
    <i class="ti ti-device-desktop"></i><span><b>{t('wm.keepPc')}</b><small>{t('wm.keepPcHint')}</small></span><span class="st-switch" class:on={keepLocal} aria-hidden="true"></span>
  </button>
  <button type="button" class="opt" class:on={toCloud} role="switch" aria-checked={toCloud} disabled={busy || cloud.connecting} onclick={pickCloud}>
    <i class="ti {cloud.connecting ? 'ti-loader spin' : 'ti-brand-google-drive'}"></i><span><b>{t('wm.keepCloud')}</b><small>{t(hasCloudAccount() ? 'wm.keepCloudHint' : 'wm.keepCloudLogin')}</small></span><span class="st-switch" class:on={toCloud} aria-hidden="true"></span>
  </button>
  {#if cloud.connecting}<button class="btn btn-ghost btn-sm" onclick={cancelConnect}>{t('cancel')}</button>{/if}
  {#if toCloud && accounts.length}
    <div class="acc"><span>{t('cloud.account')}</span><StSelect ariaLabel={t('cloud.account')} value={account} options={accounts.map((a) => ({ value: a.id, label: a.email }))} disabled={busy} onchange={(v) => (account = v)} /></div>
  {/if}
  {#if !keepLocal && !toCloud}<p class="warn red"><i class="ti ti-alert-octagon"></i> {t('wm.deleteForever')}</p>{/if}
  {#if busy}
    <div class="prog" role="status"><span>{t('wm.stage.' + (stage || 'prepare'))}{percent >= 0 ? ` ${percent}%` : ''}</span><div><i style="width:{percent >= 0 ? percent : 100}%" class:wait={percent < 0}></i></div></div>
  {/if}

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={busy}>{t('cancel')}</button>
    <button class="btn del" onclick={remove} disabled={busy || (toCloud && !account)}><i class="ti {busy ? 'ti-loader spin' : 'ti-trash'}"></i> {t(keepLocal || toCloud ? 'wm.saveAndDelete' : 'wm.deleteGo')}</button>
  {/snippet}
</UiModal>

<style>
  .who { display: flex; align-items: center; gap: 12px; }
  .who img, .ic { width: 50px; height: 50px; flex: none; border-radius: 12px; image-rendering: pixelated; }
  .ic { display: grid; place-items: center; font-size: 23px; background: var(--hover); color: var(--text-mute); }
  .who div { min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .who b { font-size: 15px; }
  .who span { font-size: 12px; color: var(--text-mute); overflow-wrap: anywhere; }
  h4 { margin: 18px 0 8px; font: 700 13px var(--font-ui); }
  .opt { display: flex; align-items: center; gap: 12px; width: 100%; margin-bottom: 8px; padding: 12px 14px; border-radius: 14px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .opt:hover:not(:disabled) { border-color: var(--border-hi); }
  .opt.on { border-color: color-mix(in srgb, var(--orange) 50%, transparent); }
  .opt > i { font-size: 20px; color: var(--text-dim); }
  .opt.on > i { color: var(--orange); }
  .opt > span:nth-child(2) { flex: 1; display: flex; flex-direction: column; gap: 3px; }
  .opt b { font-size: 13.5px; }
  .opt small { font-size: 12px; color: var(--text-mute); }
  .acc { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 2px 4px 8px; font-size: 13px; }
  .warn { display: flex; align-items: center; gap: 9px; margin: 10px 0 0; padding: 10px 12px; border-radius: 12px; font-size: 12.5px; background: rgba(245, 158, 11, .1); border: 1px solid rgba(245, 158, 11, .28); }
  .warn i { color: var(--yellow); font-size: 17px; }
  .warn.red { background: rgba(239, 68, 68, .1); border-color: rgba(239, 68, 68, .3); }
  .warn.red i { color: var(--red); }
  .prog { margin-top: 12px; font-size: 12.5px; color: var(--text-mute); }
  .prog div { height: 6px; margin-top: 7px; border-radius: 3px; overflow: hidden; background: var(--hover-strong); }
  .prog i { display: block; height: 100%; border-radius: 3px; background: var(--orange); transition: width .2s; }
  .prog i.wait { opacity: .5; animation: blink 1.1s ease-in-out infinite alternate; }
  @keyframes blink { to { opacity: 1; } }
  .del { background: var(--red); color: #fff; }
</style>
