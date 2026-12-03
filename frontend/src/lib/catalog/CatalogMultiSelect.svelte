<script lang="ts">
  import { t } from '../i18n.svelte'

  let { label, options, values, onchange, searchable = false, max }: {
    label: string
    options: { value: string; label: string }[]
    values: string[]
    onchange: (values: string[]) => void
    searchable?: boolean
    max?: number
  } = $props()

  let query = $state('')
  const filtered = $derived(options.filter(option => option.label.toLowerCase().includes(query.trim().toLowerCase())))

  function toggle(value: string) {
    if (values.includes(value)) onchange(values.filter(item => item !== value))
    else if (!max || values.length < max) onchange([...values, value])
  }
</script>

<details class="catalog-select">
  <summary>
    <span>{label}</span>
    {#if values.length}<span class="catalog-count">{values.length}</span>{/if}
    <i class="ti ti-chevron-down" aria-hidden="true"></i>
  </summary>
  <div class="catalog-options">
    {#if searchable}
      <input type="search" class="input" bind:value={query} placeholder={t('search')} aria-label={label} />
    {/if}
    {#if values.length}
      <button class="btn btn-ghost btn-sm" type="button" onclick={() => onchange([])}>{t('browser.reset')}</button>
    {/if}
    <div class="catalog-scroll">
      {#each filtered as option (option.value)}
        {@const checked = values.includes(option.value)}
        {@const blocked = !checked && max !== undefined && values.length >= max}
        <label class="catalog-opt" class:on={checked} class:blocked>
          <input type="checkbox" {checked} disabled={blocked} onchange={() => toggle(option.value)} />
          <span class="catalog-opt-lbl">{option.label}</span>
          <i class="ti ti-check catalog-opt-check" aria-hidden="true"></i>
        </label>
      {:else}
        <span class="catalog-empty">{t('browser.noResults')}</span>
      {/each}
    </div>
  </div>
</details>

<style>
  .catalog-select { min-width: 0; color: var(--text); }
  summary { display: flex; align-items: center; gap: 8px; padding: 7px 10px; min-height: 36px; cursor: pointer; list-style: none; background: var(--bg-input); border: 1px solid var(--border); border-radius: 9px; font-size: 13px; }
  summary::-webkit-details-marker { display: none; }
  summary > span:first-child { flex: 1; }
  summary > i { color: var(--text-dim); }
  details[open] summary > i { transform: rotate(180deg); }
  .catalog-count { border-radius: 999px; padding: 1px 6px; color: var(--orange); background: color-mix(in srgb, var(--orange) 14%, transparent); }
  .catalog-options { display: grid; gap: 5px; padding: 5px 0; }
  .catalog-options > input { min-width: 0; width: 100%; }
  .catalog-scroll { display: flex; flex-direction: column; gap: 4px; max-height: 210px; overflow: auto; scrollbar-gutter: stable; }
  .catalog-opt {
    position: relative; display: flex; align-items: center; gap: 8px; flex-shrink: 0;
    padding: 8px; border-radius: 12px; cursor: pointer; color: var(--text-mute);
    font: 600 13px/1.25 var(--font-ui);
    transition: background-color .15s ease, color .15s ease, transform .1s ease, filter .15s ease;
  }
  .catalog-opt:hover, .catalog-opt:focus-within { background: var(--hover-strong); color: var(--text); }
  .catalog-opt:active { transform: scale(.98); }
  .catalog-opt input { position: absolute; opacity: 0; width: 1px; height: 1px; pointer-events: none; }
  .catalog-opt-lbl { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .catalog-opt-check { margin-left: auto; font-size: 16px; flex-shrink: 0; transition: opacity .15s ease, color .15s ease; }
  .catalog-opt.on { color: var(--text); background: color-mix(in srgb, var(--green) 18%, transparent); }
  .catalog-opt.on:hover { filter: brightness(1.25); }
  .catalog-opt.on .catalog-opt-check { color: var(--green); }
  .catalog-opt.blocked { opacity: .45; cursor: not-allowed; }
  @media (hover: hover) {
    .catalog-opt { padding-block: 4px; }
    .catalog-opt:not(.on) .catalog-opt-check { opacity: 0; }
    .catalog-opt:not(.on):not(.blocked):hover .catalog-opt-check,
    .catalog-opt:not(.on):not(.blocked):focus-within .catalog-opt-check { opacity: 1; color: var(--green); }
  }
  .catalog-empty { display: block; padding: 8px; color: var(--text-mute); font-size: 12px; }
</style>
