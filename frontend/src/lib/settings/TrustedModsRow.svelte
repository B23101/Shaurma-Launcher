<script lang="ts">
  import { onMount } from 'svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import type { ModTrustView } from '../types'

  let view = $state<ModTrustView>({ folders: [], files: [] })
  const run = async (f: () => Promise<ModTrustView | void>) => {
    try { view = (await f()) || (await App.GetModTrust()) } catch (e) { toast(String(e), 'error') }
  }
  onMount(() => void run(() => App.GetModTrust()))
</script>

<div class="st-row" data-setting-key="x:trustedMods">
  <div class="st-row-text">
    <div class="st-row-name">{t('st.x.trustedMods')}</div>
    <div class="st-row-hint">{t('st.x.trustedMods.d')}</div>
  </div>
  <div class="st-row-ctl">
    <button class="btn btn-ghost btn-sm" onclick={() => run(() => App.AddTrustedFolder())}><i class="ti ti-folder-plus"></i> {t('unk.addFolder')}</button>
  </div>
</div>
{#each view.folders as dir (dir)}
  <div class="st-row sub">
    <div class="st-row-text"><div class="st-row-hint tm-path">{dir}</div></div>
    <div class="st-row-ctl"><button class="st-iconbtn danger" aria-label={t('unk.remove')} use:launcherTip={t('unk.remove')} onclick={() => run(() => App.RemoveTrustedFolder(dir))}><i class="ti ti-x"></i></button></div>
  </div>
{/each}
{#if view.files.length}
  <details class="tm-files">
    <summary>{t('unk.trustedFiles', { n: view.files.length })}</summary>
    {#each view.files as f (f.sha1)}
      <div class="st-row sub">
        <div class="st-row-text"><div class="st-row-hint">{f.name}</div></div>
        <div class="st-row-ctl"><button class="st-iconbtn danger" aria-label={t('unk.remove')} use:launcherTip={t('unk.remove')} onclick={() => run(() => App.UntrustMod(f.sha1))}><i class="ti ti-x"></i></button></div>
      </div>
    {/each}
  </details>
{/if}

<style>
  .tm-path { font-family: var(--font-mono); overflow-wrap: anywhere; }
  .tm-files summary { padding: 10px 18px; font-size: 13px; color: var(--text-mute); cursor: pointer; }
</style>
