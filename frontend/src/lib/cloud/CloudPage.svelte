<script lang="ts">
  import { onMount } from 'svelte'
  import { slide } from 'svelte/transition'
  import StSelect from '../ui/StSelect.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import ImportWorldModal from '../worlds/ImportWorldModal.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatAgo, formatBytes, formatDateTime } from '../ui/format'
  import { cloud, hasCloudAccount, installCloud, openCloud, openCloudItem, refreshCloudStatus } from './cloudStore.svelte'
  import { groupCloud, originOf, variantName, type CloudGroup } from './groups'
  import type { CloudKind } from '../types'
  import type { CloudItem, CloudOverview } from '../worlds/types'

  interface Owner { kind: CloudKind; id: string; name: string }
  let { owners, onopen }: {
    /** Збірки й сервери цього ПК: куди можна взяти світ. */
    owners: Owner[]
    /** world — тека світу, який треба показати й підсвітити. */
    onopen: (kind: CloudKind, id: string, world?: string) => void
  } = $props()

  type Filter = 'all' | 'build' | 'server' | 'world'
  const look = { build: { icon: 'ti-box', color: '#ff901e' }, server: { icon: 'ti-server', color: '#3b82f6' }, world: { icon: 'ti-world', color: '#10b981' } }

  let account = $state('')
  let views = $state.raw<Record<string, CloudOverview>>({})
  let loading = $state(false)
  let failed = $state('')
  let filter = $state<Filter>('all')
  let query = $state('')
  let sort = $state<'date' | 'size' | 'name'>('date')
  let open = $state('')
  let history = $state.raw<Record<string, { id: string; at: string }[]>>({})
  let removing = $state('')
  let openVersions = $state('')
  let target = $state.raw<{ item: CloudItem; owner: Owner | null } | null>(null)
  let ownerQuery = $state('')

  const view = $derived(views[account] ?? null)
  const fail = (e: any) => toast(String(e?.message ?? e), 'error', 8000)
  const titleOf = (i: CloudItem) => i.meta?.levelName || i.name
  const fromOf = (i: CloudItem) => (i.meta?.ownerName
    ? t(i.meta.ownerKind === 'server' ? 'cp.fromServer' : 'cp.fromPack', { name: i.meta.ownerName })
    : t('cp.fromUnknown'))

  // Показуємо попередній знімок одразу, свіжі дані підставляються, коли прийдуть.
  async function load() {
    const a = account
    if (!a) return
    loading = true; failed = ''
    try { const v = await App.GetCloudOverview(a); views = { ...views, [a]: v } }
    catch (e: any) { if (a === account) failed = String(e?.message ?? e) }
    finally { if (a === account) loading = false }
  }
  $effect(() => {
    const list = cloud.status?.accounts ?? []
    if (list.length && !list.some((a) => a.id === account)) account = cloud.status!.active || list[0].id
  })
  $effect(() => { if (account) void load() })
  onMount(() => {
    void refreshCloudStatus()
    const offs = [
      on('cloud:changed', () => void load()),
    ]
    return () => offs.forEach((f) => f())
  })

  // Інший ПК про завершення не повідомить: поки копія зайнята, список перевіряється сам.
  $effect(() => {
    if (!view?.items.some((i) => i.busy)) return
    const timer = setTimeout(() => void load(), 15000)
    return () => clearTimeout(timer)
  })
  const items = $derived((view?.items ?? []).filter((i) => !cloud.gone.includes(i.id)))
  const groups = $derived(groupCloud(items))
  const parts = $derived((['build', 'server', 'world'] as const).map((k) => {
    const list = items.filter((i) => i.kind === k)
    return { kind: k, n: groups.filter((g) => g.item.kind === k).length, bytes: list.reduce((s, i) => s + (i.stored ?? i.size), 0) }
  }))
  // Частки копій приводяться до справжнього місця на Диску: там дані стиснені.
  const raw = $derived(parts.reduce((s, p) => s + p.bytes, 0) || 1)
  const share = (b: number) => (view?.limit ? ((b / raw) * view.ours / view.limit) * 100 : 0)
  const otherPct = $derived(view?.limit ? (Math.max(view.used - view.ours, 0) / view.limit) * 100 : 0)
  const usedPct = $derived(view?.limit ? (view.used / view.limit) * 100 : 0)

  const rows = $derived.by(() => {
    const q = query.trim().toLowerCase()
    const found = (i: CloudItem) => [titleOf(i), i.name, i.meta?.ownerName, i.meta?.origin, i.deviceName, i.meta?.mc].some((s) => s?.toLowerCase().includes(q))
    const newest = (g: CloudGroup<CloudItem>) => Math.max(...[g.item, ...g.variants].map((i) => Date.parse(i.at)))
    return groups.filter((g) => (filter === 'all' || g.item.kind === filter) && (!q || [g.item, ...g.variants].some(found)))
      .sort((a, b) => sort === 'size' ? b.item.size - a.item.size : sort === 'name' ? titleOf(a.item).localeCompare(titleOf(b.item)) : newest(b) - newest(a))
  })

  async function loadHistory(i: CloudItem) {
    if (history[i.id]) return
    const h = await App.CloudItemHistory(account, i.id).catch((e) => { fail(e); return [] })
    history = { ...history, [i.id]: h ?? [] }
  }
  function toggle(g: CloudGroup<CloudItem>) {
    open = open === g.item.id ? '' : g.item.id
    openVersions = ''
    // У мультизбірки версії читаються окремо для кожного учасника, коли їх відкриють.
    if (open && !g.variants.length) void loadHistory(g.item)
  }
  function toggleVersions(i: CloudItem) {
    openVersions = openVersions === i.id ? '' : i.id
    if (openVersions) void loadHistory(i)
  }
  const extract = (i: CloudItem) => void installCloud(account, i, '', () => true, true)
  const install = (i: CloudItem, snapshot = '') => void installCloud(account, i, snapshot, () => true)
  async function remove(i: CloudItem, variants: CloudItem[] = []) {
    const message = variants.length ? t('cloud.deleteGroupMsg', { n: variants.length }) : t('cloud.deleteMsg')
    if (!(await confirmDialog(t('cloud.deleteTitle', { name: titleOf(i) }), message, { confirmLabel: t('cloud.delete'), cancelLabel: t('cancel'), danger: true }))) return
    removing = i.id
    try {
      // Головна прибирається останньою: обірване прибирання не лишить варіанти без неї.
      for (const x of [...variants, i]) {
        await App.CloudDelete(account, x.id)
        cloud.gone.push(x.id)
      }
      toast(t('cp.removed'), 'success')
    } catch (e) { fail(e) }
    finally { removing = '' }
    void load()
  }
  async function removeVersion(i: CloudItem, v: { id: string; at: string }) {
    if (!(await confirmDialog(t('wb.cloudDeleteTitle', { date: formatDateTime(v.at) }), t('wb.cloudDeleteMsg'), { confirmLabel: t('wb.cloudDelete'), cancelLabel: t('cancel') }))) return
    try {
      await App.CloudDeleteVersion(account, i.id, v.id)
      history = { ...history, [i.id]: (history[i.id] ?? []).filter((x) => x.id !== v.id) }
    } catch (e) { fail(e) }
  }
  function openHere(i: CloudItem) {
    const world = i.kind === 'world'
    const server = world ? i.meta?.ownerKind === 'server' : i.kind === 'server'
    onopen(server ? 'server' : 'pack', (world ? i.ownerId || i.localId : i.localId || i.ownerId)!, world ? i.name : undefined)
  }
  function take(i: CloudItem) {
    ownerQuery = ''
    const own = owners.find((o) => o.id === i.ownerId)
    target = { item: i, owner: own ?? null }
  }
  const targets = $derived(owners.filter((o) => o.name.toLowerCase().includes(ownerQuery.trim().toLowerCase())))
  const facts = (i: CloudItem): [string, string | undefined][] => [
    [t(i.meta?.ownerKind === 'server' ? 'cp.f.server' : 'cp.f.pack'), i.kind === 'world' ? i.meta?.ownerName : undefined],
    [t('cp.f.game'), [i.meta?.gameVersion || i.meta?.mc, i.meta?.loader || i.meta?.core].filter(Boolean).join(' ')],
    [t('cp.f.device'), i.deviceName],
    [t('cp.f.launcher'), i.meta?.launcher],
    [t('cp.f.folder'), i.kind === 'world' ? i.name : undefined],
    [t('cp.f.saved'), formatDateTime(i.at)],
  ]
