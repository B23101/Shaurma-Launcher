<script lang="ts">
  import EmptyState from '../ui/EmptyState.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import ConnectPrompt from './ConnectPrompt.svelte'
  import { onDestroy, onMount } from 'svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { formatAgo, formatBytes, formatDateTime } from '../ui/format'
  import { cloud, hasCloudAccount, installCloud, refreshCloudStatus } from './cloudStore.svelte'
  import { groupCloud, originOf, variantName } from './groups'
  import type { CloudEntry } from '../types'

  // Розділ «Хмара» у створенні: нова збірка чи сервер одразу прив'язані до вибраної копії.
  let { kind }: { kind: 'build' | 'server' } = $props()

  let account = $state('')
  let list = $state.raw<CloudEntry[] | null>(null)
  let failed = $state('')
  let query = $state('')
  let versions = $state.raw<Record<string, { value: string; label: string }[]>>({})
  let picked = $state<Record<string, string>>({})
  let unfolded = $state<Record<string, boolean>>({})
  let gone = false
  onDestroy(() => { gone = true })

  $effect(() => {
    const accounts = cloud.status?.accounts ?? []
    if (accounts.length && !accounts.some((a) => a.id === account)) account = cloud.status!.active || accounts[0].id
  })

  let seq = 0
  async function load() {
    const a = account, n = ++seq
    if (!a) return
    failed = ''
    try {
      const all = (await App.CloudList(a)) ?? []
      if (n === seq) list = all.filter((e) => e.kind === kind)
    } catch (e: any) { if (n === seq) failed = String(e?.message ?? e) }
  }
  $effect(() => { if (account) { list = null; void load() } })
  onMount(() => {
    void refreshCloudStatus()
    return on('cloud:changed', () => void load())
  })
  // Інший ПК про завершення не повідомить: поки копія зайнята, список перевіряється сам.
  $effect(() => {
    if (!list?.some((e) => e.busy)) return
    const timer = setTimeout(() => void load(), 15000)
    return () => clearTimeout(timer)
  })

  const rows = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return groupCloud(list ?? []).filter((g) => [g.item, ...g.variants].some((e) => `${e.name} ${e.meta?.origin ?? ''}`.toLowerCase().includes(q)))
  })
  const latest = { value: '', label: t('cp.latest') }

  // Стани копії читаються лише тоді, коли їх справді хочуть вибрати.
  async function history(e: CloudEntry) {
    if (versions[e.id]) return
    versions = { ...versions, [e.id]: [latest] }
    try {
      const h = (await App.CloudItemHistory(account, e.id)) ?? []
      versions = { ...versions, [e.id]: [latest, ...h.slice(1).map((x) => ({ value: x.id, label: formatDateTime(x.at) }))] }
    } catch (err: any) { toast(String(err?.message ?? err), 'error', 6000) }
  }
</script>

