<script lang="ts">
  import { tick } from 'svelte'
  import { t } from '../i18n.svelte'
  import BuddyGame from './BuddyGame.svelte'
  import { buddy, dropLine, holdLine, linger, press, startGame, tell, type Line } from './buddy.svelte'

  // Хмаринка над головою персонажа й розмова з ним. Висить поверх сторінки, але під діалогами.
  let { name }: { name: string } = $props()

  let W = $state(0), H = $state(0)
  let text = $state('')
  let field = $state<HTMLInputElement | null>(null)
  let list = $state<HTMLElement | null>(null)

  const half = $derived(buddy.game ? 112 : buddy.chat ? 160 : 140)
  const x = $derived(buddy.spot ? Math.max(half + 8, Math.min(W - half - 8, buddy.spot.x)) : 0)
  // Хмаринці завжди лишається місце згори, навіть коли персонажа підкинули.
  const up = $derived(buddy.spot ? Math.max(8, Math.min(H - (buddy.game ? 370 : buddy.chat ? 250 : 110), H - buddy.spot.y + 10)) : 0)
  const tail = $derived(buddy.spot ? Math.max(18, Math.min(half * 2 - 18, buddy.spot.x - x + half)) : half)

  $effect(() => {
    if (!buddy.chat) return
    void buddy.log.length; void buddy.thinking
    void tick().then(() => list?.scrollTo({ top: list.scrollHeight }))
  })
  async function open() {
    dropLine()
    buddy.chat = true
    await tick()
    field?.focus()
  }
  const close = () => { buddy.chat = false; buddy.near = false }
  function send(e: SubmitEvent) {
    e.preventDefault()
    const said = text
    if (!said.trim() || buddy.thinking) return
    text = ''
    void tell(said, name)
  }
</script>

