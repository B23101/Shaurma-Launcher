<script lang="ts">
  import UiModal from '../ui/UiModal.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { formatBytes } from '../ui/format'
  import { tip as launcherTip } from '../friends/tooltip'
  import { unknownFiles, answerUnknown, type UnknownAnswer } from './unknownFiles.svelte'

  const ask = $derived(unknownFiles.ask)
  let dontAsk = $state(false)
  let trusted = $state<Record<string, boolean>>({})
  let busy = $state(false)
  $effect(() => { if (ask) { dontAsk = false; trusted = {} } })

  async function answer(a: UnknownAnswer) {
    if (busy || !ask) return
    const picked = ask.files.filter((f) => trusted[f.sha1])
    if (a !== 'cancel' && picked.length) {
      busy = true
      try { await App.TrustMods(picked) } catch (e) { toast(String(e), 'error') } finally { busy = false }
    }
    answerUnknown(a, a !== 'cancel' && dontAsk)
  }
</script>

{#if ask}
  <UiModal open title={t('unk.title')} icon="ti-shield-question" color="var(--yellow)" zIndex="2000000" onclose={() => answer('cancel')}>
    <p class="uk-text">{ask.mode === 'shared' ? t('unk.textShared', { name: ask.from ?? '' }) : t('unk.text')}</p>
    <ul class="uk-list">
      {#each ask.files as f (f.sha1 + f.name)}
        <li>
          <i class="ti ti-file-unknown" aria-hidden="true"></i>
          <span class="uk-name" use:launcherTip={f.name}>{f.name}</span>
          <span class="uk-size">{f.size > 0 ? formatBytes(f.size) : ''}</span>
          {#if f.sha1}
            <button type="button" class="uk-trust" class:on={trusted[f.sha1]} aria-pressed={!!trusted[f.sha1]}
                    onclick={() => (trusted[f.sha1] = !trusted[f.sha1])}>
              <i class="ti {trusted[f.sha1] ? 'ti-shield-check' : 'ti-shield'}"></i> {t('unk.trust')}
            </button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if !ask.complete}<p class="uk-note"><i class="ti ti-wifi-off"></i> {t('unk.offline')}</p>{/if}
    <label class="uk-dont"><input type="checkbox" bind:checked={dontAsk} /> {t('unk.dontAsk')}</label>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => answer('cancel')} disabled={busy}>{ask.mode === 'shared' ? t('unk.later') : t('cancel')}</button>
      {#if ask.mode !== 'mods'}
        <button class="btn btn-ghost" onclick={() => answer('sandbox')} disabled={busy}><i class="ti ti-shield-lock"></i> {ask.mode === 'shared' ? t('unk.sandboxOn') : t('unk.sandbox')}</button>
      {/if}
      <button class="btn btn-primary" onclick={() => answer('continue')} disabled={busy}>{ask.mode === 'shared' ? t('unk.keep') : ask.mode === 'mods' ? t('unk.add') : t('unk.install')}</button>
    {/snippet}
  </UiModal>
{/if}

<style>
  .uk-text { margin: 0 0 12px; font-size: 13.5px; line-height: 1.55; color: var(--text); }
  .uk-list { list-style: none; margin: 0; padding: 0; max-height: 240px; overflow: auto; border: 1px solid var(--border); border-radius: 12px; }
  .uk-list li { display: flex; align-items: center; gap: 10px; padding: 9px 12px; font-size: 13px; }
  .uk-list li + li { border-top: 1px solid var(--border); }
  .uk-list li > i { color: var(--yellow); font-size: 17px; }
  .uk-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .uk-size { color: var(--text-mute); font-size: 12px; font-variant-numeric: tabular-nums; }
  .uk-trust { display: inline-flex; align-items: center; gap: 5px; padding: 4px 9px; border-radius: 8px; border: 1px solid var(--border);
    background: none; color: var(--text-mute); font: 600 12px var(--font-ui); cursor: pointer; }
  .uk-trust:hover { background: var(--hover); color: var(--text); }
  .uk-trust.on { color: var(--green); border-color: var(--green); }
  .uk-note { margin: 10px 0 0; font-size: 12.5px; color: var(--text-mute); }
  .uk-dont { display: inline-flex; align-items: center; gap: 8px; margin-top: 14px; font-size: 13px; cursor: pointer; }
  .uk-dont input { accent-color: var(--orange); width: 16px; height: 16px; }
</style>