<div class="pick">
  {#if !hasCloudAccount()}
    <ConnectPrompt />
  {:else}
    <p class="lead">{t(kind === 'server' ? 'cloud.pickServer' : 'cloud.pickPack')}</p>
    <div class="tools">
      <input class="st-input" placeholder={t('cp.search')} aria-label={t('cp.search')} bind:value={query} />
      {#if (cloud.status?.accounts.length ?? 0) > 1}
        <StSelect ariaLabel={t('cloud.account')} minWidth="220px" value={account} options={cloud.status!.accounts.map((a) => ({ value: a.id, label: a.email }))} onchange={(v) => (account = v)} />
      {/if}
    </div>
    {#if failed}
      <EmptyState icon="ti-cloud-off" title={failed} />
      <button class="btn btn-ghost again" onclick={load}><i class="ti ti-refresh"></i> {t('wb.refresh')}</button>
    {:else if !list}
      <p class="lead"><i class="ti ti-loader spin"></i> {t('cloud.checking')}</p>
    {:else if !rows.length}
      <EmptyState icon="ti-cloud" title={t(list.length ? 'wm.nothing' : 'cloud.empty')} hint={list.length ? '' : t('cp.emptyHint')} />
    {/if}
    {#each rows as { item: e, variants } (e.id)}
      {@const percent = cloud.installs[e.id]}
      <article class:art={!!e.meta?.banner} style="--c:{e.meta?.color || 'var(--orange)'}">
        {#if e.meta?.banner}<img class="banner" src={e.meta.banner} alt="" />{/if}
        {#if e.meta?.icon}<img class="logo" src={e.meta.icon} alt="" />{:else}<span class="ic"><i class="ti {e.meta?.preset || (kind === 'server' ? 'ti-server-2' : e.meta?.variant ? 'ti-versions' : 'ti-box')}"></i></span>{/if}
        <div class="tx">
          <b>{e.name}</b>
          {#if originOf(e)}<span><i class="ti ti-versions"></i> {originOf(e)}</span>{/if}
          <span class="tags">
            {#each [e.meta?.mc, e.meta?.loader || e.meta?.core, formatBytes(e.size)].filter(Boolean) as tag (tag)}<span>{tag}</span>{/each}
          </span>
          <span>{[e.deviceName, formatAgo(e.at)].filter(Boolean).join(' · ')}</span>
          {#if e.locals}<span class="have"><i class="ti ti-link"></i> {t('cloud.alreadyHere', { n: e.locals })}</span>{/if}
          {#if variants.length}
            <button type="button" class="unfold" aria-expanded={!!unfolded[e.id]} onclick={() => (unfolded[e.id] = !unfolded[e.id])}>
              <i class="ti ti-chevron-{unfolded[e.id] ? 'down' : 'right'}"></i> {t('cloud.multi', { n: variants.length })}
            </button>
          {/if}
        </div>
        {#if percent !== undefined}
          <span class="pct"><i class="ti ti-loader spin"></i> {percent >= 0 ? `${percent}%` : ''}</span>
          <button class="btn btn-ghost btn-sm" onclick={() => App.CloudCancel('install', e.id)}>{t('cancel')}</button>
        {:else if e.busy}
          <span class="wait" role="status"><i class="ti ti-loader spin"></i> {t('cloud.copyBusy', { device: e.busy })}</span>
        {:else}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <span onpointerenter={() => void history(e)} onfocusin={() => void history(e)}>
            <StSelect ariaLabel={t('cp.versions')} minWidth="180px" value={picked[e.id] ?? ''} options={versions[e.id] ?? [latest]} onchange={(v) => (picked[e.id] = v)} />
          </span>
          <button class="btn btn-primary btn-sm" onclick={() => void installCloud(account, e, picked[e.id] ?? '', () => gone)}>
            <i class="ti ti-cloud-download"></i> {t(e.locals ? 'cloud.oneMore' : 'cloud.createHere')}
          </button>
        {/if}
        {#if variants.length && unfolded[e.id]}
          <ul class="members">
            {#each [e, ...variants] as v (v.id)}
              <li>
                <b>{v.id === e.id ? t('multi.main') : variantName(v)}</b>
                <span>{[v.meta?.mc, v.meta?.loader].filter(Boolean).join(' ')}</span>
                <span class="size">{formatBytes(v.size)}</span>
                {#if v.id !== e.id}
                  {#if v.id in cloud.installs}<span class="pct"><i class="ti ti-loader spin"></i></span>
                  {:else}<button type="button" class="btn btn-ghost btn-sm" disabled={!!v.busy} onclick={() => void installCloud(account, v, '', () => gone, true)}>{t('cloud.alone')}</button>{/if}
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      </article>
    {/each}
  {/if}
</div>

<style>
  .pick { display: flex; flex-direction: column; gap: 10px; max-width: 980px; }
  .lead { margin: 0 0 2px; font-size: 13px; color: var(--text-mute); }
  .again { align-self: center; }
  .tools { display: flex; gap: 10px; }
  .tools input { flex: 1; min-width: 0; }
  article { position: relative; isolation: isolate; overflow: hidden; display: flex; align-items: center; flex-wrap: wrap; gap: 14px; padding: 16px; border-radius: 16px;
    border: 1px solid color-mix(in srgb, var(--c) 32%, var(--border));
    background: linear-gradient(100deg, color-mix(in srgb, var(--c) 16%, var(--bg-card)), var(--bg-card) 62%); }
  article:hover { border-color: color-mix(in srgb, var(--c) 65%, var(--border)); }
  .banner { position: absolute; inset: 0 0 0 auto; width: 65%; height: 100%; object-fit: cover; z-index: -1; opacity: .5;
    -webkit-mask-image: linear-gradient(90deg, transparent, #000 70%); mask-image: linear-gradient(90deg, transparent, #000 70%); }
  .logo, .ic { width: 68px; height: 68px; flex: none; border-radius: 16px; }
  .logo { object-fit: cover; }
  .ic { display: grid; place-items: center; font-size: 32px; color: var(--c); background: color-mix(in srgb, var(--c) 18%, var(--bg-card)); }
  .tx { flex: 1; min-width: 220px; display: flex; flex-direction: column; align-items: flex-start; gap: 5px; }
  .tx b { font-size: 16px; overflow-wrap: anywhere; }
  .tx span { font-size: 12px; color: var(--text-mute); }
  .tags { display: flex; flex-wrap: wrap; gap: 6px; }
  .tags span { padding: 2px 8px; border-radius: 7px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text); font-weight: 600; }
  .have { color: var(--green) !important; }
  .wait { max-width: 300px; font-size: 13px; color: var(--yellow); }
  .pct { font: 600 13px var(--font-mono); }
  .unfold { padding: 0; border: 0; background: none; color: var(--text); font: 600 12px var(--font-ui); cursor: pointer; }
  .members { flex-basis: 100%; list-style: none; margin: 0; padding: 0; }
  .members li { display: flex; align-items: center; gap: 12px; min-height: 36px; border-top: 1px solid var(--border); font-size: 13px; }
  .members span { font-size: 12px; color: var(--text-mute); }
  .members .size { margin-left: auto; font-weight: 600; }
</style>
