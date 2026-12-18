<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import Portal from './Portal.svelte'
  import { t } from '../i18n.svelte'
  import { pad } from './controllerState.svelte'
  import { BTN, setPadButtonHook } from './controller'
  import ControllerGlyph from './ControllerGlyph.svelte'

  const LAYOUTS: Record<string, string[][]> = {
    uk: [
      '1234567890'.split(''),
      'йцукенгшщзхї'.split(''),
      'фівапролджєґ'.split(''),
      'ячсмитьбю.-_'.split(''),
    ],
    en: [
      '1234567890'.split(''),
      'qwertyuiop'.split(''),
      'asdfghjkl'.split(''),
      'zxcvbnm.-_@'.split(''),
    ],
  }

  let lang = $state<'uk' | 'en'>('uk')
  let shift = $state(false)
  const target = $derived(pad.oskTarget)
  let draft = $state('')
  const isPassword = $derived(target instanceof HTMLInputElement && target.type === 'password')
  const isNumber = $derived(target instanceof HTMLInputElement && target.type === 'number')
  // Багаторядкове поле (чат): «Надіслати» і клавіатура лишається відкритою для наступного повідомлення.
  const isChat = $derived(target instanceof HTMLTextAreaElement)
  const rowsView = $derived(isNumber ? [['1', '2', '3', '4', '5', '6', '7', '8', '9', '0', '.', '-']] : LAYOUTS[lang])

  let oskH = $state(0)
  $effect(() => {
    const root = document.documentElement
    root.dataset.osk = 'on'
    root.style.setProperty('--osk-h', oskH + 'px')
    // Поле вводу (чат знизу) має лишитися над клавіатурою й видимим.
    const id = window.setTimeout(() => pad.oskTarget?.scrollIntoView({ block: 'nearest' }), 80)
    return () => { window.clearTimeout(id) }
  })
  onDestroy(() => {
    const root = document.documentElement
    delete root.dataset.osk
    root.style.removeProperty('--osk-h')
  })
  const label = $derived(target?.getAttribute('aria-label') || target?.closest('label')?.textContent?.trim() || '')
  const placeholder = $derived(target?.placeholder || '')

  onMount(() => {
    draft = target?.value ?? ''
    target?.scrollIntoView({ block: 'center', behavior: 'smooth' })
    // Фокус одразу на першу клавішу, щоб A не пішов «в порожнечу».
    const id = requestAnimationFrame(() => document.querySelector<HTMLElement>('.osk-dock [data-pad-default]')?.focus({ preventScroll: true }))
    return () => cancelAnimationFrame(id)
  })

  function write(v: string) {
    draft = v
    const el = pad.oskTarget
    if (!el) return
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
    const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set
    if (setter) setter.call(el, v); else el.value = v
    el.dispatchEvent(new Event('input', { bubbles: true }))
  }
  function type(ch: string) { write(draft + (shift ? ch.toUpperCase() : ch)); if (shift) shift = false }
  function backspace() { write(Array.from(draft).slice(0, -1).join('')) }
  function done(enter: boolean) {
    const el = pad.oskTarget
    pad.oskTarget = null
    if (!el) return
    el.dispatchEvent(new Event('change', { bubbles: true }))
    el.focus({ preventScroll: true })
    if (enter) el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true, cancelable: true }))
  }
  function submit() {
    const el = pad.oskTarget
    if (!el) return
    if (!isChat) { done(true); return }
    if (!draft.trim()) return
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true, cancelable: true }))
    // Після відправки поле очищується самим чатом.
    window.setTimeout(() => { draft = el.value ?? '' }, 60)
  }

  // X — стерти, Y — пробіл, RB — регістр, LB — мова, Start — готово.
  onMount(() => {
    setPadButtonHook((b) => {
      if (b === BTN.X) { backspace(); return true }
      if (b === BTN.Y) { type(' '); return true }
      if (b === BTN.RB || b === BTN.RT) { shift = !shift; return true }
      if (b === BTN.LB || b === BTN.LT) { lang = lang === 'uk' ? 'en' : 'uk'; return true }
      if (b === BTN.START) { submit(); return true }
      return false
    })
    return () => setPadButtonHook(null)
  })
</script>

