<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  import { untrack } from 'svelte'
  import AnimatedIcon from '../ui/AnimatedIcon.svelte'
  import { packAsset } from './packAssets.svelte'
  import { t } from '../i18n.svelte'
  import { smartImage } from '../ui/smartImage'

  export interface PackRow {
    name: string
    color?: string
    iconUrl?: string
    icon?: string
    loader?: string
    mcVersion?: string
    iconSrc?: string
    note?: { text: string; kind?: 'bad' | 'warn' | 'busy'; icon?: string }
    disabled?: boolean
    /** Варіанти головної збірки: рядки з цими ID розгортаються під нею. */
    variants?: { id: string; label: string }[]
  }
  export interface PackFolderRow {
    name: string
    color?: string
    packIds: string[]
  }
  export interface PackPickerItem { kind: 'pack' | 'folder'; id: string }

  let {
    items = [] as PackPickerItem[],
    rowById = new Map() as Map<string, PackRow>,
    folderById = new Map() as Map<string, PackFolderRow>,
    selected = '',
    onselect = (_id: string) => {},
    multi = false,
    selectedIds = null as null | Set<string>,
    ontoggle = (_id: string) => {},
    query = '',
    subtitle = (_r: PackRow, _id: string) => (_r.loader && _r.mcVersion ? `${_r.loader} · ${_r.mcVersion}` : (_r.mcVersion || _r.loader || '')),
    rowActions = null as null | ((packId: string) => any),
    emptyText = '',
    selectable = true,
    allowedIds = null as null | Set<string>,
    class: cls = '',
  }: {
    items?: PackPickerItem[]
    rowById?: Map<string, PackRow>
    folderById?: Map<string, PackFolderRow>
    selected?: string
    onselect?: (id: string) => void
    multi?: boolean
    selectedIds?: Set<string> | null
    ontoggle?: (id: string) => void
    query?: string
    subtitle?: (r: PackRow, id: string) => string
    rowActions?: ((packId: string) => any) | null
    emptyText?: string
    selectable?: boolean
    allowedIds?: Set<string> | null
    class?: string
  } = $props()

  let openIds = $state<string[]>([])
  function toggle(id: string) {
    openIds = openIds.includes(id) ? openIds.filter(x => x !== id) : [...openIds, id]
  }

  const q = $derived(query.trim().toLowerCase())

  // Тека з вибраним варіантом відкривається сама: інакше ціль не видно.
  $effect(() => {
    if (!selected) return
    for (const [fid, f] of folderById) {
      const holds = f.packIds.some(pid => rowById.get(pid)?.variants?.some(v => v.id === selected))
      if (holds) untrack(() => { if (!openIds.includes(fid)) openIds = [...openIds, fid] })
    }
  })

  // Чи збігається збірка з пошуком (назва + loader/версія) і чи входить у дозволену підмножину (allowedIds).
  function matches(id: string, r: PackRow | undefined): boolean {
    if (!r) return false
    return selfMatches(id, r) || variantsOf(r).some(v => selfMatches(v.id, rowById.get(v.id)!, v.label))
  }

  function variantsOf(r: PackRow) {
    return (r.variants ?? []).filter(v => rowById.has(v.id))
  }

  function selfMatches(id: string, r: PackRow, label = ''): boolean {
    if (allowedIds && !allowedIds.has(id)) return false
    if (!q) return true
    const hay = `${r.name} ${label} ${r.loader ?? ''} ${r.mcVersion ?? ''}`.toLowerCase()
    return hay.includes(q)
  }

  const visible = $derived.by((): (PackPickerItem & { autoOpen?: boolean })[] => {
    if (!q && !allowedIds) return items
    const out: (PackPickerItem & { autoOpen?: boolean })[] = []
    for (const it of items) {
      if (it.kind === 'folder') {
        const f = folderById.get(it.id)
        if (!f) continue
        const has = f.packIds.some(pid => matches(pid, rowById.get(pid)))
        if (has) out.push({ kind: 'folder', id: it.id, autoOpen: true })
      } else {
        if (matches(it.id, rowById.get(it.id))) out.push(it)
      }
    }
    return out
  })

  // Варіанти відкриті після кліку по стрілці, під час пошуку, для вибраного варіанта чи коли дозволені лише вони.
  let toggledVariants = $state<Record<string, boolean>>({})
  function variantsOpen(id: string, r: PackRow): boolean {
    const forced = variantsOf(r).some(v => isSel(v.id)
      || (!!q && selfMatches(v.id, rowById.get(v.id)!, v.label)))
      || (!!allowedIds && !allowedIds.has(id))
    return toggledVariants[id] ?? forced
  }

  const effectiveOpen = $derived.by((): Set<string> => {
    const s = new Set(openIds)
    if (q || allowedIds) {
      for (const it of visible) {
        if (it.kind === 'folder' && it.autoOpen) s.add(it.id)
      }
    }
    return s
  })

  const hasAny = $derived(
    items.some(it => it.kind === 'pack' ? matches(it.id, rowById.get(it.id)) : !!folderById.get(it.id)?.packIds.some(pid => matches(pid, rowById.get(pid))))
  )

  // Мульти-режим: чи входить збірка до вибраних (selectedIds).
  function isSel(id: string): boolean {
    return multi ? (selectedIds?.has(id) ?? false) : selected === id
  }

  // Клік по рядку: multi — toggle, інакше — звичайний onselect.
  function handleRowClick(id: string) {
    if (!selectable) return
    if (rowById.get(id)?.disabled) return
    if (multi) ontoggle(id)
    else onselect(id)
  }

  function iconFor(r: PackRow) {
    return r.iconSrc || packAsset(r.iconUrl, 128)
  }
