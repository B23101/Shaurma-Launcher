<script lang="ts">
  import { App } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { toast } from '../../ui/toast.svelte'
  import NumberInput from '../../ui/NumberInput.svelte'
  import SCard from '../../settings/SCard.svelte'
  import StSelect, { type StOption } from '../../ui/StSelect.svelte'
  import UiModal from '../../ui/UiModal.svelte'
  import type { ProxySettings } from '../../types'
  import type { NetworkStore } from './networkStore.svelte'
  import { parseMiniMessage } from './miniMessage'

  let { net, iconData = '' }: { net: NetworkStore; iconData?: string } = $props()

  type Keys<T> = { [K in keyof ProxySettings]: ProxySettings[K] extends T ? K : never }[keyof ProxySettings]
  type BoolKey = Keys<boolean>
  type NumKey = Exclude<Keys<number>, never>

  let saving = $state(false)
  let configText = $state<string | null>(null)
  const s = $derived(net.draft)
  const motd = $derived(parseMiniMessage(s?.proxy.motd ?? ''))

  function touch() { net.dirty = true }
  async function save() {
    if (!s) return
    saving = true
    const portChanged = s.proxyPort !== net.view?.proxyPort
    try {
      await App.NetworkSaveSettings(net.proxyId, $state.snapshot(s))
      net.dirty = false
      toast(!net.view?.proxyRunning ? t('proxy.settingsSaved') : portChanged ? t('proxy.settingsSavedPort') : t('proxy.settingsSavedLive'), 'success')
      await net.load()
      void net.diagnose()
    } catch (e: any) { toast(String(e?.message ?? e), 'error') }
    saving = false
  }
  function reset() {
    net.dirty = false
    if (net.view) net.draft = structuredClone($state.snapshot(net.view.settings))
  }
  async function showConfig() {
    try { configText = await App.NetworkConfigText(net.proxyId) } catch (e: any) { toast(String(e?.message ?? e), 'error') }
  }

  const forwarding = $derived<StOption[]>((['modern', 'legacy', 'bungeeguard', 'none'] as const).map(v => ({ value: v, label: t(`proxy.fwd.${v}`) })))
  const passthrough = $derived<StOption[]>((['disabled', 'mods', 'description', 'all', ...(s?.proxy.pingPassthrough === 'custom' ? ['custom'] : [])]).map(v => ({ value: v, label: t(`proxy.ping.${v}`) })))

  // Готові рівні захисту. Звичайний — типові значення Velocity.
  const GUARD = {
    normal: { loginRatelimit: 3000, commandRateLimit: 50, kickAfterRateLimitedCommands: 0, tabCompleteRateLimit: 10, kickAfterRateLimitedTabCompletes: 0, packetLimitInterval: 7, packetsPerSecond: -1, bytesPerSecond: -1, decompressedBytesPerSecond: 5242880 },
    strict: { loginRatelimit: 5000, commandRateLimit: 200, kickAfterRateLimitedCommands: 40, tabCompleteRateLimit: 50, kickAfterRateLimitedTabCompletes: 100, packetLimitInterval: 7, packetsPerSecond: 500, bytesPerSecond: -1, decompressedBytesPerSecond: 5242880 },
  } satisfies Record<string, Partial<ProxySettings>>
  type Guard = keyof typeof GUARD
  const GUARD_KEYS = Object.keys(GUARD.normal) as (keyof typeof GUARD.normal)[]
  const guard = $derived((Object.keys(GUARD) as Guard[]).find(g => GUARD_KEYS.every(k => s?.proxy[k] === GUARD[g][k])) ?? 'custom')
  function setGuard(g: Guard) { if (s) { Object.assign(s.proxy, GUARD[g]); touch() } }
</script>

