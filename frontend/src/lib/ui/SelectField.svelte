<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  // Замінює нативний <select> у сторінках збірок, щоб меню виглядало як решта UI лаунчера (без ванільних стрілок ОС).

  export interface SelectOption {
    value: string
    label: string
    icon?: string
    head?: string
    color?: string
    cape?: string
    badgeIcon?: string
    badgeTitle?: string
  }

  let {
    value,
    options,
    onchange,
    placeholder = '',
    disabled = false,
    minWidth = '160px',
    ariaLabel = '',
    editable = false,
    emptyText = '',
    size = 'md' as 'md' | 'lg',
    class: className = ''
  } = $props<{
    value: string
    options: SelectOption[]
    onchange: (v: string) => void
    placeholder?: string
    disabled?: boolean
    minWidth?: string
    ariaLabel?: string
    class?: string
    editable?: boolean
    emptyText?: string
    size?: 'md' | 'lg'
  }>()

  let open = $state(false)
  let rootEl = $state<HTMLDivElement | undefined>()
  let menuEl = $state<HTMLDivElement | undefined>()

  const current = $derived((options ?? []).find((o: SelectOption) => o.value === value))


  const filteredOptions = $derived.by((): SelectOption[] => {
    if (!editable || !value) return options
    const q = value.trim().toLowerCase()
    if (!q) return options
    return (options ?? []).filter((o: SelectOption) =>
      o.value.toLowerCase().includes(q) || o.label.toLowerCase().includes(q)
    )
  })

  $effect(() => {
    if (!open) return
    const close = () => { open = false }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') open = false }
    document.addEventListener('click', close)
    window.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('click', close)
      window.removeEventListener('keydown', onKey, true)
    }
  })

  $effect(() => {
    if (!open || !menuEl || !rootEl) return
    const el = menuEl
    const root = rootEl
    document.body.appendChild(el)
    const pos = () => {
      const r = root.getBoundingClientRect()
      const mw = Math.min(Math.max(r.width, 200), window.innerWidth - 16)
      el.style.position = 'fixed'
      el.style.top = `${Math.min(r.bottom + 4, Math.max(8, window.innerHeight - 60))}px`
      el.style.left = `${Math.max(8, Math.min(r.left, window.innerWidth - mw - 8))}px`
      el.style.minWidth = `${mw}px`
    }
    pos()
    window.addEventListener('resize', pos)
    window.addEventListener('scroll', pos, true)
    return () => {
      window.removeEventListener('resize', pos)
      window.removeEventListener('scroll', pos, true)
      el.remove()
    }
  })

  function pick(o: SelectOption) {
    open = false
    onchange(o.value)
  }

  function toggle(e: Event) {
    if (disabled) return
    e.stopPropagation()
    open = !open
  }

  let brokenHeads = $state<Set<string>>(new Set())
  function markBroken(src: string) {
    if (brokenHeads.has(src)) return
    brokenHeads = new Set(brokenHeads).add(src)
  }
</script>

