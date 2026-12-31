<script lang="ts">
  // Твінки: кілька офлайн-гравців збірки, які заходять на сервер для перевірки його функцій.
  import { onDestroy, tick, untrack } from 'svelte'
  import SCard from '../settings/SCard.svelte'
  import NumberInput from '../ui/NumberInput.svelte'
  import ServerAddressPicker from '../servers/ServerAddressPicker.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { App, on } from '../wails'
  import type { ConsoleLine, InstanceServer, TwinSettings, TwinsView, TwinView } from '../types'

  let { packId, packServers = [], mcVersion = '' }: {
    packId: string
    packServers?: InstanceServer[]
    mcVersion?: string
  } = $props()

  const MAX = 10
  let view = $state<TwinsView | null>(null)
  let draft = $state<TwinSettings | null>(null)
  let open = $state(false)
  let busy = $state(false)
  let totalRam = $state(0)
  let logNum = $state(0)
  let logLines = $state<ConsoleLine[]>([])
  let logEl = $state<HTMLDivElement | undefined>()

  const ACTIVE = new Set(['waiting', 'starting', 'loading', 'connecting', 'online', 'kicked', 'stopping'])
  const isActive = (x: TwinView) => ACTIVE.has(x.status)
  const twins = $derived(view?.twins ?? [])
  const activeCount = $derived(twins.filter(isActive).length)
  const onlineCount = $derived(twins.filter((x) => x.status === 'online').length)
  const expanded = $derived(open || activeCount > 0)

  // Процес гри займає більше за виділену пам'ять Java: графіка, код і бібліотеки — приблизно ще 0,5 ГБ.
  const needMb = $derived(draft ? draft.count * (draft.ramMb + 512) : 0)
  const tooMuch = $derived(totalRam > 0 && needMb > totalRam * 0.7)

  const nickOk = $derived.by(() => {
    if (!draft) return true
    const p = draft.nick.includes('{num}') ? draft.nick : draft.nick + '{num}'
    return [1, draft.count].every((n) => /^[A-Za-z0-9_]{3,16}$/.test(p.replaceAll('{num}', String(n))))
  })

  async function load(id: string) {
    try {
      const v = await App.GetTwins(id)
      if (id !== packId) return
      view = v
      if (!draft) draft = { ...v.settings }
    } catch (e) { toast(String(e), 'error') }
  }

  $effect(() => {
    const id = packId
    untrack(() => { view = null; draft = null; logNum = 0; logLines = []; load(id) })
    return on('twins:changed', (changed: string) => { if (changed === id) load(id) })
  })
  App.GetSystemInfo().then((s) => { totalRam = s?.totalRAMMB ?? 0 }).catch(() => {})

  let saveTimer: ReturnType<typeof setTimeout> | undefined
  async function save() {
    clearTimeout(saveTimer)
    saveTimer = undefined
    if (!draft) return
    const id = packId
    const v = await App.SaveTwinSettings(id, $state.snapshot(draft))
    if (id === packId) view = v
  }
  function change(patch: Partial<TwinSettings>) {
    if (!draft) return
    draft = { ...draft, ...patch }
    clearTimeout(saveTimer)
    saveTimer = setTimeout(() => save().catch((e) => toast(String(e), 'error')), 400)
  }
  function num(e: Event, min: number, max: number): number {
    const el = e.currentTarget as HTMLInputElement
    const n = Math.min(max, Math.max(min, Math.round(Number(el.value) || min)))
    el.value = String(n)
    return n
  }

  async function act(fn: () => Promise<unknown>) {
    if (busy) return
    busy = true
    try {
      if (saveTimer) await save()
      await fn()
    } catch (e) { toast(String(e instanceof Error ? e.message : e), 'error') }
    finally { busy = false }
  }

  const tone = (s: string) => s === 'online' ? 'ok' : s === 'failed' || s === 'kicked' ? 'bad' : s === 'stopped' ? '' : 'warn'

  // Консоль твінка: оновлюється, поки відкрита; прокрутка йде за новими рядками, якщо гравець унизу.
  async function refreshLog() {
    const n = logNum
    if (!n) return
    try {
      const lines = await App.GetTwinLog(packId, n)
      if (n !== logNum) return
      const atEnd = !logEl || logEl.scrollHeight - logEl.scrollTop - logEl.clientHeight < 40
      logLines = lines
      if (atEnd) { await tick(); if (logEl) logEl.scrollTop = logEl.scrollHeight }
    } catch {}
  }
  $effect(() => {
    if (!logNum) return
    untrack(refreshLog)
    const timer = setInterval(refreshLog, 1000)
    return () => clearInterval(timer)
  })
  function toggleLog(n: number) {
    logLines = []
    logNum = logNum === n ? 0 : n
  }

  onDestroy(() => { if (saveTimer) save().catch(() => {}) })