{#snippet sw(k: BoolKey, hint = true)}
  {#if s}
    <div class="st-row" data-skey={k}>
      <div class="st-row-text"><div class="st-row-name">{t('proxy.k.' + k)}</div>{#if hint}<div class="st-row-hint">{t('proxy.h.' + k)}</div>{/if}</div>
      <div class="st-row-ctl"><button type="button" class="st-switch" class:on={s.proxy[k]} role="switch" aria-checked={s.proxy[k]} aria-label={t('proxy.k.' + k)}
        onclick={() => { s.proxy[k] = !s.proxy[k]; touch() }}></button></div>
    </div>
  {/if}
{/snippet}

{#snippet num(k: NumKey, min: number, unit = '', hint = true, max: number | undefined = undefined)}
  {#if s}
    <div class="st-row" data-skey={k}>
      <div class="st-row-text"><div class="st-row-name">{t('proxy.k.' + k)}</div>{#if hint}<div class="st-row-hint">{t('proxy.h.' + k)}</div>{/if}</div>
      <div class="st-row-ctl">
        <NumberInput style="width:112px" class="st-input num mono" {min} {max} bind:value={s.proxy[k]} oninput={touch} aria-label={t('proxy.k.' + k)} />
        {#if unit}<span class="st-unit">{unit}</span>{/if}
      </div>
    </div>
  {/if}
{/snippet}

{#if s}
  <SCard icon="ti-list" title={t('proxy.g.list')}>
    <div class="st-pad">
      <div class="nt-mc" data-skey="motd">
        <span class="nt-ic">{#if iconData}<img src={iconData} alt="" />{:else}<i class="ti ti-server-2"></i>{/if}</span>
        <div class="nt-mc-text">
          <div class="nt-mc-top"><span>{net.view?.proxyName}</span><span class="nt-count">{net.view?.players.length ?? 0}/{s.proxy.showMaxPlayers}</span></div>
          {#each motd.slice(0, 2) as line}
            <div class="nt-line">{#each line as seg}<span style:color={seg.color} style:font-weight={seg.bold ? 700 : null} style:font-style={seg.italic ? 'italic' : null}
              style:text-decoration={[seg.underline && 'underline', seg.strikethrough && 'line-through'].filter(Boolean).join(' ') || null}>{seg.text}</span>{/each}&nbsp;</div>
          {/each}
        </div>
      </div>
      <textarea class="st-input mono nt-motd" rows="2" bind:value={s.proxy.motd} oninput={touch} spellcheck="false" aria-label={t('proxy.motd')}></textarea>
      <div class="st-row-hint">{t('proxy.motdHint')}</div>
    </div>
    {@render num('showMaxPlayers', 0)}
    <div class="st-row" data-skey="ping">
      <div class="st-row-text"><div class="st-row-name">{t('proxy.pingPassthrough')}</div><div class="st-row-hint">{t('proxy.pingPassthroughHint')}</div></div>
      <div class="st-row-ctl"><StSelect value={s.proxy.pingPassthrough} options={passthrough} ariaLabel={t('proxy.pingPassthrough')} onchange={(v) => { s.proxy.pingPassthrough = v as any; touch() }} /></div>
    </div>
    {@render sw('samplePlayersInPing', false)}
  </SCard>

  <SCard icon="ti-lock" tone="green" title={t('proxy.g.access')}>
    <div class="st-row" data-skey="port">
      <div class="st-row-text"><div class="st-row-name">{t('proxy.port')}</div><div class="st-row-hint">{t('proxy.portHint')}</div></div>
      <div class="st-row-ctl"><NumberInput style="width:112px" class="st-input num mono" min="1" max="65535" bind:value={s.proxyPort} oninput={touch} aria-label={t('proxy.port')} /></div>
    </div>
    {@render sw('onlineMode')}
    <div class="st-row" data-skey="lock">
      <div class="st-row-text"><div class="st-row-name">{t('proxy.lock')}</div><div class="st-row-hint">{t('proxy.lockHint')}</div></div>
      <div class="st-row-ctl"><button type="button" class="st-switch" class:on={s.lockBackends} role="switch" aria-checked={s.lockBackends} aria-label={t('proxy.lock')} onclick={() => { s.lockBackends = !s.lockBackends; touch() }}></button></div>
    </div>
    <div class="st-row" data-skey="forwarding">
      <div class="st-row-text"><div class="st-row-name">{t('proxy.forwarding')}</div><div class="st-row-hint">{t('proxy.forwardingHint')}</div></div>
      <div class="st-row-ctl"><StSelect value={s.proxy.forwardingMode} options={forwarding} ariaLabel={t('proxy.forwarding')} onchange={(v) => { s.proxy.forwardingMode = v as any; touch() }} /></div>
    </div>
    {@render sw('kickExistingPlayers')}
    {@render sw('acceptsTransfers')}
    {@render sw('preventClientProxyConnections')}
    {@render sw('forceKeyAuthentication')}
  </SCard>

  <SCard icon="ti-shield-half" tone="yellow" title={t('proxy.g.guard')} desc={t(`proxy.guard.${guard}.hint`)}>
    {#snippet actions()}
      <div class="st-seg labeled" role="group" aria-label={t('proxy.g.guard')} data-skey="guard">
        {#each ['normal', 'strict'] as const as g (g)}
          <button type="button" class:on={guard === g} aria-pressed={guard === g} onclick={() => setGuard(g)}>{t(`proxy.guard.${g}`)}</button>
        {/each}
        {#if guard === 'custom'}<button type="button" class="on" aria-pressed="true">{t('proxy.guard.custom')}</button>{/if}
      </div>
    {/snippet}
    <details class="nt-more">
      <summary>{t('proxy.guard.details')}</summary>
      {@render num('loginRatelimit', 0, t('proxy.ms'))}
      {@render num('commandRateLimit', 0, t('proxy.ms'), false)}
      {@render num('kickAfterRateLimitedCommands', 0)}
      {@render sw('forwardCommandsIfRateLimited')}
      {@render num('tabCompleteRateLimit', 0, t('proxy.ms'), false)}
      {@render num('kickAfterRateLimitedTabCompletes', 0)}
      {@render num('packetsPerSecond', -1)}
      {@render num('bytesPerSecond', -1)}
      {@render num('decompressedBytesPerSecond', -1)}
      {@render num('packetLimitInterval', 1, t('proxy.sec'))}
    </details>
  </SCard>

  <SCard icon="ti-route" tone="blue" title={t('proxy.g.behavior')}>
    {@render sw('failoverOnUnexpectedDisconnect')}
    <div class="st-row" data-skey="stopMembers">
      <div class="st-row-text"><div class="st-row-name">{t('proxy.stopMembers')}</div></div>
      <div class="st-row-ctl"><button type="button" class="st-switch" class:on={s.stopMembersWithProxy} role="switch" aria-checked={s.stopMembersWithProxy} aria-label={t('proxy.stopMembers')} onclick={() => { s.stopMembersWithProxy = !s.stopMembersWithProxy; touch() }}></button></div>
    </div>
    {@render sw('announceProxyCommands')}
    {@render sw('announceForge')}
  </SCard>

  <SCard icon="ti-adjustments-horizontal" tone="gray" title={t('proxy.g.tech')}>
    {#snippet actions()}<button type="button" class="btn btn-ghost btn-sm" onclick={showConfig}><i class="ti ti-file-code"></i> velocity.toml</button>{/snippet}
    <details class="nt-more">
      <summary>{t('proxy.g.conn')}</summary>
      {@render num('connectionTimeout', 1, t('proxy.ms'))}
      {@render num('readTimeout', 1, t('proxy.ms'))}
      {@render num('compressionThreshold', -1, t('proxy.bytes'))}
      {@render num('compressionLevel', -1, '', true, 9)}
      {@render sw('haproxyProtocol')}
      {@render sw('bungeePluginChannel')}
      {@render sw('tcpFastOpen')}
      {@render sw('enableReusePort')}
    </details>
    <details class="nt-more">
      <summary>{t('proxy.g.logs')}</summary>
      {@render sw('logPlayerConnections')}
      {@render sw('logPlayerAddresses', false)}
      {@render sw('logCommandExecutions', false)}
      {@render sw('showPingRequests', false)}
    </details>
    <details class="nt-more">
      <summary>{t('proxy.g.query')}</summary>
      {@render sw('queryEnabled')}
      {@render num('queryPort', 1, '', false, 65535)}
      <div class="st-row" data-skey="queryMap">
        <div class="st-row-text"><div class="st-row-name">{t('proxy.k.queryMap')}</div></div>
        <div class="st-row-ctl"><input class="st-input mono" bind:value={s.proxy.queryMap} oninput={touch} aria-label={t('proxy.k.queryMap')} /></div>
      </div>
      {@render sw('queryShowPlugins', false)}
    </details>
  </SCard>

  {#if net.dirty}
    <div class="nt-bar" role="status">
      <span>{t('proxy.unsaved')}</span>
      <button type="button" class="btn btn-ghost btn-sm" onclick={reset} disabled={saving}>{t('proxy.reset')}</button>
      <button type="button" class="btn btn-primary btn-sm" onclick={save} disabled={saving}><i class="ti {saving ? 'ti-loader spin' : 'ti-device-floppy'}"></i> {t('proxy.save')}</button>
    </div>
  {/if}
{/if}

{#if configText !== null}
  <UiModal open title="velocity.toml" icon="ti-file-code" width="720px" onclose={() => (configText = null)}>
    <pre class="nt-config">{configText}</pre>
  </UiModal>
{/if}

<style>
  .nt-mc { display: flex; gap: 12px; padding: 10px; background: #0d0d0d; border: 1px solid var(--border-hi); border-radius: var(--r-md); color: #aaa; font: 13px/1.45 var(--font-mono); }
  .nt-ic { width: 60px; height: 60px; flex: none; display: flex; align-items: center; justify-content: center; background: #1c1c1c; font-size: 26px; color: #777; }
  .nt-ic img { width: 100%; height: 100%; image-rendering: pixelated; }
  .nt-mc-text { flex: 1; min-width: 0; }
  .nt-mc-top { display: flex; justify-content: space-between; gap: 12px; color: #fff; }
  .nt-count { color: #aaa; }
  .nt-line { white-space: pre; overflow: hidden; }
  .nt-motd { width: 100%; margin-top: 10px; resize: none; }
  .nt-more > summary { padding: 13px 20px; font-size: 13px; font-weight: 600; color: var(--text-mute); cursor: pointer; }
  .nt-more > summary:hover { color: var(--text); }
  .nt-more > :global(.st-row) { border-top: 1px solid var(--border); }
  .nt-bar {
    position: sticky; bottom: 12px; z-index: 15; display: flex; align-items: center; gap: 8px; padding: 10px 12px 10px 18px;
    background: var(--bg-card); border: 1px solid rgba(var(--orange-rgb), .45); border-radius: 14px; box-shadow: var(--elev-3);
  }
  .nt-bar span { flex: 1; font-size: 13px; font-weight: 600; }
  .nt-config { margin: 0; max-height: 60vh; overflow: auto; padding: 14px; border-radius: var(--r-md); background: var(--bg-input); border: 1px solid var(--border); font: 12px/1.55 var(--font-mono); color: var(--text); white-space: pre; user-select: text; }
</style>