<div class="sf {className}" class:open class:disabled={disabled} class:sf-lg={size === 'lg'} style="min-width:{minWidth};width:{minWidth === '100%' ? '100%' : 'auto'}" bind:this={rootEl}>
  {#if editable}
    <input
      class="sf-input"
      type="text"
      value={value}
      placeholder={placeholder}
      disabled={disabled}
      aria-label={ariaLabel || placeholder}
      spellcheck="false"
      oninput={(e: any) => { open = true; onchange(e.currentTarget.value) }}
      onfocus={() => { if (!disabled) open = true }}
      onclick={(e) => { if (disabled) return; e.stopPropagation() }}
      onkeydown={(e) => { if (e.key === 'Enter' || e.key === 'Escape') open = false }}
    />
    <i class="ti ti-chevron-down tr"></i>
  {:else}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="sf-trigger" role="button" tabindex={disabled ? -1 : 0}
         aria-label={ariaLabel || current?.label || placeholder}
         use:launcherTip={current?.label || placeholder}
         onclick={toggle}>
      {#if current?.head && !brokenHeads.has(current.head)}
        <span class="sf-avatars">
          <img class="sf-head" src={current.head} alt="" onerror={() => markBroken(current!.head!)} />
          {#if current?.cape}
            <img class="sf-cape" src={current.cape} alt="" />
          {/if}
        </span>
      {:else if current?.icon || current?.head}
        <span class="sf-ic" style={current.color ? `--pcol:${current.color}` : undefined}>
          <i class="ti {current.icon || 'ti-package'}"></i>
        </span>
      {/if}
      <span class="sf-label">{current?.label ?? placeholder}</span>
      <i class="ti ti-chevron-down tr"></i>
    </div>
  {/if}
  {#if open && !disabled}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="sf-menu" class:sf-lg={size === 'lg'} bind:this={menuEl} onclick={(e) => e.stopPropagation()}>
      {#each filteredOptions as opt}
        <button class="sf-item" class:sel={value === opt.value} onclick={() => pick(opt)} use:launcherTip={opt.label}>
          {#if opt.head && !brokenHeads.has(opt.head)}
            <span class="sf-avatars">
              <img class="sf-head" src={opt.head} alt="" onerror={() => markBroken(opt.head!)} />
              {#if opt.cape}
                <img class="sf-cape" src={opt.cape} alt="" />
              {/if}
            </span>
          {:else if opt.icon || opt.head}
            <span class="sf-ic" style={opt.color ? `--pcol:${opt.color}` : undefined}>
              <i class="ti {opt.icon || 'ti-package'}"></i>
            </span>
          {/if}
          <span class="sf-label">{opt.label}</span>
          {#if opt.badgeIcon}
            <i class="ti {opt.badgeIcon} sf-badge" use:launcherTip={opt.badgeTitle || ''}></i>
          {/if}
        </button>
      {/each}
      {#if editable && filteredOptions.length === 0 && emptyText}
        <div class="sf-empty">{emptyText}</div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .sf { position: relative; display: inline-flex; }
  .sf-trigger {
    display: flex; align-items: center; gap: 8px; width: 100%;
    background: var(--bg-input); border: 1px solid var(--border);
    border-radius: var(--r-md); padding: 9px 32px 9px 12px;
    font-size: 12px; font-weight: 600; color: var(--text);
    cursor: pointer; font-family: inherit;
    transition: border-color .15s;
  }
  .sf-trigger:hover { border-color: var(--border-hi); background: var(--bg-input-hi); }
  .sf.open .sf-trigger, .sf.open .sf-input { border-color: var(--violet); box-shadow: 0 0 0 2px rgba(123,77,255,.2); }
  .sf.disabled .sf-trigger, .sf.disabled .sf-input { opacity: .5; cursor: not-allowed; }
  .sf-trigger .lf { color: var(--orange); font-size: 14px; }
  .sf-ic {
    width: 20px; height: 20px; min-width: 20px; border-radius: 6px; flex-shrink: 0;
    display: inline-flex; align-items: center; justify-content: center;
    background: color-mix(in srgb, var(--pcol, var(--orange)) 16%, var(--bg-input-hi));
    color: var(--pcol, var(--orange)); font-size: 12px;
  }
  .sf-item .sf-ic { font-size: 11px; }
  .sf .tr {
    position: absolute; right: 10px; top: 50%; transform: translateY(-50%);
    color: var(--text-mute); font-size: 14px; pointer-events: none;
  }
  .sf-label { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sf-avatars { display: inline-flex; align-items: center; gap: 3px; flex-shrink: 0; }
  .sf-head { width: 20px; height: 20px; border-radius: 6px; object-fit: cover; flex-shrink: 0; }
  .sf-cape {
    width: 11px; height: 13px; border-radius: 2px;
    object-fit: cover; object-position: top center; flex-shrink: 0;
    image-rendering: pixelated;
  }

  .sf-input {
    width: 100%; min-width: 0;
    background: var(--bg-input); border: 1px solid var(--border);
    border-radius: var(--r-md); padding: 9px 32px 9px 12px;
    font-size: 12px; font-weight: 600; color: var(--text);
    font-family: var(--font-mono); outline: none;
    transition: border-color .15s, box-shadow .15s;
  }
  .sf-input::placeholder { color: var(--text-dim); font-family: var(--font-sans); font-weight: 500; }
  .sf-input:focus { border-color: var(--violet); box-shadow: 0 0 0 2px rgba(123,77,255,.2); }

  .sf-menu {
    position: absolute; top: calc(100% + 4px); left: 0; min-width: 100%;
    max-width: min(520px, calc(100vw - 16px));
    z-index: 2147483000;
    background: var(--bg-card); border: 1px solid var(--border);
    border-radius: var(--r-md); box-shadow: 0 8px 24px rgba(0,0,0,.4);
    padding: 4px; display: flex; flex-direction: column; gap: 2px;
    max-height: 260px; overflow-y: auto;
  }
  .sf-item {
    display: flex; align-items: center; gap: 8px; width: 100%; max-width: 100%;
    padding: 8px 10px; border: none; border-radius: var(--r-md);
    background: transparent; color: var(--text); font-family: inherit;
    font-size: 12px; font-weight: 600; text-align: left; cursor: pointer;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
    transition: background .15s, box-shadow .15s;
  }
  .sf-item .sf-label { overflow: hidden; text-overflow: ellipsis; flex: 1; min-width: 0; }
  .sf-item .sf-ic, .sf-item .sf-avatars { flex-shrink: 0; }
  .sf-item:hover { background: var(--hover, rgba(255,255,255,.07)); }
  .sf-item.sel {
    color: var(--pcol, var(--violet));
    background: color-mix(in srgb, var(--pcol, var(--violet)) 12%, var(--hover));
    box-shadow: inset 2px 0 0 0 var(--pcol, var(--violet));
  }
  .sf-item > i { color: var(--orange); }
  .sf-item .sf-head { width: 20px; height: 20px; }
  .sf-item .sf-badge { flex-shrink: 0; color: var(--yellow); font-size: 13px; }
  .sf-empty { padding: 10px 12px; font-size: 11.5px; color: var(--text-dim); text-align: center; }
  .sf-menu::-webkit-scrollbar { width: 6px; }
  .sf-menu::-webkit-scrollbar-thumb { background: var(--hover-strong); border-radius: 3px; }
  .sf-menu::-webkit-scrollbar-track { background: transparent; }

  .sf-lg.sf .sf-trigger, .sf-lg.sf .sf-input { padding: 11px 34px 11px 12px; }
  .sf-lg .sf-ic { width: 28px; height: 28px; min-width: 28px; border-radius: 8px; font-size: 15px; }
  .sf-lg .sf-item .sf-ic { font-size: 13px; }
  .sf-lg .sf-head { width: 28px; height: 28px; border-radius: 8px; }
  .sf-lg .sf-item .sf-head { width: 28px; height: 28px; }
  .sf-lg .sf-cape { width: 15px; height: 18px; }
  .sf-lg .sf-label { font-size: 13px; }
  .sf-lg .sf-item { padding: 9px 11px; gap: 10px; }
  .sf-menu.sf-lg { max-height: 228px; padding: 6px; gap: 3px; }
</style>
