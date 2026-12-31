<script lang="ts">
  import { t } from '../i18n.svelte'
  import { formatBytesOrEmpty } from '../ui/format'
  import { tip as launcherTip } from '../friends/tooltip'
  import ModePick from './ModePick.svelte'
  import ModeTree from './ModeTree.svelte'
  import { modIcon } from '../packs/modIcon'
  import type { ModeNode } from './variantFiles'
  import type { InheritMode } from '../types'

  let { nodes, packId = '', isOpen, onmode, onopen, onagain }: {
    nodes: ModeNode[]
    /** Збірка, з якої беруться іконки модів. */
    packId?: string
    isOpen: (path: string) => boolean
    onmode: (node: ModeNode, mode: InheritMode) => void
    onopen: (path: string) => void
    /** Скопіювати ще раз: лише для того, що вже взято один раз. */
    onagain?: (node: ModeNode) => void
  } = $props()

  // Тека з тисячами файлів показується порціями, інакше вікно зависає.
  const STEP = 200
  let shown = $state(STEP)
</script>

{#each nodes.slice(0, shown) as n (n.path)}
  <div class="mt-row" class:off={n.mode === 'off'}>
    {#if n.dir}
      <button type="button" class="mt-name dir" aria-expanded={isOpen(n.path)} onclick={() => onopen(n.path)}>
        <i class="ti ti-chevron-right" class:open={isOpen(n.path)}></i><i class="ti {isOpen(n.path) ? 'ti-folder-open' : 'ti-folder'}"></i>
        <span use:launcherTip={n.path}>{n.name}</span>
      </button>
    {:else if n.mod}
      <span class="mt-name mod">
        <span class="mt-ic"><i class="ti ti-puzzle"></i>{#if n.mod.icon && packId}<img use:modIcon={{ packId, fileName: n.name, rev: n.size }} alt="" />{/if}</span>
        <span class="mt-tx" use:launcherTip={n.path}><b>{n.mod.title}</b><em>{n.mod.version ? n.mod.version + ' · ' : ''}{n.name}</em></span>
      </span>
    {:else}
      <span class="mt-name"><i class="ti ti-file"></i><span use:launcherTip={n.path}>{n.name}</span></span>
    {/if}
    <small>{formatBytesOrEmpty(n.size)}</small>
    {#if onagain && n.mode === 'once'}
      <button type="button" class="mt-again" aria-label={t('multi.again')} use:launcherTip={t('multi.again')} onclick={() => onagain(n)}><i class="ti ti-refresh"></i></button>
    {/if}
    <ModePick value={n.mode} label={n.name} onchange={(m) => onmode(n, m)} />
  </div>
  {#if n.dir && isOpen(n.path)}
    <div class="mt-in"><ModeTree nodes={n.children} {packId} {isOpen} {onmode} {onopen} {onagain} /></div>
  {/if}
{/each}
{#if nodes.length > shown}
  <button type="button" class="btn btn-ghost btn-sm" onclick={() => (shown += STEP)}>{t('multi.showMore', { n: nodes.length - shown })}</button>
{/if}

<style>
  .mt-row { display: flex; align-items: center; gap: 9px; min-height: 32px; padding: 0 4px 0 6px; border-radius: 9px; font-size: 12.5px; }
  .mt-row:hover { background: var(--hover); }
  .mt-row.off .mt-name { color: var(--text-mute); }
  .mt-name { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; padding: 0; border: 0; background: none; color: var(--text); font: inherit; text-align: left; }
  .mt-name span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mt-name > i { flex: none; font-size: 15px; color: var(--text-dim); }
  .mt-row:has(.mod) { min-height: 44px; }
  .mt-ic { position: relative; flex: none; width: 32px; height: 32px; display: grid; place-items: center; overflow: hidden; border-radius: 8px; background: var(--bg-input); color: var(--violet); font-size: 16px; }
  .mt-ic img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; background: var(--bg-input); }
  .mt-tx { display: flex; flex-direction: column; gap: 1px; }
  .mt-tx b { font-weight: 650; overflow: hidden; text-overflow: ellipsis; }
  .mt-tx em { font: 500 11px var(--font-mono); color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; }
  .mt-row.off .mt-ic { opacity: .45; }
  .dir { align-self: stretch; cursor: pointer; font-weight: 650; }
  .dir > i:nth-child(2) { color: var(--orange); }
  .dir .ti-chevron-right { font-size: 12px; transition: transform .15s; }
  .dir .open { transform: rotate(90deg); }
  .mt-row small { flex: none; font: 500 11px var(--font-mono); color: var(--text-dim); }
  .mt-again { flex: none; width: 24px; height: 24px; display: grid; place-items: center; border: 0; border-radius: 7px; background: none; color: var(--blue); cursor: pointer; }
  .mt-again:hover { background: var(--hover-strong); }
  .mt-in { margin-left: 13px; padding-left: 9px; border-left: 1px solid var(--border); }
</style>
