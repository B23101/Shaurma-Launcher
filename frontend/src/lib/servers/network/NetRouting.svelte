<script lang="ts">
  import { t } from '../../i18n.svelte'
  import { tip as launcherTip } from '../../friends/tooltip'
  import SCard from '../../settings/SCard.svelte'
  import StSelect from '../../ui/StSelect.svelte'
  import type { NetworkStore } from './networkStore.svelte'
  import NetIcon from './NetIcon.svelte'

  let { net }: { net: NetworkStore } = $props()

  const order = $derived(net.view?.try ?? [])
  const hosts = $derived(net.view?.hosts ?? [])
  const options = (skip: string[]) => net.nodes.filter(n => !skip.includes(n.alias)).map(n => ({ value: n.alias, label: n.name, sub: n.name === n.alias ? undefined : n.alias }))
  const rest = $derived(options(order))

  let newHost = $state('')
  let newServer = $state('')

  function swap<T>(list: T[], i: number, dir: -1 | 1): T[] {
    const next = [...list]
    ;[next[i], next[i + dir]] = [next[i + dir], next[i]]
    return next
  }
  const setHost = (i: number, patch: Partial<{ host: string; servers: string[] }>) =>
    net.saveRouting({ hosts: hosts.map((h, j) => (j === i ? { ...h, ...patch } : h)) })

  function renameHost(e: Event, i: number) {
    const el = e.currentTarget as HTMLInputElement
    const was = hosts[i].host
    if (el.value.trim() !== was) void setHost(i, { host: el.value.trim() }).then(ok => { if (!ok) el.value = was })
  }
  async function addHost(e: SubmitEvent) {
    e.preventDefault()
    if (await net.saveRouting({ hosts: [...hosts, { host: newHost.trim(), servers: [newServer] }] })) newHost = newServer = ''
  }
</script>

