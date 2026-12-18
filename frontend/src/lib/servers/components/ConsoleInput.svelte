<script lang="ts">
  import { tip as launcherTip } from '../../friends/tooltip'

  import { t } from '../../i18n.svelte'
  import FriendAvatar from '../../friends/FriendAvatar.svelte'
  import { loadRoster, rosterCommands } from '../rosterStore'
  import type { RosterPlayer } from '../../types'

  let {
    value = $bindable(''),
    disabled = false,
    placeholder = t('servers.console.commandPlaceholder'),
    onsubmit = (_v: string) => {},
    serverId = '',
  }: {
    serverId?: string
    value?: string
    disabled?: boolean
    placeholder?: string
    onsubmit?: (v: string) => void
  } = $props()

  let history = $state<string[]>([])
  let idx = $state(-1)

  // Підказка гравців для op/deop/ban/pardon/kick…: справжні гравці сервера з головами.
  let roster = $state<RosterPlayer[]>([])
  let sugIdx = $state(0)
  let sugOff = $state('')
  const match = $derived.by(() => {
    const m = /^\/?((?:whitelist (?:add|remove))|\w+)\s+(\S*)$/i.exec(value)
    if (!m) return null
    const cmd = m[1].toLowerCase()
    return rosterCommands[cmd] ? { cmd, arg: m[2], prefix: value.slice(0, value.length - m[2].length) } : null
  })
  $effect(() => {
    const mt = match
    if (!mt || !serverId) return
    loadRoster(serverId).then((r) => { roster = r.players ?? [] })
  })
  const suggestions = $derived.by(() => {
    const mt = match
    if (!mt || sugOff === value) return []
    const ok = rosterCommands[mt.cmd]
    const a = mt.arg.toLowerCase()
    return roster.filter((p) => ok(p) && p.name.toLowerCase().startsWith(a) && p.name.toLowerCase() !== a).slice(0, 8)
  })
  $effect(() => { void suggestions.length; sugIdx = 0 })
  function pick(p: RosterPlayer) {
    if (!match) return
    value = match.prefix + p.name + ' '
    sugOff = value
  }

  function keydown(e: KeyboardEvent) {
    if (suggestions.length) {
      if (e.key === 'ArrowDown') { e.preventDefault(); sugIdx = (sugIdx + 1) % suggestions.length; return }
      if (e.key === 'ArrowUp') { e.preventDefault(); sugIdx = (sugIdx - 1 + suggestions.length) % suggestions.length; return }
      if (e.key === 'Tab' || (e.key === 'Enter' && match?.arg !== suggestions[sugIdx]?.name)) { e.preventDefault(); pick(suggestions[sugIdx]); return }
      if (e.key === 'Escape') { e.preventDefault(); sugOff = value; return }
    }
    if (e.key === 'Enter') {
      e.preventDefault()
      const v = value.trim()
      if (!v || disabled) return
      history.push(v)
      idx = history.length
      onsubmit(v)
      value = ''
      return
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      if (idx > 0) { idx--; value = history[idx] || '' }
      return
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      if (idx < history.length - 1) { idx++; value = history[idx] || '' }
      else { idx = history.length; value = '' }
    }
  }
</script>

<div class="console-input">
  {#if suggestions.length}
    <div class="ci-sug" role="listbox">
      {#each suggestions as p, i (p.name)}
        <button type="button" class="ci-sug-row" class:on={i === sugIdx} role="option" aria-selected={i === sugIdx}
                onmousedown={(e) => { e.preventDefault(); pick(p) }}>
          <FriendAvatar nickname={p.name} status={p.online ? 'online' : 'offline'} size={20} ring="status" />
          <span class="ci-sug-name">{p.name}</span>
          {#if p.op}<i class="ti ti-crown ci-sug-op"></i>{/if}
          {#if p.banned}<i class="ti ti-ban ci-sug-ban"></i>{/if}
          <span class="ci-sug-st">{p.online ? t('roster.f.online') : ''}</span>
        </button>
      {/each}
    </div>
  {/if}
  <span class="ci-prompt">&gt;</span>
  <input
    bind:value
    onkeydown={keydown}
    {placeholder}
    {disabled}
    class="ci-cmd"
  />
  <button
    class="ci-send"
    class:ready={!disabled && !!value.trim()}
    onclick={() => { if (!disabled && value.trim()) { history.push(value.trim()); idx = history.length; onsubmit(value.trim()); value = '' } }}
    disabled={disabled || !value.trim()}
    use:launcherTip={t('servers.console.send')}
    aria-label={t('servers.console.send')}
  >
    <i class="ti ti-arrow-up"></i>
  </button>
</div>

<style>
  .console-input {
    position: relative;
    display: flex; align-items: center; gap: 8px;
    margin: 10px 12px 12px; padding: 5px 5px 5px 14px;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: 14px;
    transition: border-color .15s, box-shadow .15s;
  }
  .console-input:focus-within {
    border-color: color-mix(in srgb, var(--pcol, var(--orange)) 65%, transparent);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--pcol, var(--orange)) 14%, transparent);
  }
  .ci-sug {
    position: absolute; left: 8px; bottom: calc(100% + 6px); z-index: 20; min-width: 240px; max-width: 360px;
    background: var(--bg-window); border: 1px solid var(--border); border-radius: 12px; padding: 4px;
    box-shadow: 0 10px 28px rgba(0,0,0,.35); display: flex; flex-direction: column; gap: 2px;
  }
  .ci-sug-row {
    display: flex; align-items: center; gap: 8px; padding: 5px 8px; border-radius: 8px; border: none;
    background: transparent; color: var(--text); cursor: pointer; text-align: left; font: 500 12.5px var(--font-mono);
  }
  .ci-sug-row.on, .ci-sug-row:hover { background: var(--hover); }
  .ci-sug-name { flex: 1; }
  .ci-sug-op { color: #f5b301; }
  .ci-sug-ban { color: #ef4444; }
  .ci-sug-st { color: var(--text-dim); font: 400 11px var(--font-ui); }
  .ci-prompt { color: var(--pcol, var(--orange)); font: 700 14px var(--font-mono); flex-shrink: 0; }
  .ci-cmd {
    flex: 1; min-width: 0; background: transparent; border: none;
    padding: 7px 2px; color: var(--text); font: 400 12.5px var(--font-mono); outline: none;
  }
  .ci-cmd::placeholder { color: var(--text-dim); }
  .ci-cmd:disabled { opacity: .5; cursor: not-allowed; }
  .ci-send {
    width: 32px; height: 32px; flex-shrink: 0; border-radius: 10px; cursor: pointer;
    display: flex; align-items: center; justify-content: center; font-size: 15px;
    background: var(--hover); border: 1px solid transparent; color: var(--text-dim);
    transition: background .15s, color .15s, transform .12s, border-color .15s;
  }
  .ci-send.ready { background: var(--pcol, var(--orange)); color: #1a0f00; border-color: var(--pcol, var(--orange)); }
  .ci-send.ready:hover { transform: translateY(-1px); }
  .ci-send:disabled { cursor: not-allowed; }
</style>