</script>

{#snippet row(id: string, r: PackRow, name: string, inFolder: boolean, allowed: boolean, variants: number, open: boolean)}
  {@const ic = iconFor(r)}
  {@const sel = isSel(id)}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    class="pp-row"
    class:pp-in-folder={inFolder}
    class:sel={sel}
    class:off={r.disabled}
    style="--pcol:{r.color || 'var(--orange)'}"
    role={selectable ? 'button' : undefined}
    onclick={() => handleRowClick(id)}
    tabindex={selectable ? 0 : -1}
    onkeydown={(e) => { if (selectable && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); handleRowClick(id) } }}
  >
    <span class="pp-ic" class:has-icon={!!ic}>
      {#if ic}
        <img src={ic} alt="" loading="lazy" use:smartImage />
      {:else}
        <i class="ti {r.icon || 'ti-puzzle'}"></i>
      {/if}
    </span>
    <span class="pp-info">
      <span class="pp-name" use:launcherTip={name}>{name}</span>
      <span class="pp-sub">{subtitle(r, id)}</span>
      {#if r.note}
        <span class="pp-note {r.note.kind ?? ''}"><i class="ti {r.note.icon ?? (r.note.kind === 'busy' ? 'ti-loader spin' : '')}"></i> {r.note.text}</span>
      {/if}
    </span>
    {#if rowActions && allowed}
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <span class="pp-actions" onclick={(e: any) => e.stopPropagation()}>
        {@render rowActions(id)}
      </span>
    {/if}
    {#if selectable && sel}
      <i class="ti ti-check pp-check"></i>
    {/if}
    {#if variants}
      <button type="button" class="pp-var-toggle" class:open aria-expanded={open} aria-label={t('pack.tab.variants')}
              use:launcherTip={t('pack.tab.variants')} onkeydown={(e) => e.stopPropagation()}
              onclick={(e) => { e.stopPropagation(); toggledVariants[id] = !open }}>
        {variants}<i class="ti ti-chevron-down"></i>
      </button>
    {/if}
  </div>
{/snippet}

{#snippet pack(id: string, r: PackRow, inFolder: boolean)}
  {@const variants = variantsOf(r)}
  {@const open = variants.length > 0 && variantsOpen(id, r)}
  {@render row(id, r, r.name, inFolder, !allowedIds || allowedIds.has(id), variants.length, open)}
  {#if open}
    <div class="pp-variants" style="--pcol:{r.color || 'var(--orange)'}">
      {#each variants as v (v.id)}
        {@const vr = rowById.get(v.id)!}
        {#if (!allowedIds || allowedIds.has(v.id)) && (!q || selfMatches(v.id, vr, v.label) || selfMatches(id, r))}
          {@render row(v.id, vr, v.label, false, true, 0, false)}
        {/if}
      {/each}
    </div>
  {/if}
{/snippet}

<div class="pp-list {cls}">
  {#if !hasAny}
    {#if emptyText}
      <div class="pp-empty"><i class="ti ti-search-off"></i> {emptyText}</div>
    {/if}
  {:else}
    {#each visible as item (item.kind === 'folder' ? 'fld:' + item.id : 'pk:' + item.id)}
      {#if item.kind === 'folder'}
        {@const f = folderById.get(item.id)}
        {#if f}
          {@const fpcol = f.color || 'var(--orange)'}
          {@const isOpen = effectiveOpen.has(item.id)}
          {@const visiblePacks = (q || allowedIds)
            ? f.packIds.filter(pid => matches(pid, rowById.get(pid)))
            : f.packIds}
          {@const fIcons = f.packIds.slice(0, 3).map((pid) => {
            const r = rowById.get(pid)
            const ic = r ? iconFor(r) : undefined
            return { src: ic, paused: false, pcol: r?.color || fpcol, preset: r?.icon || 'ti-puzzle' }
          })}
          <div class="pp-folder" class:open={isOpen} style="--pcol:{fpcol}">
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <div class="pp-folder-head" onclick={() => toggle(item.id)} use:launcherTip={f.name}>
              <div class="pp-stack">
                {#if f.packIds.length === 0}
                  <span class="pp-stack-fallback pp-stack-empty" style="--pcol:{fpcol}"><i class="ti ti-folder"></i></span>
                {:else}
                  {#each fIcons as fic, fii (fii)}
                    {#if fic.src}
                      <AnimatedIcon src={fic.src} paused={fic.paused} alt="" />
                    {:else}
                      <span class="pp-stack-fallback" style="--pcol:{fic.pcol}"><i class="ti {fic.preset}"></i></span>
                    {/if}
                  {/each}
                  {#if f.packIds.length > 3}
                    <span class="pp-more" style="--pcol:{fpcol}">+{f.packIds.length - 3}</span>
                  {/if}
                {/if}
              </div>
              <div class="pp-folder-meta">
                <div class="pp-folder-name">{f.name}</div>
                <div class="pp-folder-count">{visiblePacks.length}</div>
              </div>
              <i class="ti ti-chevron-down pp-folder-arrow"></i>
            </div>
            {#if isOpen}
              <div class="pp-packs">
                <div class="pp-packs-inner">
                {#each visiblePacks as pid (pid)}
                  {@const r = rowById.get(pid)}
                  {#if r}{@render pack(pid, r, true)}{/if}
                {/each}
                </div>
              </div>
            {/if}
          </div>
        {/if}
      {:else}
        {@const r = rowById.get(item.id)}
        {#if r}{@render pack(item.id, r, false)}{/if}
      {/if}
    {/each}
  {/if}
</div>

<style>
  .pp-list { display: flex; flex-direction: column; gap: 2px; }
  .pp-empty {
    display: flex; align-items: center; justify-content: center; gap: 8px;
    padding: 22px 0; color: var(--text-mute); font-size: 12px;
  }
  .pp-empty i { font-size: 16px; }

  .pp-folder {
    border: 1px solid transparent; border-radius: var(--r-md);
    margin: 1px 0; transition: border-color .18s, background .18s;
  }
  .pp-folder:hover { background: var(--hover); }
  .pp-folder.open { background: color-mix(in srgb, var(--pcol, var(--orange)) 6%, var(--hover)); }
  .pp-folder-head {
    display: flex; align-items: center; gap: 8px;
    padding: 6px 7px; cursor: pointer; border-radius: var(--r-md);
    user-select: none;
  }
  .pp-stack { position: relative; width: 30px; height: 30px; flex: 0 0 30px; }
  .pp-stack :global(img), .pp-stack-fallback {
    position: absolute; width: 22px; height: 22px; border-radius: 6px;
    object-fit: cover; border: 1px solid var(--border-hi); background: var(--bg-card);
    left: 0; top: 0;
    max-width: 22px; max-height: 22px;
  }
  .pp-stack :global(img:nth-child(2)), .pp-stack-fallback:nth-child(2) { left: 6px; top: 4px; }
  .pp-stack :global(img:nth-child(3)), .pp-stack-fallback:nth-child(3) { left: 12px; top: 8px; }
  .pp-stack-fallback {
    display: flex; align-items: center; justify-content: center;
    font-size: 13px; color: var(--pcol, var(--orange));
  }
  .pp-stack-fallback i { font-size: 13px; }
  .pp-stack .pp-stack-empty {
    left: 4px; top: 4px; width: 22px; height: 22px;
    background: color-mix(in srgb, var(--pcol, var(--orange)) 14%, var(--bg-card));
    border-color: color-mix(in srgb, var(--pcol, var(--orange)) 35%, var(--border-hi));
  }
  .pp-more {
    position: absolute; right: -2px; bottom: -2px; min-width: 15px; height: 15px;
    border-radius: 8px; background: var(--pcol, var(--orange)); color: #fff;
    font-size: var(--fs-min); font-weight: 800; display: flex; align-items: center;
    justify-content: center; padding: 0 3px; box-shadow: 0 2px 5px rgba(0,0,0,.4);
  }
  .pp-folder-meta { flex: 1; min-width: 0; }
  .pp-folder-name {
    font-size: 12px; font-weight: 700; color: var(--pcol, var(--orange));
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .pp-folder-count { font-size: var(--fs-min); color: var(--text-mute); }
  .pp-folder-arrow {
    font-size: 14px; color: var(--text-mute); flex-shrink: 0;
    transition: transform .22s cubic-bezier(.34,1.56,.64,1);
  }
  .pp-folder.open .pp-folder-arrow { transform: rotate(180deg); }

  .pp-packs {
    display: grid; grid-template-rows: 0fr;
    transition: grid-template-rows .28s cubic-bezier(.22,1,.36,1);
  }
  .pp-folder.open .pp-packs { grid-template-rows: 1fr; }
  .pp-packs-inner {
    min-height: 0; overflow: hidden;
    display: flex; flex-direction: column; gap: 2px;
    padding: 0 4px 4px 12px;
    border-left: 2px solid color-mix(in srgb, var(--pcol, var(--orange)) 35%, transparent);
    margin-left: 14px;
  }
  @media (prefers-reduced-motion: reduce) {
    .pp-packs { transition: none; }
  }

  .pp-variants {
    display: flex; flex-direction: column; gap: 2px; margin-left: 20px; padding-left: 6px;
    border-left: 2px solid color-mix(in srgb, var(--pcol, var(--orange)) 35%, transparent);
  }
  .pp-var-toggle {
    display: inline-flex; align-items: center; gap: 2px; flex-shrink: 0; cursor: pointer;
    padding: 3px 5px; border: 1px solid var(--border); border-radius: var(--r-md);
    background: none; color: var(--text-mute); font: 700 var(--fs-min)/1 var(--font-ui);
  }
  .pp-var-toggle:hover { color: var(--text); border-color: var(--border-hi); }
  .pp-var-toggle i { font-size: 13px; transition: transform .2s; }
  .pp-var-toggle.open i { transform: rotate(180deg); }
  .pp-row {
    display: flex; align-items: center; gap: 9px;
    padding: 6px 8px; border-radius: var(--r-md);
    cursor: pointer; user-select: none;
    transition: background .15s, box-shadow .15s;
  }
  .pp-row:hover { background: var(--hover); }
  .pp-row.sel {
    background: color-mix(in srgb, var(--pcol, var(--orange)) 12%, var(--hover));
    box-shadow: inset 2px 0 0 0 var(--pcol, var(--orange));
  }
  .pp-ic {
    width: 28px; height: 28px; min-width: 28px; border-radius: 7px;
    display: flex; align-items: center; justify-content: center;
    background: var(--bg-input); overflow: hidden;
  }
  .pp-ic img {
    width: 100%; height: 100%;
    max-width: 100%; max-height: 100%;
    object-fit: cover; display: block;
  }
  .pp-ic:not(.has-icon) { color: var(--pcol, var(--orange)); }
  .pp-ic i { font-size: 14px; }
  .pp-info { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .pp-name {
    font-size: 12.5px; font-weight: 700; color: var(--text);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .pp-sub { font-size: var(--fs-min); color: var(--text-mute); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pp-actions { display: flex; align-items: center; gap: 4px; flex-shrink: 0; }
  .pp-check { color: var(--pcol, var(--orange)); font-size: 15px; flex-shrink: 0; }
  .pp-row.off { cursor: not-allowed; opacity: .55; }
  .pp-row.off:hover { background: transparent; }
  .pp-note { display: inline-flex; align-items: center; gap: 4px; font-size: var(--fs-min); color: var(--text-dim); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pp-note.bad { color: var(--red); }
  .pp-note.warn { color: var(--orange); }
</style>
