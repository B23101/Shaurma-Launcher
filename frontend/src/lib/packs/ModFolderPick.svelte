<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'
  import SearchField from '../ui/SearchField.svelte'
  import { formatBytes } from '../ui/format'
  import { t } from '../i18n.svelte'
  import type { ModFolderFile } from '../types'

  // Вміст теки-джерела: гравець позначає, що саме копіюється.
  let { files, chosen = $bindable() }: { files: ModFolderFile[]; chosen: Set<string> } = $props()

  let query = $state('')
  const can = (f: ModFolderFile) => !f.older && (f.status === 'mod' || f.status === 'unknown')
  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return q ? files.filter((f) => f.name.toLowerCase().includes(q) || f.fileName.toLowerCase().includes(q)) : files
  })

  function toggle(f: ModFolderFile) {
    if (!can(f)) return
    const next = new Set(chosen)
    if (!next.delete(f.key)) next.add(f.key)
    chosen = next
  }
  function all(on: boolean) {
    const next = new Set(chosen)
    for (const f of shown) if (can(f)) { if (on) next.add(f.key); else next.delete(f.key) }
    chosen = next
  }
  function note(f: ModFolderFile): string {
    if (f.older) return t('modsrc.st.older')
    if (f.status !== 'mod') return t(`modsrc.st.${f.status}`)
    return f.wrongLoader ? t('modsrc.st.loader', { loader: f.loaders.join(', ') }) : ''
  }
</script>

{#if files.length === 0}
  <p class="fp-empty">{t('modsrc.noJars')}</p>
{:else}
  <div class="fp-bar">
    <div class="fp-find"><SearchField bind:value={query} placeholder={t('modsrc.find')} /></div>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => all(true)}>{t('modsrc.all')}</button>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => all(false)}>{t('modsrc.none')}</button>
  </div>
  <div class="fp-list">
    {#each shown as f (f.fileName)}
      {@const on = can(f) && chosen.has(f.key)}
      <button type="button" class="fp-row" class:on role="checkbox" aria-checked={on} disabled={!can(f)} onclick={() => toggle(f)}>
        <span class="fp-box"><i class="ti ti-check"></i></span>
        <span class="fp-ic">{#if f.icon}<img src={f.icon} alt="" />{:else}<i class="ti {f.status === 'broken' ? 'ti-file-broken' : f.status === 'sources' ? 'ti-file-code' : 'ti-puzzle'}"></i>{/if}</span>
        <span class="fp-tx"><b>{f.name}</b><em use:launcherTip={f.fileName}>{f.version ? f.version + ' · ' : ''}{f.fileName}</em></span>
        {#if note(f)}<span class="fp-note" class:bad={f.status === 'broken'}>{note(f)}</span>{/if}
        <small>{formatBytes(f.size)}</small>
      </button>
    {/each}
  </div>
{/if}

<style>
  .fp-empty { margin: 0; padding: 40px 8px; text-align: center; color: var(--text-mute); }
  .fp-bar { display: flex; align-items: center; gap: 8px; }
  .fp-find { flex: 1; min-width: 0; }
  .fp-list { display: flex; flex-direction: column; gap: 2px; height: min(380px, 46vh); overflow-y: auto; overscroll-behavior: contain; padding-right: 4px; }
  .fp-row { display: flex; align-items: center; gap: 12px; flex: none; width: 100%; min-height: 52px; padding: 6px 10px; border: 0; border-radius: 10px; background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .fp-row:hover:not(:disabled) { background: var(--hover); }
  .fp-row:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; }
  .fp-row:disabled { cursor: default; opacity: .5; }
  .fp-box { flex: none; width: 20px; height: 20px; display: grid; place-items: center; border-radius: 6px; border: 1.5px solid var(--border-hi); font-size: 13px; color: transparent; }
  .on .fp-box { background: var(--orange); border-color: var(--orange); color: #1a1000; }
  .fp-row:disabled .fp-box { visibility: hidden; }
  .fp-ic { flex: none; width: 36px; height: 36px; display: grid; place-items: center; overflow: hidden; border-radius: 9px; background: var(--bg-input); color: var(--violet); font-size: 18px; }
  .fp-ic img { width: 100%; height: 100%; object-fit: cover; }
  .fp-tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .fp-tx b, .fp-tx em { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .fp-tx b { font-size: 13.5px; font-weight: 650; }
  .fp-tx em { font: 500 11px var(--font-mono); color: var(--text-mute); }
  .fp-note { flex: none; padding: 2px 8px; border-radius: 6px; font-size: 11px; font-weight: 600; color: var(--yellow); background: color-mix(in srgb, var(--yellow) 14%, transparent); }
  .fp-note.bad { color: var(--red); background: color-mix(in srgb, var(--red) 14%, transparent); }
  .fp-row small { flex: none; width: 62px; text-align: right; font: 500 11px var(--font-mono); color: var(--text-dim); }
</style>
