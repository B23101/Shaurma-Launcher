<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { recallCount, rememberCount } from '../ui/listMemory'
  import { onMount } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import ConnectPrompt from '../cloud/ConnectPrompt.svelte'
  import { App, on } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { formatAgo, formatBytes, formatDateTime, formatMegabytes } from '../ui/format'
  import { cloud, hasCloudAccount } from '../cloud/cloudStore.svelte'
  import { errText } from './worldStore.svelte'
  import type { CloudKind, WorldImportPreview } from '../types'
  import type { CloudItem, WorldCheck, WorldSource } from './types'

  // Три джерела світу — один шлях: вибрати, побачити, чи підійде, назвати, імпортувати.
  let { kind, id, owner, taken, cloudItem = null, cloudAccount = '', path = '', onclose, onimported }: {
    kind: CloudKind; id: string; owner: string; taken: string[]
    /** Світ, уже вибраний на сторінці хмари. */
    cloudItem?: CloudItem | null
    cloudAccount?: string
    /** Zip або тека, які перетягнули на список світів. */
    path?: string
    onclose: () => void
    onimported: () => void
  } = $props()

  type Pick = { from: 'file'; file: WorldImportPreview } | { from: 'local'; src: WorldSource } | { from: 'cloud'; item: CloudItem; account: string; snapshot: string }

  // svelte-ignore state_referenced_locally
  let tab = $state<'local' | 'cloud' | 'file'>(cloudItem ? 'cloud' : path ? 'file' : 'local')
  let sources = $state.raw<WorldSource[] | null>(null)
  let clouds = $state.raw<CloudItem[] | null>(null)
  // svelte-ignore state_referenced_locally
  let account = $state(cloudAccount || cloud.status?.active || '')
  let query = $state('')
  let pick = $state.raw<Pick | null>(null)
  let check = $state.raw<WorldCheck | null>(null)
  let checking = $state(false)
  let history = $state.raw<{ id: string; at: string }[]>([])
  let name = $state('')
  let busy = $state(false)
  let percent = $state(-1)
  let allMods = $state(false)

  const match = (...s: (string | undefined)[]) => { const q = query.trim().toLowerCase(); return !q || s.some((x) => x?.toLowerCase().includes(q)) }
  const localRows = $derived((sources ?? []).filter((s) => match(s.info.levelName, s.world, s.owner, s.mc)))
  const cloudRows = $derived((clouds ?? []).filter((c) => match(c.meta?.levelName, c.name, c.meta?.ownerName, c.deviceName)))
  const nameError = $derived.by(() => {
    const n = name.trim()
    if (!n) return t('wm.name.empty')
    if (!/^[A-Za-z0-9 ._()\-]+$/.test(n)) return t('wm.name.latin')
    if (/^[. ]|[. ]$/.test(n)) return t('wm.name.dot')
    if (taken.some((w) => w.toLowerCase() === n.toLowerCase())) return t('wb.nameTaken')
    return ''
  })

  onMount(() => {
    App.ListWorldSources(kind, id).then((s) => { sources = s ?? []; rememberCount('world-sources', sources.length) }).catch((e) => { sources = []; toast(errText(e), 'error', 6000) })
    if (cloudItem) void choose({ from: 'cloud', item: cloudItem, account, snapshot: '' })
    if (path) void look(path)
    const offs = [
      on(kind === 'server' ? 'server:world-import-progress' : 'world:import-progress', (p: any) => { if ((p?.serverId ?? p?.packId) === id) percent = p.percent ?? -1 }),
      on('cloud:progress', (p: any) => { if (pick?.from === 'cloud' && p?.id === pick.item.id && p.total > 0) percent = Math.min(100, Math.round((p.done / p.total) * 100)) }),
    ]
    return () => offs.forEach((f) => f())
  })
  $effect(() => {
    if (tab !== 'cloud' || !hasCloudAccount()) return
    const a = account || cloud.status!.active
    clouds = null
    App.GetCloudOverview(a).then((v) => { if (a === (account || cloud.status?.active)) { clouds = v.items.filter((i) => i.kind === 'world'); rememberCount('world-clouds', clouds.length) } }).catch((e) => { clouds = []; toast(errText(e), 'error', 8000) })
  })

  async function choose(p: Pick) {
    pick = p
    check = null; history = []; allMods = false
    if (p.from === 'file') { name = p.file.name; return }
    checking = true
    try {
      if (p.from === 'local') check = await App.CheckWorldCopy(p.src.kind, p.src.id, p.src.world, kind, id)
      else {
        const [c, h] = await Promise.all([App.CheckCloudWorld(p.account, p.item.id, p.snapshot, kind, id), App.CloudItemHistory(p.account, p.item.id)])
        check = c; history = h ?? []
      }
      name = check.name
    } catch (e) { toast(errText(e), 'error', 8000); pick = null }
    finally { checking = false }
  }
  async function file(from: 'zip' | 'folder') {
    try {
      const path = from === 'zip' ? await App.PickWorldZip() : await App.PickWorldFolder()
      if (path) await look(path)
    } catch (e) { toast(errText(e), 'error', 8000) }
  }
  async function look(path: string) {
    checking = true
    try {
      const f = kind === 'server' ? await App.PreviewWorldImport(id, path) : await App.PreviewPackWorldImport(id, path)
      await choose({ from: 'file', file: f })
    } catch (e) { toast(errText(e), 'error', 8000) }
    finally { checking = false }
  }
  async function run() {
    const p = pick!
    busy = true; percent = -1
    try {
      const n = name.trim()
      if (p.from === 'file') { if (kind === 'server') await App.ImportWorld(id, p.file.source, n); else await App.ImportPackWorld(id, p.file.source, n) }
      else if (p.from === 'local') await App.CopyWorldTo(p.src.kind, p.src.id, p.src.world, kind, id, n)
      else await App.ImportCloudWorld(p.account, p.item.id, p.snapshot, kind, id, n)
      toast(t('wm.imported', { world: n, owner }), 'success', 6000)
      onimported(); onclose()
    } catch (e) { toast(errText(e), 'error', 10000) }
    finally { busy = false }
  }

  const head = $derived.by(() => {
    if (!pick) return null
    if (pick.from === 'file') return { icon: '', title: pick.file.name, sub: `${pick.file.kind === 'zip' ? 'ZIP' : t('wm.folder')} · ${formatMegabytes(pick.file.sizeMB)}` }
    if (pick.from === 'local') return { icon: pick.src.icon, title: pick.src.info.levelName || pick.src.world, sub: `${pick.src.owner} · ${pick.src.info.version ?? pick.src.mc}` }
    const m = pick.item.meta ?? {}
    return { icon: m.icon, title: m.levelName || pick.item.name, sub: [m.ownerName, m.gameVersion || m.mc, pick.item.deviceName, formatBytes(pick.item.size)].filter(Boolean).join(' · ') }
  })
  const danger = $derived(check?.version === 'newer' || !!check?.missing.some((m) => m.blocks))
  const side = (s: { mc: string; loader?: string }) => [s.mc, s.loader && s.loader !== 'vanilla' ? s.loader : ''].filter(Boolean).join(' ')
