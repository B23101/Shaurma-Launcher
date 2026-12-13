<script lang="ts">
  // One pack in an install-target list: icon, name, loader · version, optional warning and an action on the right.
  import type { Snippet } from 'svelte'
  import { packAsset } from '../packs/packAssets.svelte'

  let {
    pack,
    dimmed = false,
    warn = '',
    accent = 'var(--orange)',
    highlight = false,
    onclick = null,
    actions,
  } = $props<{
    pack: { name: string; iconUrl?: string; icon?: string; color?: string; loader?: string; mcVersion?: string }
    dimmed?: boolean
    warn?: string
    accent?: string
    highlight?: boolean
    onclick?: (() => void) | null
    actions?: Snippet
  }>()

  const icon = $derived(packAsset(pack.iconUrl))
  const meta = $derived([pack.loader, pack.mcVersion].filter(Boolean).join(' · '))

  function onKey(e: KeyboardEvent) {
    if (onclick && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onclick() }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="ptr" class:dimmed class:highlight class:clickable={!!onclick} style="--pcol:{pack.color || accent}"
     role={onclick ? 'button' : undefined} tabindex={onclick ? 0 : undefined}
     onclick={() => onclick?.()} onkeydown={onKey}>
  <span class="ptr-ic" class:has-icon={!!icon}>
    {#if icon}<img src={icon} alt="" loading="lazy" />{:else}<i class="ti {pack.icon || 'ti-puzzle'}"></i>{/if}
  </span>
  <div class="ptr-txt">
    <div class="ptr-name">{pack.name}</div>
    {#if meta}<div class="ptr-meta">{meta}</div>{/if}
    {#if warn}<div class="ptr-warn"><i class="ti ti-alert-triangle"></i> <span>{warn}</span></div>{/if}
  </div>
  {#if actions}<div class="ptr-act">{@render actions()}</div>{/if}
</div>

<style>
  .ptr {
    display: flex; align-items: center; gap: 11px;
    padding: 9px 10px 9px 12px;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: 12px;
    transition: border-color .15s ease, background-color .15s ease;
  }
  .ptr:hover, .ptr:focus-visible {
    border-color: color-mix(in srgb, var(--pcol) 50%, var(--border));
    background: color-mix(in srgb, var(--pcol) 6%, var(--bg-input));
    outline: none;
  }
  .ptr.clickable { cursor: pointer; }
  .ptr.highlight {
    background: color-mix(in srgb, var(--pcol) 8%, var(--bg-input));
    border-color: color-mix(in srgb, var(--pcol) 35%, var(--border));
  }
  .ptr.dimmed .ptr-ic, .ptr.dimmed .ptr-txt { opacity: .6; }
  .ptr-ic {
    width: 34px; height: 34px; flex-shrink: 0; border-radius: 9px; overflow: hidden;
    display: flex; align-items: center; justify-content: center;
    background: color-mix(in srgb, var(--pcol) 18%, var(--bg-input));
    color: var(--pcol); font-size: 15px;
  }
  .ptr-ic.has-icon { background: transparent; }
  .ptr-ic img { width: 100%; height: 100%; object-fit: cover; }
  .ptr-txt { flex: 1; min-width: 0; }
  .ptr-name { font: 700 13px/1.25 var(--font-ui); color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ptr-meta { margin-top: 3px; font: 500 11px/1.2 var(--font-mono); color: var(--text-mute); }
  .ptr-warn { display: flex; align-items: center; gap: 5px; margin-top: 4px; font-size: var(--fs-min); color: var(--orange); min-width: 0; }
  .ptr-warn span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ptr-act { display: flex; align-items: center; gap: 6px; flex-shrink: 0; }
</style>