</script>

{#snippet head()}
  {#if activeCount > 0}
    <span class="st-tag" class:ok={onlineCount > 0}>{t('twins.online', { n: onlineCount, total: activeCount })}</span>
  {:else}
    <button type="button" class="tw-btn" aria-expanded={expanded} onclick={() => (open = !open)}>
      <i class="ti {open ? 'ti-chevron-up' : 'ti-adjustments'}"></i> {open ? t('twins.collapse') : t('twins.setup')}
    </button>
  {/if}
{/snippet}

<SCard icon="ti-users-group" tone="blue" title={t('twins.title')} desc={t('twins.desc')} actions={head}>
  {#if expanded && draft}
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t('twins.server')}</div></div>
      <div class="st-row-ctl wrap">
        <ServerAddressPicker minWidth="280px" value={draft.server} {packServers} {mcVersion}
                             placeholder={t('twins.needServer')} ariaLabel={t('twins.server')}
                             onchange={(server) => change({ server })} />
      </div>
    </div>
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t('twins.count')}</div></div>
      <div class="st-row-ctl">
        <NumberInput class="st-input" style="width:96px" value={draft.count} min="1" max={MAX} aria-label={t('twins.count')}
                     onchange={(e) => change({ count: num(e, 1, MAX) })} />
      </div>
    </div>
    <div class="st-row">
      <div class="st-row-text">
        <div class="st-row-name">{t('twins.ram')}</div>
        <div class="st-row-hint" class:tw-warn={tooMuch}>
          {t(tooMuch ? 'twins.ramTooMuch' : 'twins.ramTotal', { need: (needMb / 1024).toFixed(1), total: Math.round(totalRam / 1024) })}
        </div>
      </div>
      <div class="st-row-ctl">
        <NumberInput class="st-input" style="width:110px" value={draft.ramMb} min="1024" max="8192" step="256" aria-label={t('twins.ram')}
                     onchange={(e) => change({ ramMb: num(e, 1024, 8192) })} />
        <span class="tw-unit">{t('twins.mb')}</span>
      </div>
    </div>
    <div class="st-row">
      <div class="st-row-text">
        <div class="st-row-name">{t('twins.nick')}</div>
        <div class="st-row-hint" class:tw-warn={!nickOk}>{t(nickOk ? 'twins.nickHint' : 'twins.nickBad')}</div>
      </div>
      <div class="st-row-ctl">
        <input class="st-input mono" style="width:180px" maxlength="24" spellcheck="false" autocomplete="off" value={draft.nick}
               aria-label={t('twins.nick')} oninput={(e) => change({ nick: e.currentTarget.value.trim() })} />
      </div>
    </div>
    <div class="st-row">
      <div class="st-row-text"><div class="st-row-name">{t('twins.delay')}</div></div>
      <div class="st-row-ctl">
        <NumberInput class="st-input" style="width:96px" value={draft.delaySec} min="0" max="120" aria-label={t('twins.delay')}
                     onchange={(e) => change({ delaySec: num(e, 0, 120) })} />
        <span class="tw-unit">{t('twins.sec')}</span>
      </div>
    </div>
    {#if view?.windowControl}
      <div class="st-row">
        <div class="st-row-text">
          <div class="st-row-name">{t('twins.window')}</div>
          <div class="st-row-hint">{t('twins.windowHint')}</div>
        </div>
        <div class="st-row-ctl">
          <button type="button" class="st-switch" class:on={draft.showWindow} role="switch" aria-checked={draft.showWindow}
                  aria-label={t('twins.window')} onclick={() => change({ showWindow: !draft!.showWindow })}></button>
        </div>
      </div>
    {/if}

    <div class="tw-list">
      {#each twins as x (x.num)}
        {@const active = isActive(x)}
        <div class="tw-row">
          <i class="ti ti-user tw-ic"></i>
          <div class="tw-tx">
            <span class="tw-nick">{x.nick || '—'}</span>
            {#if x.message}<span class="tw-msg" use:launcherTip={x.message}>{x.message}</span>{/if}
          </div>
          <span class="st-tag {tone(x.status)}">{t('twins.status.' + x.status)}</span>
          <div class="tw-act">
            {#if active && x.status !== 'waiting' && view?.windowControl}
              <button type="button" class="st-iconbtn" aria-label={t(x.visible ? 'twins.hide' : 'twins.show')}
                      use:launcherTip={t(x.visible ? 'twins.hide' : 'twins.show')} disabled={busy || !x.startedAt}
                      onclick={() => act(() => App.SetTwinVisible(packId, x.num, !x.visible))}>
                <i class="ti {x.visible ? 'ti-eye-off' : 'ti-eye'}"></i>
              </button>
            {/if}
            <button type="button" class="st-iconbtn" class:tw-on={logNum === x.num} aria-label={t('twins.log')} aria-expanded={logNum === x.num}
                    use:launcherTip={t('twins.log')} onclick={() => toggleLog(x.num)}><i class="ti ti-terminal-2"></i></button>
            {#if active}
              <button type="button" class="st-iconbtn" aria-label={t('twins.restart')} use:launcherTip={t('twins.restart')}
                      disabled={busy || !x.startedAt || x.status === 'stopping'} onclick={() => act(() => App.RestartTwin(packId, x.num))}><i class="ti ti-refresh"></i></button>
              <button type="button" class="st-iconbtn danger" aria-label={t('twins.stop')} use:launcherTip={t('twins.stop')}
                      disabled={x.status === 'stopping'} onclick={() => App.StopTwin(packId, x.num).catch((e) => toast(String(e), 'error'))}><i class="ti ti-player-stop"></i></button>
            {:else}
              <button type="button" class="st-iconbtn" aria-label={t('twins.start')} use:launcherTip={t('twins.start')}
                      disabled={busy || !nickOk || !draft.server} onclick={() => act(() => App.StartTwin(packId, x.num))}><i class="ti ti-player-play"></i></button>
            {/if}
          </div>
        </div>
        {#if logNum === x.num}
          <div class="tw-log" bind:this={logEl}>
            {#each logLines as line}<div class="tw-line {line.level}">{line.text}</div>{:else}<div class="tw-line">{t('twins.logEmpty')}</div>{/each}
          </div>
        {/if}
      {/each}
    </div>

    <div class="tw-foot">
      {#if activeCount > 0}
        <button type="button" class="tw-btn danger" onclick={() => App.StopTwins(packId).catch((e) => toast(String(e), 'error'))}>
          <i class="ti ti-player-stop"></i> {t('twins.stopAll')}
        </button>
        <button type="button" class="tw-btn" disabled={busy || !twins.some((x) => x.startedAt)} onclick={() => act(() => App.RestartTwins(packId))}>
          <i class="ti ti-refresh"></i> {t('twins.restartAll')}
        </button>
      {/if}
      {#if activeCount < twins.length}
        <button type="button" class="tw-btn primary" disabled={busy || !nickOk || !draft.server} onclick={() => act(() => App.StartTwins(packId))}>
          <i class="ti ti-player-play"></i> {t(activeCount > 0 ? 'twins.startRest' : 'twins.startAll')}
        </button>
      {/if}
    </div>
  {/if}
</SCard>

<style>
  .tw-unit { font-size: 12px; color: var(--text-mute); }
  .tw-warn { color: var(--yellow); }
  .tw-list { padding: 8px 20px; display: flex; flex-direction: column; }
  .tw-row { display: flex; align-items: center; gap: 12px; padding: 7px 0; min-height: 46px; box-sizing: border-box; }
  .tw-ic { font-size: 17px; color: var(--text-mute); flex: none; }
  .tw-tx { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 10px; }
  .tw-nick { font: 600 13px var(--font-mono); flex: none; }
  .tw-msg { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; color: var(--text-mute); }
  .tw-act { display: flex; gap: 6px; flex: none; }
  .tw-on { color: var(--orange); }
  .tw-log {
    height: 200px; overflow: auto; margin: 2px 0 8px; padding: 8px 10px; border-radius: 10px;
    background: var(--bg-input); border: 1px solid var(--border);
    font: 11.5px/1.5 var(--font-mono); user-select: text;
  }
  .tw-line { white-space: pre-wrap; overflow-wrap: anywhere; color: var(--text-mute); }
  .tw-line.error { color: var(--red); }
  .tw-line.warn { color: var(--yellow); }
  .tw-foot { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 13px 20px; }
  .tw-btn {
    display: inline-flex; align-items: center; gap: 7px; padding: 8px 14px; border-radius: 10px; cursor: pointer;
    background: var(--bg-input); border: 1px solid var(--border-hi); color: var(--text); font: 600 12.5px var(--font-ui);
    transition: background .15s, border-color .15s;
  }
  .tw-btn:hover:not(:disabled) { background: var(--hover-strong); }
  .tw-btn:disabled { opacity: .45; cursor: default; }
  .tw-btn.primary { background: var(--orange); border-color: transparent; color: #fff; }
  .tw-btn.primary:hover:not(:disabled) { filter: brightness(1.08); background: var(--orange); }
  .tw-btn.danger { color: var(--red); border-color: rgba(239, 68, 68, .4); }
  @media (max-width: 720px) { .tw-row { flex-wrap: wrap; } .tw-tx { flex-basis: 55%; } }
</style>
