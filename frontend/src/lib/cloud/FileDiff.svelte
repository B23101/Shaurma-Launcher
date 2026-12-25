<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import type { CloudFileDiffView, CloudKind } from '../types'

  // Що змінилось усередині текстового файлу. before і after — версії, "local" або порожньо, якщо файлу немає.
  let { account, cloudId, kind, id, path, before, after }: {
    account: string; cloudId: string; kind: CloudKind; id: string; path: string; before: string; after: string
  } = $props()

  let view = $state.raw<CloudFileDiffView | null>(null)
  let failed = $state('')
  $effect(() => {
    let stale = false
    view = null; failed = ''
    App.CloudFileDiff({ account, cloudId, kind, id, path, old: before, new: after })
      .then((v) => { if (!stale) view = v })
      .catch((e) => { if (!stale) failed = String(e?.message ?? e) })
    return () => { stale = true }
  })
</script>

<div class="fd">
  {#if failed}<p>{failed}</p>
  {:else if !view}<SkeletonRows count={5} height={24} gap={4} icon={0} />
  {:else if view.binary}<p>{t('cloud.diff.binary')}</p>
  {:else if !view.lines.length}<p>{t('cloud.noChanges')}</p>
  {:else}
    {#each view.lines as l, n (n)}
      {#if l.op === '@'}<div class="skip">{t('cloud.diff.skip', { n: l.skip ?? 0 })}</div>
      {:else}<div class="line" class:add={l.op === '+'} class:del={l.op === '-'}><b>{l.op}</b><span>{l.text}</span></div>{/if}
    {/each}
  {/if}
</div>

<style>
  .fd { max-height: 380px; overflow: auto; border-top: 1px solid var(--border); background: var(--bg-input); font: 12px/1.55 var(--font-mono); }
  p { margin: 0; padding: 12px 14px; font-family: var(--font-ui); color: var(--text-mute); }
  .line { display: flex; width: max-content; min-width: 100%; }
  .line b { width: 26px; flex: none; text-align: center; font-weight: 600; color: var(--text-dim); }
  .line span { padding-right: 14px; white-space: pre; }
  .add { background: color-mix(in srgb, var(--green) 15%, transparent); }
  .del { background: color-mix(in srgb, var(--red) 15%, transparent); }
  .add b { color: var(--green); }
  .del b { color: var(--red); }
  .skip { padding: 2px 14px; font-family: var(--font-ui); font-size: 11.5px; color: var(--text-dim); background: var(--hover); }
</style>
