<script lang="ts" module>
  export interface StOption {
    value: string
    label: string
    icon?: string
    head?: string
    cape?: string
    /** Картинка-іконка (png/data URL) — не піксельна, на відміну від head. */
    img?: string
    /** Колір плитки для icon/img (напр. колір сервера). */
    color?: string
    /** Другий рядок під назвою. */
    sub?: string
    /** Назва групи: заголовок показується перед першим пунктом групи. */
    group?: string
  }
</script>

<script lang="ts">
  import type { Snippet } from 'svelte'
  let {
    value, options, onchange,
    placeholder = '', disabled = false, editable = false,
    emptyText = '', ariaLabel = '', minWidth = '200px', menuHeader,
  }: {
    value: string
    options: StOption[]
    onchange: (v: string) => void
    placeholder?: string
    disabled?: boolean
    editable?: boolean
    emptyText?: string
    ariaLabel?: string
    minWidth?: string
    /** Вміст угорі меню (напр. фільтр). */
    menuHeader?: Snippet
  } = $props()

  let open = $state(false)
  let rootEl = $state<HTMLDivElement | undefined>()
  let menuEl = $state<HTMLDivElement | undefined>()
  let typed = $state<string | null>(null)

  const current = $derived(options.find((o) => o.value === value))
  const shown = $derived.by(() => {
    if (!editable || typed === null || typed.trim() === '') return options
    const q = typed.trim().toLowerCase()
    return options.filter((o) => o.label.toLowerCase().includes(q) || o.value.toLowerCase().includes(q) || (o.sub ?? '').toLowerCase().includes(q))
  })

  $effect(() => {
    if (!open) return
    const close = () => { open = false; typed = null }
    // Меню винесене в body: клік усередині нього (фільтр, заголовок) — не «клік поза меню».
    const onDocClick = (e: MouseEvent) => {
      const tgt = e.target as Node | null
      if (tgt && (menuEl?.contains(tgt) || rootEl?.contains(tgt))) return
      close()
    }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') close() }
    document.addEventListener('click', onDocClick)
    document.addEventListener('keydown', onKey)
    return () => { document.removeEventListener('click', onDocClick); document.removeEventListener('keydown', onKey) }
  })

  $effect(() => {
    if (!open || !menuEl || !rootEl) return
    const el = menuEl, root = rootEl
    document.body.appendChild(el)
    const place = () => {
      const r = root.getBoundingClientRect()
      const w = Math.max(r.width, 190)
      const below = window.innerHeight - r.bottom
      el.style.position = 'fixed'
      el.style.minWidth = `${w}px`
      el.style.maxHeight = '280px'
      el.style.overflowY = 'auto'
      el.style.left = `${Math.max(8, Math.min(r.left, window.innerWidth - w - 8))}px`
      if (below < 220 && r.top > below) { el.style.top = 'auto'; el.style.bottom = `${window.innerHeight - r.top + 4}px` }
      else { el.style.bottom = 'auto'; el.style.top = `${r.bottom + 4}px` }
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => { window.removeEventListener('resize', place); window.removeEventListener('scroll', place, true); el.remove() }
  })

  function pick(o: StOption) { open = false; typed = null; onchange(o.value) }
</script>

{#snippet visual(o: StOption | undefined)}
  {#if o?.head}
    <img class="sts-head" src={o.head} alt="" />
    {#if o.cape}<img class="sts-cape" src={o.cape} alt="" />{/if}
  {:else if o?.img}
    <span class="sts-tile" style={o.color ? `--tile:${o.color}` : ''}><img src={o.img} alt="" /></span>
  {:else if o?.icon && o.color}
    <span class="sts-tile" style="--tile:{o.color}"><i class="ti {o.icon}"></i></span>
  {:else if o?.icon}
    <i class="ti {o.icon}"></i>
  {/if}
{/snippet}

<div class="st-select sts" class:rich={editable && !!current && typed === null} bind:this={rootEl} style="min-width:{minWidth}">
  {#if editable}
    {#if current && typed === null}<span class="sts-inlead">{@render visual(current)}</span>{/if}
    <input class="st-input mono grow" type="text" autocomplete="off" spellcheck="false"
           value={typed ?? (current?.label ?? value)} placeholder={current ? current.value : placeholder} {disabled} aria-label={ariaLabel}
           title={current?.value ?? ''}
           onfocus={() => { open = true; typed = '' }}
           onblur={() => setTimeout(() => { if (!open) typed = null }, 150)}
           onclick={(e) => { e.stopPropagation(); open = true }}
           oninput={(e) => { typed = (e.currentTarget as HTMLInputElement).value; open = true }}
           onchange={(e) => { onchange((e.currentTarget as HTMLInputElement).value.trim()); typed = null }} />
  {:else}
    <button type="button" class="st-select-btn" class:open aria-haspopup="listbox" aria-expanded={open}
            aria-label={ariaLabel || current?.label || placeholder} {disabled}
            onclick={(e) => { e.stopPropagation(); open = !open }}>
      <span class="sts-cur">
        {@render visual(current)}
        <span class="sts-label">{current?.label ?? placeholder}</span>
      </span>
      <i class="ti ti-chevron-down"></i>
    </button>
  {/if}

  {#if open && !disabled}
    <div class="st-menu" role="listbox" tabindex="-1" bind:this={menuEl} onclick={(e) => e.stopPropagation()} onkeydown={(e) => e.stopPropagation()}>
      {#if menuHeader}<div class="sts-mhead">{@render menuHeader()}</div>{/if}
      {#each shown as o, i (o.value)}
        {#if o.group && o.group !== shown[i - 1]?.group}<div class="sts-group">{o.group}</div>{/if}
        <button type="button" role="option" aria-selected={value === o.value} class:sel={value === o.value} class:two={!!o.sub}
                class:rich={!!(o.sub || o.img || o.color)} style={o.color ? `--pcol:${o.color}` : ''} onclick={() => pick(o)}>
          <span class="sts-cur">
            {@render visual(o)}
            <span class="sts-txt">
              <span class="sts-label">{o.label}</span>
              {#if o.sub}<span class="sts-sub">{o.sub}</span>{/if}
            </span>
          </span>
          {#if value === o.value}<i class="ti ti-check"></i>{/if}
        </button>
      {:else}
        {#if emptyText}<div class="sts-empty">{emptyText}</div>{/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .sts { display: inline-block; }
  .sts :global(.st-select-btn) { width: 100%; }
  .sts-cur { display: inline-flex; align-items: center; gap: 8px; min-width: 0; }
  .sts-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sts-cur > i { font-size: 15px; color: var(--text-mute); transform: none !important; }
  .sts-head { width: 22px; height: 22px; border-radius: 6px; object-fit: cover; image-rendering: pixelated; flex: none; }
  .sts-cape { width: 18px; height: 22px; border-radius: 5px; object-fit: cover; image-rendering: pixelated; flex: none; }
  .sts-empty { padding: 10px 12px; font-size: 12px; color: var(--text-mute); }
  .sts-tile { width: 22px; height: 22px; border-radius: 6px; flex: none; display: inline-flex; align-items: center; justify-content: center;
    background: var(--bg-input); overflow: hidden; }
  .sts-tile img { width: 100%; height: 100%; object-fit: cover; }
  .sts-tile i { font-size: 14px; color: var(--tile, var(--orange)); }
  .sts-txt { display: flex; flex-direction: column; min-width: 0; line-height: 1.2; }
  .sts-sub { font-size: var(--fs-min); color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  /* Рядки з іконкою/другим рядком — як у виборі збірки (PackPicker). */
  .st-menu button.rich { padding: 6px 8px; border-radius: var(--r-md); gap: 9px; transition: background .15s, box-shadow .15s; }
  .st-menu button.rich .sts-cur { gap: 9px; }
  .st-menu button.rich .sts-tile { width: 28px; height: 28px; border-radius: 7px; }
  .st-menu button.rich .sts-tile i { font-size: 14px; }
  .st-menu button.rich .sts-label { font-size: 12.5px; font-weight: 700; color: var(--text); }
  .st-menu button.rich .sts-txt { gap: 2px; }
  .st-menu button.rich.sel { background: color-mix(in srgb, var(--pcol, var(--orange)) 12%, var(--hover)); box-shadow: inset 2px 0 0 0 var(--pcol, var(--orange)); }
  .st-menu button.rich.sel > :global(.ti-check) { color: var(--pcol, var(--orange)); }
  .sts-group { padding: 8px 12px 4px; font-size: 10.5px; font-weight: 700; letter-spacing: .04em; text-transform: uppercase; color: var(--text-dim); }
  .sts-mhead { padding: 6px 8px; border-bottom: 1px solid var(--border, rgba(255,255,255,.08)); margin-bottom: 4px; }
  .sts.rich { position: relative; }
  .st-menu .sts-cur, .st-select-btn .sts-cur { flex: 1; }
  .sts :global(.st-input::placeholder) { font-family: var(--font-ui); }
  .sts-inlead { position: absolute; left: 10px; top: 50%; transform: translateY(-50%); display: inline-flex; pointer-events: none; z-index: 1; }
  .sts.rich :global(.st-input) { padding-left: 40px; font-family: inherit; font-weight: 600; }
</style>