{#snippet choices(line: Line)}
  {#if line.buttons.length}
    <div class="acts">
      {#each line.buttons as b, i (b.label)}<button class="btn {i ? 'btn-ghost' : 'btn-primary'}" onclick={() => press(line, b.deed)}>{t('mascot.b.' + b.label)}</button>{/each}
    </div>
  {/if}
{/snippet}

<div class="mascot-talk" bind:clientWidth={W} bind:clientHeight={H}>
  {#if buddy.spot}
    {#if buddy.game}
      <div class="box game" role="dialog" aria-label={t('mascot.game')} style:left="{x - half}px" style:bottom="{up}px" style:width="{half * 2}px" style:--tail="{tail}px"><BuddyGame {name} /></div>
    {:else if buddy.chat}
      <div class="box chat" role="dialog" tabindex="-1" aria-label={name} style:left="{x - half}px" style:bottom="{up}px" style:width="{half * 2}px" style:--tail="{tail}px" style:max-height="{H - up - 8}px"
        onkeydown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); close() } }}>
        <header><b>{name}</b><button class="x" onclick={close} aria-label={t('mascot.chatClose')}><i class="ti ti-x"></i></button></header>
        <div class="log" bind:this={list} aria-live="polite">
          {#each buddy.log as l (l.id)}<div class="msg" class:mine={l.mine}><p>{l.text}</p>{@render choices(l)}</div>{/each}
          {#if buddy.thinking}<div class="msg"><p class="dots"><i></i><i></i><i></i></p></div>{/if}
        </div>
        <form onsubmit={send}>
          <input bind:this={field} bind:value={text} maxlength="500" placeholder={t('mascot.chatInput')} aria-label={t('mascot.chatInput')} />
          <button class="send" disabled={!text.trim() || buddy.thinking} aria-label={t('mascot.chatSend')}><i class="ti ti-send"></i></button>
        </form>
      </div>
    {:else if buddy.line}
      {@const line = buddy.line}
      {#key line.id}
        <div class="box say" class:through={buddy.busy} role="status" style:left="{x}px" style:bottom="{up}px" style:--tail="{tail - half}px" onmouseenter={holdLine} onmouseleave={linger}>
          <p>{line.text}</p>
          {@render choices(line)}
          <div class="corner">
            <button class="x" onclick={open} aria-label={t('mascot.chat')} title={t('mascot.chat')}><i class="ti ti-message-circle"></i></button>
            <button class="x" onclick={dropLine} aria-label={t('mascot.hush')} title={t('mascot.hush')}><i class="ti ti-x"></i></button>
          </div>
        </div>
      {/key}
    {:else if buddy.near}
      <div class="calls" style:left="{buddy.spot.x}px" style:bottom="{up}px">
        <button class="call" onclick={open} aria-label={t('mascot.chat')} title={t('mascot.chat')}><i class="ti ti-message-circle"></i></button>
        <button class="call" onclick={startGame} aria-label={t('mascot.game')} title={t('mascot.game')}><i class="ti ti-tic-tac"></i></button>
      </div>
    {/if}
  {/if}
</div>

<style>
  .mascot-talk { position: absolute; inset: 0; z-index: 6; pointer-events: none; }
  .box { position: absolute; box-sizing: border-box; pointer-events: auto; border: 1px solid var(--border-hi); border-radius: 14px; background: var(--bg-card); color: var(--text); box-shadow: 0 8px 28px rgba(0, 0, 0, .28); animation: pop .18s ease-out; }
  .box::after { content: ''; position: absolute; bottom: -6px; width: 10px; height: 10px; rotate: 45deg; border: solid var(--border-hi); border-width: 0 1px 1px 0; background: var(--bg-card); }
  .say { display: flex; flex-direction: column; gap: 8px; width: max-content; max-width: 280px; padding: 10px 62px 10px 13px; translate: -50% 0; }
  /* Їде на курсорі чи визирає з-за краю: хмаринка не перехоплює клацань. */
  .through { pointer-events: none; }
  .say::after { left: calc(50% + var(--tail) - 5px); }
  .say p { font: 500 13px/1.4 var(--font-ui); }
  p { margin: 0; overflow-wrap: anywhere; }
  .corner { position: absolute; top: 5px; right: 5px; display: flex; }
  .acts { display: flex; flex-wrap: wrap; gap: 6px; }
  .acts .btn { padding: 5px 11px; font-size: 12px; }
  .x { display: grid; place-items: center; width: 26px; height: 26px; border: 0; border-radius: 8px; background: none; color: var(--text-mute); font-size: 14px; cursor: pointer; }
  .x:hover { background: var(--hover); color: var(--text); }
  .calls { position: absolute; translate: -50% 0; display: flex; gap: 6px; }
  .call { display: grid; place-items: center; width: 34px; height: 34px; pointer-events: auto; border: 1px solid var(--border-hi); border-radius: 50%; background: var(--bg-card); color: var(--orange); font-size: 18px; cursor: pointer; animation: pop .15s ease-out; }
  .call:hover { border-color: var(--orange); }
  .game { display: flex; flex-direction: column; }
  .game::after { left: calc(var(--tail) - 5px); }
  .chat { display: flex; flex-direction: column; }
  .chat::after { left: calc(var(--tail) - 5px); }
  header { display: flex; align-items: center; justify-content: space-between; padding: 8px 8px 6px 14px; border-bottom: 1px solid var(--border); }
  header b { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 700 13px var(--font-ui); }
  .log { display: flex; flex-direction: column; gap: 6px; min-height: 90px; max-height: 260px; padding: 10px; overflow-y: auto; }
  .msg { align-self: flex-start; display: flex; flex-direction: column; gap: 6px; max-width: 88%; }
  .msg p { padding: 7px 11px; border-radius: 12px 12px 12px 4px; background: var(--hover-strong); font: 500 13px/1.4 var(--font-ui); }
  .mine { align-self: flex-end; }
  .mine p { border-radius: 12px 12px 4px 12px; background: color-mix(in srgb, var(--orange) 24%, var(--bg-card)); }
  form { display: flex; gap: 6px; padding: 8px; border-top: 1px solid var(--border); }
  input { flex: 1; min-width: 0; padding: 8px 11px; border: 1px solid var(--border); border-radius: 10px; background: var(--hover); color: var(--text); font: 500 13px var(--font-ui); }
  .send { width: 36px; border: 0; border-radius: 10px; background: var(--orange); color: #fff; font-size: 16px; cursor: pointer; }
  .send:disabled { opacity: .45; cursor: default; }
  .dots { display: flex; gap: 4px; }
  .dots i { width: 6px; height: 6px; border-radius: 50%; background: var(--text-mute); animation: dot 1s infinite alternate; }
  .dots i:nth-child(2) { animation-delay: .25s; }
  .dots i:nth-child(3) { animation-delay: .5s; }
  @keyframes pop { from { opacity: 0; scale: .92; } }
  @keyframes dot { to { opacity: .25; } }
</style>
