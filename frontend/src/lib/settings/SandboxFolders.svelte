<script lang="ts">
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'

  // value — теки по одній у рядку: так їх зберігає конфіг.
  let { value = '', onchange }: { value?: string; onchange: (v: string) => void } = $props()

  const dirs = $derived([...new Set(value.split('\n').map((d) => d.trim()).filter(Boolean))])
  const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()

  /** Вибір теки у вікні системи; at — замінити наявну, без нього — додати нову. */
  async function pick(at = -1) {
    try {
      const dir = await App.PickSandboxFolder()
      if (!dir || dirs.some((d) => same(d, dir))) return
      onchange((at < 0 ? [...dirs, dir] : dirs.map((d, i) => (i === at ? dir : d))).join('\n'))
    } catch (e) { toast(String((e as Error)?.message ?? e), 'error', 6000) }
  }
</script>

<div class="st-row sub stack" data-setting-key="sandboxFolders">
  <div class="st-row-text">
    <div class="st-row-name">{t('st.k.sandboxFolders')}</div>
    <div class="st-row-hint">{t('st.k.sandboxFolders.d')}</div>
  </div>
  <div class="st-row-ctl">
    <div class="sf-list">
      {#each dirs as dir, i (dir)}
        <div class="sf-row">
          <span class="sf-num">{String(i + 1).padStart(2, '0')}</span>
          <button type="button" class="sf-path" onclick={() => pick(i)} use:launcherTip={t('sf.change')}><i class="ti ti-folder"></i><span>{dir}</span></button>
          <button type="button" class="st-iconbtn danger" aria-label={t('unk.remove')} use:launcherTip={t('unk.remove')}
                  onclick={() => onchange(dirs.filter((d) => d !== dir).join('\n'))}><i class="ti ti-trash"></i></button>
        </div>
      {/each}
      <button type="button" class="btn btn-ghost sf-add" onclick={() => pick()}><i class="ti ti-plus"></i> {t('unk.addFolder')}</button>
    </div>
  </div>
</div>

<style>
  .sf-list { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
  .sf-row { display: flex; align-items: center; gap: 8px; }
  .sf-num { min-width: 20px; text-align: right; font: 11px var(--font-mono); color: var(--text-dim); user-select: none; }
  .sf-path { flex: 1; min-width: 0; display: flex; align-items: center; gap: 9px; min-height: 36px; padding: 7px 12px; border: 1px solid var(--border);
    border-radius: 10px; background: var(--hover); color: var(--text); font: 12px var(--font-mono); text-align: left; cursor: pointer; }
  .sf-path:hover { border-color: var(--orange); }
  .sf-path span { min-width: 0; overflow-wrap: anywhere; }
  .sf-path i { color: var(--orange); font-size: 15px; }
  .sf-add { width: 100%; justify-content: center; }
</style>