</script>

<UiModal open title={t('wm.importTitle')} subtitle={t('wm.importInto', { owner })} icon="ti-download" size="xl" locked={busy} {onclose}>
  {#if !pick}
    <div class="tabs" role="tablist">
      {#each [['local', 'ti-box'], ['cloud', 'ti-cloud'], ['file', 'ti-file-zip']] as [x, icon] (x)}
        <button role="tab" aria-selected={tab === x} class:on={tab === x} onclick={() => { tab = x as typeof tab; query = '' }}><i class="ti {icon}"></i><b>{t('wm.src.' + x)}</b><small>{t('wm.src.' + x + 'Hint')}</small></button>
      {/each}
    </div>
    {#if tab === 'file' && checking}
      <div class="state"><i class="ti ti-loader spin"></i> {t('wm.searching')}</div>
    {:else if tab === 'file'}
      <div class="pickers">
        <button class="big" onclick={() => file('zip')}><i class="ti ti-file-zip"></i><b>{t('wm.pickZip')}</b></button>
        <button class="big" onclick={() => file('folder')}><i class="ti ti-folder"></i><b>{t('wm.pickFolder')}</b></button>
      </div>
    {:else if tab === 'cloud' && !hasCloudAccount()}<ConnectPrompt />
    {:else}
      <div class="find">
        <label><i class="ti ti-search"></i><input bind:value={query} placeholder={t('wm.worldSearch')} aria-label={t('wm.worldSearch')} /></label>
        {#if tab === 'cloud' && (cloud.status?.accounts.length ?? 0) > 1}
          <StSelect ariaLabel={t('cloud.account')} value={account || cloud.status!.active} options={cloud.status!.accounts.map((a) => ({ value: a.id, label: a.email }))} onchange={(v) => (account = v)} />
        {/if}
      </div>
      <div class="list">
        {#if tab === 'local'}
          {#if !sources}<SkeletonRows count={recallCount('world-sources', 4)} height={56} gap={6} icon={36} />{/if}
          {#each localRows as s (s.kind + s.id + s.world)}
            <button class="item" disabled={s.busy} onclick={() => choose({ from: 'local', src: s })}>
              {#if s.icon}<img src={s.icon} alt="" loading="lazy" />{:else}<span class="ic"><i class="ti ti-world"></i></span>{/if}
              <span class="tx"><b>{s.info.levelName || s.world}</b><span><i class="ti {s.kind === 'server' ? 'ti-server' : 'ti-box'}"></i> {s.owner} · {s.info.version ?? s.mc}{#if s.info.levelName && s.info.levelName !== s.world} · <i class="ti ti-folder"></i> {s.world}{/if}{#if s.info.lastPlayed} · {t('wb.lastPlayed', { date: formatAgo(new Date(s.info.lastPlayed).toISOString()) })}{/if}</span></span>
              {#if s.busy}<span class="tag">{t('wm.inGame')}</span>{:else}<i class="ti ti-chevron-right"></i>{/if}
            </button>
          {/each}
          {#if sources && !localRows.length}<div class="state">{t(query ? 'wm.nothing' : 'wm.noOther')}</div>{/if}
        {:else}
          {#if !clouds}<SkeletonRows count={recallCount('world-clouds', 3)} height={56} gap={6} icon={36} label={t('wb.checkingCloud')} />{/if}
          {#each cloudRows as c (c.id)}
            <button class="item" onclick={() => choose({ from: 'cloud', item: c, account: account || cloud.status!.active, snapshot: '' })}>
              {#if c.meta?.icon}<img src={c.meta.icon} alt="" />{:else}<span class="ic"><i class="ti ti-world"></i></span>{/if}
              <span class="tx"><b>{c.meta?.levelName || c.name}</b><span>{[c.meta?.ownerName, c.meta?.gameVersion || c.meta?.mc, c.deviceName, formatAgo(c.at), formatBytes(c.size)].filter(Boolean).join(' · ')}</span></span>
              <i class="ti ti-chevron-right"></i>
            </button>
          {/each}
          {#if clouds && !cloudRows.length}<div class="state">{t(query ? 'wm.nothing' : 'wm.noCloudWorlds')}</div>{/if}
        {/if}
      </div>
    {/if}
  {:else}
    <div class="chosen">
      {#if head?.icon}<img src={head.icon} alt="" />{:else}<span class="ic"><i class="ti ti-world"></i></span>{/if}
      <span class="tx"><b>{head?.title}</b><span>{head?.sub}</span></span>
      {#if !busy}<button class="btn btn-ghost btn-sm" onclick={() => (pick = null)}><i class="ti ti-arrow-left"></i> {t('wm.other')}</button>{/if}
    </div>
    {#if pick.from === 'cloud' && history.length > 1}
      {@const p = pick}
      <div class="line"><span>{t('wm.savedAt')}</span><StSelect ariaLabel={t('wm.savedAt')} value={p.snapshot || history[0].id} options={history.map((h) => ({ value: h.id, label: formatDateTime(h.at) }))} disabled={busy} onchange={(v) => choose({ ...p, snapshot: v })} /></div>
    {/if}
    {#if checking}<div class="state"><i class="ti ti-loader spin"></i> {t('wm.checking')}</div>
    {:else if check}
      <div class="cmp">
        <div><small>{t('wm.from')}</small><b>{check.from.name || '—'}</b><span>{side(check.from)}</span></div>
        <i class="ti ti-arrow-right"></i>
        <div><small>{t('wm.to')}</small><b>{check.to.name}</b><span>{side(check.to)}</span></div>
      </div>
      {#if check.version === 'newer'}<p class="msg red"><i class="ti ti-alert-octagon"></i> {t('wm.c.newer', { mc: check.to.mc })}</p>
      {:else if check.version === 'older'}<p class="msg"><i class="ti ti-arrow-up"></i> {t('wm.c.older', { mc: check.to.mc })}</p>
      {:else if check.version === 'unknown'}<p class="msg warn"><i class="ti ti-help"></i> {t('wm.c.unknown')}</p>{/if}
      {#if check.loader}<p class="msg warn"><i class="ti ti-alert-triangle"></i> {t('wm.c.loader')}</p>{/if}
      {#if check.missing.length}
        <div class="msg {check.missing.some((m) => m.blocks) ? 'red' : 'warn'} col">
          <span><i class="ti ti-puzzle-off"></i> <b>{t('wm.c.missing', { n: check.missing.length })}</b></span>
          <div class="mods">
            {#each check.missing.slice(0, allMods ? 500 : 12) as m (m.id)}<span class="mod" class:blocks={m.blocks}>{m.name}{#if m.blocks} · {t('wm.c.hasBlocks')}{/if}</span>{/each}
            {#if check.missing.length > 12 && !allMods}<button class="mod" onclick={() => (allMods = true)}>+{check.missing.length - 12}</button>{/if}
          </div>
        </div>
      {:else if !check.version && !check.loader}<p class="msg ok"><i class="ti ti-circle-check"></i> {t('wm.c.ok')}</p>{/if}
    {/if}
    {#if !checking}
      <label class="nm"><span>{t('wm.folderName')}</span><input bind:value={name} class:bad={!!nameError} maxlength="64" spellcheck="false" disabled={busy} />{#if nameError}<small>{nameError}</small>{/if}</label>
    {/if}
    {#if busy}<div class="prog"><i style="width:{percent >= 0 ? percent : 100}%" class:wait={percent < 0}></i></div>{/if}
  {/if}

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={busy}>{t('cancel')}</button>
    {#if pick}<button class="btn btn-primary" onclick={run} disabled={busy || checking || !!nameError}><i class="ti {busy ? 'ti-loader spin' : 'ti-download'}"></i> {busy && percent >= 0 ? `${percent}%` : t(danger ? 'wm.importAnyway' : 'wm.import')}</button>{/if}
  {/snippet}
</UiModal>

<style>
  .tabs { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin-bottom: 14px; }
  .tabs button { display: grid; grid-template-columns: auto 1fr; gap: 2px 10px; padding: 12px 14px; border-radius: 14px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text); text-align: left; cursor: pointer; }
  .tabs button:hover { border-color: var(--border-hi); }
  .tabs button.on { border-color: var(--orange); background: color-mix(in srgb, var(--orange) 8%, var(--bg-card)); }
  .tabs i { grid-row: 1 / 3; align-self: center; font-size: 22px; color: var(--text-dim); }
  .tabs .on i { color: var(--orange); }
  .tabs b { font: 700 13px var(--font-ui); }
  .tabs small { font: 500 11.5px var(--font-ui); color: var(--text-mute); }
  .pickers { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .big { display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 40px 20px; border-radius: 16px; border: 1.5px dashed var(--border-hi); background: none; color: var(--text); cursor: pointer; font: 600 13px var(--font-ui); }
  .big:hover { border-color: var(--orange); background: color-mix(in srgb, var(--orange) 5%, transparent); }
  .big i { font-size: 32px; color: var(--orange); }
  .find { display: flex; gap: 10px; margin-bottom: 10px; }
  .find label { flex: 1; display: flex; align-items: center; gap: 8px; height: 38px; padding: 0 12px; border-radius: 11px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text-dim); }
  .find input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); font: 500 13px var(--font-ui); }
  .list { display: flex; flex-direction: column; gap: 6px; max-height: 44vh; overflow-y: auto; }
  .item, .chosen { display: flex; align-items: center; gap: 12px; padding: 10px 12px; border-radius: 14px; border: 1px solid var(--border); background: var(--bg-card); color: var(--text); text-align: left; }
  .item { cursor: pointer; width: 100%; }
  .item:hover:not(:disabled) { border-color: var(--orange); }
  .item:disabled { opacity: .55; }
  .item > i { color: var(--text-dim); }
  .item img, .chosen img, .ic { width: 44px; height: 44px; flex: none; border-radius: 10px; image-rendering: pixelated; }
  .ic { display: grid; place-items: center; font-size: 20px; color: var(--text-mute); background: var(--hover); }
  .tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .tx b { font: 700 13.5px var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tx > span { font: 500 12px var(--font-ui); color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tag { font-size: 11.5px; padding: 3px 9px; border-radius: 999px; background: var(--hover); color: var(--text-mute); }
  .state { padding: 34px 20px; text-align: center; font-size: 13px; color: var(--text-mute); }
  .line { display: flex; align-items: center; justify-content: space-between; margin-top: 12px; font-size: 13px; }
  .cmp { display: flex; align-items: center; gap: 14px; margin: 14px 0; }
  .cmp > i { font-size: 20px; color: var(--text-dim); }
  .cmp div { flex: 1; min-width: 0; padding: 12px 14px; border-radius: 13px; background: var(--hover); display: flex; flex-direction: column; gap: 3px; }
  .cmp small { font-size: 11.5px; color: var(--text-dim); }
  .cmp b { font-size: 13.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cmp span { font-size: 12px; color: var(--text-mute); }
  .msg { display: flex; align-items: center; gap: 10px; margin: 0 0 8px; padding: 11px 13px; border-radius: 12px; font-size: 12.5px; line-height: 1.45; background: var(--hover); }
  .msg.col { flex-direction: column; align-items: stretch; }
  .msg i { font-size: 17px; }
  .msg.warn { background: rgba(245, 158, 11, .1); } .msg.warn i { color: var(--yellow); }
  .msg.red { background: rgba(239, 68, 68, .1); } .msg.red > i, .msg.red span i { color: var(--red); }
  .msg.ok i { color: var(--green); }
  .mods { display: flex; flex-wrap: wrap; gap: 5px; max-height: 130px; overflow-y: auto; }
  .mod { padding: 3px 9px; border: 0; border-radius: 999px; font: 500 11.5px var(--font-ui); background: var(--hover-strong); color: var(--text-mute); }
  .mod.blocks { color: var(--red); background: rgba(239, 68, 68, .14); }
  button.mod { cursor: pointer; color: var(--text); }
  .nm { display: flex; flex-direction: column; gap: 6px; margin-top: 12px; font-size: 12px; color: var(--text-mute); }
  .nm input { padding: 10px 12px; border-radius: 11px; border: 1px solid var(--border-hi); background: var(--bg-input); color: var(--text); font: 500 13px var(--font-ui); outline: none; }
  .nm input:focus { border-color: var(--orange); }
  .nm input.bad { border-color: var(--red); }
  .nm small { color: var(--red); }
  .prog { height: 6px; margin-top: 12px; border-radius: 3px; overflow: hidden; background: var(--hover-strong); }
  .prog i { display: block; height: 100%; background: var(--orange); transition: width .2s; }
  .prog i.wait { opacity: .5; animation: blink 1.1s ease-in-out infinite alternate; }
  @keyframes blink { to { opacity: 1; } }
</style>