<Portal>
  <div class="osk-dock" role="dialog" aria-modal="true" aria-label={label}>
    <div class="osk" bind:clientHeight={oskH}>
      <div class="osk-head">
        <span class="osk-label">{label}</span>
        <div class="osk-field" aria-live="polite">{#if draft}{isPassword ? '•'.repeat(draft.length) : draft}{:else}<span class="osk-ph">{placeholder}</span>{/if}<span class="osk-caret"></span></div>
        {#if isChat}<button class="btn btn-ghost" onclick={() => done(false)}>{t('pad.osk.done')}</button>{/if}
        <button class="btn btn-primary" onclick={submit}><i class="ti {isChat ? 'ti-send' : 'ti-check'}"></i> {isChat ? t('pad.osk.send') : t('pad.osk.done')}</button>
      </div>
      <div class="osk-keys">
        {#each rowsView as row, ri (ri)}
          <div class="osk-row">
            {#each row as k, ki (k)}
              <button class="osk-key" data-pad data-pad-default={ri === (isNumber ? 0 : 1) && ki === 0 ? '' : undefined} onclick={() => type(k)}>{shift ? k.toUpperCase() : k}</button>
            {/each}
          </div>
        {/each}
        <div class="osk-row">
          <button class="osk-key wide" data-pad aria-label="Shift" aria-pressed={shift} onclick={() => { shift = !shift }}><i class="ti ti-arrow-big-up"></i></button>
          {#if !isNumber}<button class="osk-key wide" data-pad onclick={() => { lang = lang === 'uk' ? 'en' : 'uk' }}>{lang.toUpperCase()}</button>{/if}
          <button class="osk-key space" data-pad aria-label={t('pad.osk.space')} onclick={() => type(' ')}>␣</button>
          <button class="osk-key wide" data-pad aria-label={t('pad.osk.erase')} onclick={backspace}><i class="ti ti-backspace"></i></button>
        </div>
      </div>
      <div class="osk-legend">
        <span><ControllerGlyph name="west" size={20} /> {t('pad.osk.erase')}</span>
        <span><ControllerGlyph name="north" size={20} /> {t('pad.osk.space')}</span>
        <span><ControllerGlyph name="lb" size={20} /><ControllerGlyph name="rb" size={20} /> {t('pad.osk.langCase')}</span>
        <span><ControllerGlyph name="start" size={20} /> {isChat ? t('pad.osk.send') : t('pad.osk.done')}</span>
        <span><ControllerGlyph name="east" size={20} /> {t('pad.close')}</span>
      </div>
    </div>
  </div>
</Portal>

<style>
  .osk-dock { position: fixed; left: 0; right: 0; bottom: 0; z-index: 2100000; display: flex; justify-content: center; pointer-events: none; }
  .osk {
    pointer-events: auto; width: min(900px, 100%); box-sizing: border-box; padding: 14px 18px 10px;
    display: flex; flex-direction: column; gap: 10px; border-radius: 18px 18px 0 0;
    background: color-mix(in srgb, var(--bg-card, #161616) 96%, transparent); backdrop-filter: blur(12px);
    border: 1px solid var(--border, rgba(255,255,255,.1)); border-bottom: 0; box-shadow: 0 -14px 40px rgba(0,0,0,.5);
    animation: osk-in .2s ease both;
  }
  @keyframes osk-in { from { transform: translateY(40px); opacity: 0; } to { transform: none; opacity: 1; } }
  .osk-head { display: flex; align-items: center; gap: 10px; }
  .osk-label { font-size: 13px; font-weight: 700; color: var(--text-mute); max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .osk-field {
    flex: 1; min-width: 0; min-height: 44px; display: flex; align-items: center; padding: 6px 14px; border-radius: 12px; font-size: 20px; font-weight: 700; color: var(--text);
    background: var(--bg-input, rgba(255,255,255,.06)); border: 2px solid var(--blue, #4aa3ff); overflow: hidden; white-space: pre; text-overflow: clip;
  }
  .osk-ph { color: var(--text-mute); font-weight: 500; }
  .osk-caret { flex: none; width: 2px; height: 1.2em; margin-left: 2px; background: var(--blue, #4aa3ff); animation: osk-blink 1s steps(1) infinite; }
  @keyframes osk-blink { 50% { opacity: 0; } }
  .osk-keys { display: flex; flex-direction: column; gap: 6px; }
  .osk-row { display: flex; justify-content: center; gap: 6px; }
  .osk-key {
    min-width: 46px; height: 44px; padding: 0 10px; border-radius: 10px; font-size: 18px; font-weight: 700; cursor: pointer;
    color: var(--text); background: var(--bg-card, #161616); border: 1px solid var(--border, rgba(255,255,255,.1));
  }
  .osk-key.wide { min-width: 76px; }
  .osk-key.space { flex: 1; max-width: 380px; }
  .osk-key[aria-pressed="true"] { background: var(--blue, #4aa3ff); color: #fff; }
  .osk-legend { display: flex; flex-wrap: wrap; justify-content: center; gap: 16px; font-size: 12.5px; color: var(--text-mute); }
  .osk-legend span { display: inline-flex; align-items: center; gap: 5px; }
  @media (prefers-reduced-motion: reduce) { .osk-caret, .osk { animation: none; } }
</style>