</script>

{#snippet installing(i: CloudItem)}
  {@const percent = cloud.installs[i.id]}
  <button class="btn btn-ghost btn-sm" onclick={() => App.CloudCancel('install', i.id)}><i class="ti ti-loader spin"></i> {percent >= 0 ? `${percent}%` : ''} {t('cancel')}</button>
{/snippet}
{#snippet versions(i: CloudItem)}
  {#if !history[i.id]}<p><i class="ti ti-loader spin"></i></p>
  {:else}
    <ol>
      {#each history[i.id] as v, n (v.id)}
        <li><i class="dot"></i><b>{formatDateTime(v.at)}</b><span>{n === 0 ? t('cp.latest') : formatAgo(v.at)}</span>
          {#if i.kind !== 'world' && !i.meta?.variantOf && !i.busy && !(i.id in cloud.installs)}<button class="ibtn sm" onclick={() => install(i, v.id)} aria-label={t('cloud.separate')} use:launcherTip={t('cloud.separate')}><i class="ti ti-copy-plus"></i></button>{/if}
          {#if history[i.id].length > 1}<button class="ibtn sm red" onclick={() => removeVersion(i, v)} aria-label={t('wb.cloudDelete')} use:launcherTip={t('wb.cloudDelete')}><i class="ti ti-trash"></i></button>{/if}</li>
      {/each}
    </ol>
  {/if}
{/snippet}

<div class="cp">
  {#if hasCloudAccount()}
    <section class="usage" aria-label={t('cp.usage')}>
      <div class="u-top">
        {#if view}
          <b>{formatBytes(view.used)}</b>
          <span>{view.limit ? t('cp.of', { total: formatBytes(view.limit), free: formatBytes(Math.max(view.limit - view.used, 0)) }) : t('cp.noLimit')}</span>
          <span class="gap"></span><span class="ours">{t('cloud.ours', { size: formatBytes(view.ours) })}</span>
        {:else if failed}<span class="bad">{failed}</span>
        {:else}<span>{t('cloud.counting')}</span>{/if}
      </div>
      <div class="meter" class:full={usedPct > 92} class:wait={!view && !failed}>
        {#each parts as p (p.kind)}<i style="width:{share(p.bytes)}%;background:{look[p.kind].color}"></i>{/each}
        <i class="other" style="width:{otherPct}%"></i>
      </div>
      <div class="legend">
        {#each parts as p (p.kind)}<span><i style="background:{look[p.kind].color}"></i>{t('cp.k.' + p.kind)} <b>{p.n}</b></span>{/each}
        <span><i class="other"></i>{t('cp.other')}</span>
      </div>
      {#if view?.limit && usedPct > 92}<p class="bad"><i class="ti ti-alert-triangle"></i> {t('cp.almostFull')}</p>{/if}
    </section>

    <div class="tools">
      <div class="seg" role="tablist">
        {#each ['all', 'build', 'server', 'world'] as f (f)}
          <button role="tab" aria-selected={filter === f} class:on={filter === f} onclick={() => (filter = f as Filter)}>{t('cp.k.' + f)}</button>
        {/each}
      </div>
      <label class="search"><i class="ti ti-search"></i><input bind:value={query} placeholder={t('cp.search')} aria-label={t('cp.search')} /></label>
      <span class="gap"></span>
      <StSelect ariaLabel={t('cloud.account')} value={account} options={cloud.status!.accounts.map((a) => ({ value: a.id, label: a.email }))} minWidth="220px" onchange={(v) => (account = v)} />
      <button class="ibtn" onclick={load} disabled={loading} aria-label={t('wb.refresh')} use:launcherTip={t('wb.refresh')}><i class="ti {loading ? 'ti-loader spin' : 'ti-refresh'}"></i></button>
      <StSelect ariaLabel={t('cp.sort')} value={sort} minWidth="150px" options={['date', 'size', 'name'].map((v) => ({ value: v, label: t('cp.s.' + v) }))} onchange={(v) => (sort = v as typeof sort)} />
    </div>

    <div class="list">
      {#if !view && loading}
        {#each [0, 1, 2, 3] as n (n)}<div class="ghost" style="animation-delay:{n * 90}ms"></div>{/each}
      {:else if view && !items.length}<EmptyState icon="ti-cloud-off" title={t('cloud.empty')} hint={t('cp.emptyHint')} />
      {:else if view && !rows.length}<EmptyState compact icon="ti-search-off" title={t('wm.nothing')} />{/if}
      {#each rows as g (g.item.id)}
        {@const i = g.item}
        {@const l = look[i.kind]}
        <article class:open={open === i.id} class:removing={removing === i.id} style="--c:{l.color}">
          <div class="row">
            <button class="item-main" onclick={() => toggle(g)} aria-expanded={open === i.id}>
              {#if i.meta?.icon}<img src={i.meta.icon} alt="" />{:else}<span class="ic"><i class="ti {l.icon}"></i></span>{/if}
              <span class="tx">
                <b>{titleOf(i)}<span class="kind">{g.variants.length ? t('cloud.multi', { n: g.variants.length }) : t('cp.one.' + i.kind)}</span></b>
                <span>{[originOf(i), i.kind === 'world' ? fromOf(i) : '', i.meta?.gameVersion || i.meta?.mc, i.deviceName, formatAgo(i.at)].filter(Boolean).join(' · ')}</span>
              </span>
              <span class="size">{formatBytes(i.size)}</span>
              <i class="ti ti-chevron-down chev"></i>
            </button>
            {#if removing === i.id}
              <span class="leaving" role="status"><i class="ti ti-loader spin"></i> {t('cp.removing')}</span>
            {:else if i.id in cloud.installs}
              {@render installing(i)}
            {:else if i.busy}
              <span class="leaving" role="status"><i class="ti ti-loader spin"></i> {t('cloud.copyBusy', { device: i.busy })}</span>
            {:else if i.kind === 'world'}
              <button class="btn btn-primary btn-sm" onclick={() => take(i)}><i class="ti ti-download"></i> {t('cp.takeWorld')}</button>
            {:else if i.localId}
              <button class="btn btn-ghost btn-sm" onclick={() => openCloud(i.kind === 'server' ? 'server' : 'pack', i.localId!, i.name)}><i class="ti ti-cloud"></i> {t('cp.manage')}</button>
              <button class="btn btn-ghost btn-sm" onclick={() => install(i)} use:launcherTip={t('cloud.oneMoreTip')}><i class="ti ti-download"></i> {t('cloud.localCopy')}</button>
            {:else}
              <button class="btn btn-ghost btn-sm" onclick={() => openCloudItem(account, i)}><i class="ti ti-git-branch"></i> {t('cloud.tab.history')}</button>
              <button class="btn btn-primary btn-sm" onclick={() => install(i)}><i class="ti ti-download"></i> {t('cloud.installHere')}</button>
            {/if}
            <button class="ibtn red" onclick={() => remove(i, g.variants)} disabled={i.id in cloud.installs || !!removing || !!i.busy} aria-label={t('cloud.delete')} use:launcherTip={t('cloud.delete')}><i class="ti {removing === i.id ? 'ti-loader spin' : 'ti-trash'}"></i></button>
          </div>
          {#if open === i.id}
            <div class="more" transition:slide={{ duration: 180 }}>
              <dl>
                {#each facts(i).filter((f) => f[1]) as [k, v] (k)}<div><dt>{k}</dt><dd>{v}</dd></div>{/each}
                <div><dt>{t('cp.f.here')}</dt><dd>
                  {#if i.localId || i.ownerId}<button class="link" onclick={() => openHere(i)}>{t('cp.openOwner')}</button>
                  {:else}{t(i.kind === 'world' ? 'cp.ownerGone' : 'cp.notHere')}{/if}
                </dd></div>
              </dl>
              {#if g.variants.length}
                <h4>{t('cloud.members')}</h4>
                {#each [i, ...g.variants] as v (v.id)}
                  <div class="member">
                    <button class="m-main" onclick={() => toggleVersions(v)} aria-expanded={openVersions === v.id}>
                      <i class="ti {v.id === i.id ? 'ti-box' : 'ti-versions'}"></i>
                      <b>{v.id === i.id ? t('multi.main') : variantName(v)}</b>
                      <span>{[v.meta?.mc, v.meta?.loader, formatAgo(v.at)].filter(Boolean).join(' · ')}</span>
                      <span class="size">{formatBytes(v.size)}</span>
                    </button>
                    {#if v.id !== i.id}
                      {#if v.id in cloud.installs}
                        {@render installing(v)}
                      {:else if !v.busy}
                        {#if v.localId}<button class="btn btn-ghost btn-sm" onclick={() => openCloud('pack', v.localId!, v.name)}>{t('cp.manage')}</button>
                        {:else if i.localId}<button class="btn btn-ghost btn-sm" onclick={() => install(v)}>{t('cloud.addHere')}</button>{/if}
                        <button class="btn btn-ghost btn-sm" onclick={() => extract(v)} use:launcherTip={t('cloud.aloneTip')}><i class="ti ti-package-export"></i> {t('cloud.alone')}</button>
                        <button class="ibtn red" onclick={() => remove(v)} disabled={!!removing} aria-label={t('cloud.delete')} use:launcherTip={t('cloud.delete')}><i class="ti {removing === v.id ? 'ti-loader spin' : 'ti-trash'}"></i></button>
                      {/if}
                    {/if}
                  </div>
                  {#if openVersions === v.id}{@render versions(v)}{/if}
                {/each}
              {:else}
                <h4>{t('cp.versions')}</h4>
                {@render versions(i)}
              {/if}
            </div>
          {/if}
        </article>
      {/each}
    </div>
  {/if}
</div>

{#if target && !target.owner}
  <UiModal open title={t('cp.whereTo')} subtitle={titleOf(target.item)} icon="ti-download" size="lg" onclose={() => (target = null)}>
    <label class="search wide"><i class="ti ti-search"></i><input bind:value={ownerQuery} placeholder={t('cp.ownerSearch')} aria-label={t('cp.ownerSearch')} /></label>
    <div class="owners">
      {#each targets as o (o.kind + o.id)}
        <button onclick={() => (target = { item: target!.item, owner: o })}><i class="ti {o.kind === 'server' ? 'ti-server' : 'ti-box'}"></i> {o.name}</button>
      {:else}<p>{t('wm.nothing')}</p>{/each}
    </div>
  </UiModal>
{:else if target?.owner}
  <ImportWorldModal kind={target.owner.kind} id={target.owner.id} owner={target.owner.name} taken={[]} cloudItem={target.item} cloudAccount={account} onclose={() => (target = null)} onimported={() => {}} />
{/if}

<style>
  .cp { display: flex; flex-direction: column; gap: 14px; }
  .usage { padding: 16px 18px; border: 1px solid var(--border); border-radius: 18px; background: var(--bg-card); }
  .u-top { display: flex; align-items: baseline; flex-wrap: wrap; gap: 10px; font-size: 13px; color: var(--text-mute); }
  .u-top b { font: 800 22px var(--font-ui); color: var(--text); font-variant-numeric: tabular-nums; }
  .ours { color: var(--text); font-weight: 600; }
  .meter { display: flex; gap: 2px; height: 14px; margin: 12px 0; border-radius: 7px; overflow: hidden; background: var(--bg-input-hi); }
  .meter i { min-width: 0; transition: width .6s var(--ease-out); }
  .meter i.other, .legend i.other { background: var(--text-dim); opacity: .55; }
  .meter.wait { animation: pulse 1.2s ease-in-out infinite alternate; }
  @keyframes pulse { to { opacity: .45; } }
  .legend { display: flex; flex-wrap: wrap; gap: 6px 18px; font-size: 12px; color: var(--text-mute); }
  .legend span { display: inline-flex; align-items: center; gap: 7px; }
  .legend i { width: 10px; height: 10px; border-radius: 3px; }
  .legend b { color: var(--text); }
  .bad { margin: 10px 0 0; font-size: 12.5px; color: var(--red); }
  .tools { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
  .gap { flex: 1; }
  .seg { display: flex; gap: 3px; padding: 3px; border-radius: 12px; background: var(--bg-input); border: 1px solid var(--border); }
  .seg button { padding: 7px 14px; border: 0; border-radius: 9px; background: none; color: var(--text-mute); font: 600 12.5px var(--font-ui); cursor: pointer; }
  .seg button.on { background: var(--bg-card); color: var(--text); box-shadow: 0 1px 4px rgba(0,0,0,.25); }
  .search { display: flex; align-items: center; gap: 8px; width: 260px; height: 38px; padding: 0 12px; border-radius: 11px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text-dim); }
  .search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); font: 500 13px var(--font-ui); }
  .search.wide { width: 100%; box-sizing: border-box; margin-bottom: 10px; }
  .list { display: flex; flex-direction: column; gap: 8px; }
  .ghost { height: 68px; border-radius: 16px; background: var(--bg-card); animation: pulse .9s ease-in-out infinite alternate; }
  article { border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); transition: border-color .15s; animation: rise .24s var(--ease-out) both; }
  @keyframes rise { from { opacity: 0; transform: translateY(6px); } }
  article:hover, article.open { border-color: color-mix(in srgb, var(--c) 45%, transparent); }
  article.removing .item-main { opacity: .45; }
  .leaving { display: inline-flex; align-items: center; gap: 8px; font: 600 12.5px var(--font-ui); color: var(--text-mute); }
  .row { display: flex; align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: 8px; padding: 10px 12px; }
  .item-main { flex: 1 1 340px; min-width: 0; display: flex; align-items: center; gap: 13px; padding: 0; border: 0; background: none; color: var(--text); text-align: left; cursor: pointer; font: inherit; }
  .item-main img, .ic { width: 46px; height: 46px; flex: none; border-radius: 12px; image-rendering: pixelated; }
  .ic { display: grid; place-items: center; font-size: 22px; color: var(--c); background: color-mix(in srgb, var(--c) 14%, transparent); }
  .tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .tx b { font: 700 14px var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tx > span { font-size: 12px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .kind { margin-left: 9px; padding: 2px 8px; border-radius: 999px; font: 600 11px var(--font-ui); color: var(--c); background: color-mix(in srgb, var(--c) 13%, transparent); }
  .size { font: 600 12.5px var(--font-ui); color: var(--text-mute); font-variant-numeric: tabular-nums; }
  .chev { color: var(--text-dim); transition: transform .2s; }
  .open .chev { transform: rotate(180deg); }
  .ibtn { width: 34px; height: 34px; flex: none; display: grid; place-items: center; border-radius: 10px; border: 1px solid var(--border); background: none; color: var(--text-mute); font-size: 16px; cursor: pointer; }
  .ibtn:hover:not(:disabled) { background: var(--hover); color: var(--text); }
  .ibtn.red:hover:not(:disabled) { color: var(--red); background: rgba(239, 68, 68, .1); }
  .ibtn.sm { width: 26px; height: 26px; border: 0; font-size: 14px; }
  .ibtn:disabled { opacity: .45; }
  .more { padding: 4px 16px 14px; border-top: 1px solid var(--border); }
  dl { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 12px 20px; margin: 12px 0; }
  dt { font-size: 11.5px; color: var(--text-dim); }
  dd { margin: 3px 0 0; font-size: 13px; overflow-wrap: anywhere; }
  .link { padding: 0; border: 0; background: none; color: var(--orange); font: 600 13px var(--font-ui); cursor: pointer; }
  h4 { margin: 14px 0 6px; font: 700 12.5px var(--font-ui); color: var(--text-mute); }
  ol { list-style: none; margin: 0; padding: 0; }
  li { position: relative; display: flex; align-items: center; gap: 12px; min-height: 32px; font-size: 12.5px; }
  li b { font-weight: 600; }
  li span { flex: 1; color: var(--text-mute); }
  .dot { width: 9px; height: 9px; border-radius: 50%; background: var(--c); }
  li:not(:last-child)::before { content: ''; position: absolute; left: 4px; top: 50%; width: 1px; height: 100%; background: var(--border-hi); }
  .member { display: flex; align-items: center; gap: 8px; min-height: 40px; border-bottom: 1px solid var(--border); }
  .m-main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 10px; padding: 8px 0; border: 0; background: none; color: var(--text); font: 500 13px var(--font-ui); text-align: left; cursor: pointer; }
  .m-main i { color: var(--text-dim); font-size: 16px; }
  .m-main b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .m-main > span { font-size: 12px; color: var(--text-mute); }
  .m-main .size { margin-left: auto; font-weight: 600; }
  .owners { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 7px; max-height: 50vh; overflow-y: auto; }
  .owners button { display: flex; align-items: center; gap: 10px; padding: 12px 14px; border-radius: 12px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text); font: 600 13px var(--font-ui); text-align: left; cursor: pointer; }
  .owners button:hover { border-color: var(--orange); }
  .owners i { color: var(--text-dim); font-size: 17px; }
</style>
