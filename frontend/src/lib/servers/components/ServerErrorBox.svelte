<script lang="ts">
  // Помилка сервера: перший рядок — коротко, решта прокручується; кнопка копіює весь текст.
  import { App } from '../../wails'
  import { t } from '../../i18n.svelte'
  import { tip } from '../../friends/tooltip'

  let { text, maxLines = 4 }: { text: string; maxLines?: number } = $props()
  let copied = $state(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  async function copy(e: MouseEvent) {
    e.stopPropagation()
    try { await App.CopyToClipboard(text) } catch { try { await navigator.clipboard.writeText(text) } catch { return } }
    copied = true
    clearTimeout(timer)
    timer = setTimeout(() => (copied = false), 1500)
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="seb" onclick={(e) => e.stopPropagation()}>
  <i class="ti ti-alert-triangle seb-ic"></i>
  <div class="seb-t" style="--lines:{maxLines}">{text}</div>
  <button type="button" class="seb-copy" class:ok={copied} onclick={copy}
          use:tip={copied ? t('srvErr.copied') : t('srvErr.copy')} aria-label={t('srvErr.copy')}>
    <i class="ti {copied ? 'ti-check' : 'ti-copy'}"></i>
  </button>
</div>

<style>
  .seb { display: flex; align-items: flex-start; gap: 8px; padding: 8px 6px 8px 11px; border-radius: 10px;
    background: rgba(239, 68, 68, .1); border: 1px solid rgba(239, 68, 68, .3); min-width: 0; }
  .seb-ic { margin-top: 2px; font-size: 14px; color: #ef4444; flex-shrink: 0; }
  .seb-t { flex: 1; min-width: 0; max-height: calc(var(--lines) * 1.45em); overflow-y: auto; padding-right: 4px;
    font: 500 11.5px/1.45 var(--font-ui); color: #ff9a9a; white-space: pre-wrap; word-break: break-word;
    scrollbar-width: thin; scrollbar-color: rgba(239, 68, 68, .45) transparent; user-select: text; cursor: text; }
  .seb-copy { flex-shrink: 0; width: 24px; height: 24px; display: grid; place-items: center; border-radius: 7px; cursor: pointer;
    background: transparent; border: 1px solid rgba(239, 68, 68, .3); color: #ff9a9a; }
  .seb-copy:hover { background: rgba(239, 68, 68, .15); color: #fff; }
  .seb-copy.ok { color: #22c55e; border-color: rgba(34, 197, 94, .4); }
  .seb-copy i { font-size: 13px; }
</style>
