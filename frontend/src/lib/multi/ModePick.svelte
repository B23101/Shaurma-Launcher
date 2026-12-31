<script lang="ts">
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import type { InheritMode } from '../types'

  // Три стани файлу чи теки: не брати, один раз, постійно.
  let { value, label, wide = false, onchange }: { value: InheritMode | null; label: string; wide?: boolean; onchange: (m: InheritMode) => void } = $props()
  const modes: InheritMode[] = ['off', 'once', 'sync']
</script>

<span class="mp" class:wide role="group" aria-label={label}>
  {#each modes as m (m)}
    <button type="button" class={m} class:on={value === m} aria-pressed={value === m} use:launcherTip={t(`multi.pickHint.${m}`)}
            onclick={(e) => { e.stopPropagation(); if (value !== m) onchange(m) }}>{t(wide ? `multi.mode.${m}` : `multi.pick.${m}`)}</button>
  {/each}
</span>

<style>
  .mp { flex: none; display: inline-flex; padding: 2px; gap: 1px; border-radius: 9px; background: var(--bg-panel); border: 1px solid var(--border); }
  .mp button { height: 22px; padding: 0 9px; border: 0; border-radius: 7px; background: none; color: var(--text-mute); font: 600 11.5px var(--font-ui); cursor: pointer; }
  .wide button { height: 28px; padding: 0 12px; font-size: 12.5px; }
  .mp button:hover { color: var(--text); }
  .mp button:focus-visible { outline: 2px solid var(--orange); outline-offset: 1px; }
  .mp .off.on { color: var(--text); }
  .mp .on { background: var(--hover-strong); color: var(--text); }
  .mp .once.on { background: rgba(59, 130, 246, .2); color: var(--blue); }
  .mp .sync.on { background: rgba(16, 185, 129, .2); color: var(--green); }
</style>