<div class="nr" data-skey="try">
  <SCard icon="ti-door-enter" title={t('proxy.entry')} desc={t('proxy.entryDesc')}>
    {#each order as alias, i (alias)}
      {@const n = net.node(alias)}
      <div class="nr-row">
        <span class="nr-no">{i + 1}</span>
        <NetIcon visual={net.visual(n.member)} status={n.member ? n.member.status || 'stopped' : ''} size={32} />
        <span class="nr-name">{n.name}</span>
        <button type="button" class="st-iconbtn" onclick={() => net.saveRouting({ try: swap(order, i, -1) })} disabled={net.busy || i === 0} aria-label={t('proxy.up')} use:launcherTip={t('proxy.up')}><i class="ti ti-arrow-up"></i></button>
        <button type="button" class="st-iconbtn" onclick={() => net.saveRouting({ try: swap(order, i, 1) })} disabled={net.busy || i === order.length - 1} aria-label={t('proxy.down')} use:launcherTip={t('proxy.down')}><i class="ti ti-arrow-down"></i></button>
        <button type="button" class="st-iconbtn danger" onclick={() => net.saveRouting({ try: order.filter(a => a !== alias) })} disabled={net.busy} aria-label={t('proxy.entryRemove')} use:launcherTip={t('proxy.entryRemove')}><i class="ti ti-x"></i></button>
      </div>
    {:else}
      <div class="st-pad"><div class="st-note"><i class="ti ti-alert-triangle"></i><span>{net.nodes.length ? t('proxy.entryNone') : t('proxy.entryNoServers')}</span></div></div>
    {/each}
    {#if rest.length > 0}
      <div class="nr-row nr-foot">
        <StSelect value="" options={rest} placeholder={t('proxy.entryAdd')} disabled={net.busy} ariaLabel={t('proxy.entryAdd')} minWidth="240px"
          onchange={(v) => net.saveRouting({ try: [...order, v] })} />
      </div>
    {/if}
  </SCard>
</div>

<div class="nr" data-skey="hosts">
  <SCard icon="ti-world-www" tone="blue" title={t('proxy.hosts')} desc={t('proxy.hostsDesc')}>
    {#each hosts as h, i (h.host)}
      <div class="nr-host">
        <input class="st-input mono nr-domain" value={h.host} spellcheck="false" disabled={net.busy} onchange={(e) => renameHost(e, i)} aria-label={t('proxy.forcedHost')} />
        <i class="ti ti-arrow-right nr-arrow"></i>
        <div class="nr-chips">
          {#each h.servers as alias, j (alias)}
            <span class="nr-chip" class:first={j === 0}>
              {net.node(alias).name}
              {#if j > 0}
                <button type="button" onclick={() => setHost(i, { servers: swap(h.servers, j, -1) })} disabled={net.busy} aria-label={t('proxy.up')}><i class="ti ti-chevron-left"></i></button>
              {/if}
              {#if h.servers.length > 1}
                <button type="button" onclick={() => setHost(i, { servers: h.servers.filter(a => a !== alias) })} disabled={net.busy} aria-label={t('proxy.entryRemove')}><i class="ti ti-x"></i></button>
              {/if}
            </span>
          {/each}
          {#if options(h.servers).length > 0}
            <StSelect value="" options={options(h.servers)} placeholder={t('proxy.hostFallback')} disabled={net.busy} ariaLabel={t('proxy.hostFallback')} minWidth="120px"
              onchange={(v) => setHost(i, { servers: [...h.servers, v] })} />
          {/if}
        </div>
        <button type="button" class="st-iconbtn danger" onclick={() => net.saveRouting({ hosts: hosts.filter((_, j) => j !== i) })} disabled={net.busy} aria-label={t('proxy.hostRemove')} use:launcherTip={t('proxy.hostRemove')}><i class="ti ti-trash"></i></button>
      </div>
    {/each}
    {#if net.nodes.length > 0}
      <form class="nr-host" onsubmit={addHost}>
        <input class="st-input mono nr-domain" bind:value={newHost} placeholder="survival.example.com" spellcheck="false" aria-label={t('proxy.forcedHost')} />
        <i class="ti ti-arrow-right nr-arrow"></i>
        <div class="nr-chips"><StSelect value={newServer} options={options([])} placeholder={t('proxy.pick')} ariaLabel={t('proxy.pick')} onchange={(v) => (newServer = v)} /></div>
        <button class="btn btn-primary btn-sm" disabled={net.busy || !newHost.trim() || !newServer}><i class="ti ti-plus"></i> {t('proxy.addShort')}</button>
      </form>
    {/if}
    <details class="nr-dns">
      <summary>{t('proxy.dns')}</summary>
      <p>{t('proxy.dnsA')}</p>
      <p>{t('proxy.dnsSrv', { port: net.view?.proxyPort ?? 25565 })}</p>
      <code>_minecraft._tcp.survival.example.com SRV 0 5 {net.view?.proxyPort ?? 25565} survival.example.com</code>
    </details>
  </SCard>
</div>

<style>
  .nr :global(.st-card) { margin: 0; }
  .nr-row { display: flex; align-items: center; gap: 10px; padding: 10px 20px; }
  .nr-foot { padding-block: 12px; }
  .nr-no { width: 22px; font: 700 13px var(--font-mono); color: var(--orange); }
  .nr-name { flex: 1; min-width: 0; font-size: 13.5px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .nr-host { display: flex; align-items: center; gap: 12px; padding: 12px 20px; }
  .nr-domain { width: 240px; flex: none; }
  .nr-arrow { color: var(--text-dim); flex: none; }
  .nr-chips { flex: 1; min-width: 0; display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
  .nr-chip {
    display: inline-flex; align-items: center; gap: 4px; height: 36px; box-sizing: border-box; padding: 0 12px; border-radius: var(--r-md);
    background: var(--hover-strong); font-size: 12.5px; font-weight: 600; color: var(--text-mute);
  }
  .nr-chip.first { background: rgba(var(--orange-rgb), .13); color: var(--orange); }
  .nr-chip button { border: 0; background: transparent; color: inherit; cursor: pointer; padding: 4px; margin-right: -6px; border-radius: 6px; line-height: 1; }
  .nr-chip button:hover { background: var(--hover-strong); color: var(--text); }
  .nr-dns { padding: 13px 20px; font-size: 12px; color: var(--text-mute); line-height: 1.5; }
  .nr-dns summary { cursor: pointer; font-weight: 600; }
  .nr-dns p { margin: 8px 0 0; }
  .nr-dns code { display: block; margin-top: 8px; padding: 9px 12px; border-radius: var(--r-md); background: var(--bg-input); font: 12px var(--font-mono); color: var(--text); overflow-x: auto; user-select: text; }
  @media (max-width: 760px) { .nr-host { flex-wrap: wrap; } .nr-domain { width: 100%; } .nr-arrow { display: none; } }
</style>
