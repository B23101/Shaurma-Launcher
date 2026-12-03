<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  import { t } from '../i18n.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { highlightCode } from '../ui/highlight'
  import type { ModListExportOptions } from '../types'

  let { packId = '', open, onClose, selectedFileNames = [] as string[] } = $props<{
    packId?: string
    open: boolean
    onClose: () => void
    selectedFileNames?: string[]
  }>()

  let scope = $state<'all' | 'selected'>('all')
  let format = $state<'html' | 'markdown' | 'plain' | 'json' | 'csv'>('markdown')
  let authors = $state(true)
  let url = $state(true)
  let version = $state(true)
  let fileName = $state(false)
  let onlyEnabled = $state(true)
  let result = $state('')
  let busy = $state(false)
  let error = $state('')

  const opts = $derived<ModListExportOptions>({
    format, authors, url, version, fileName, onlyEnabled,
    fileNames: scope === 'selected' && selectedFileNames.length > 0 ? selectedFileNames : undefined,
  })

  const formatLabel = $derived.by(() => {
    switch (format) {
      case 'html': return t('mods.export.formatHtml')
      case 'markdown': return t('mods.export.formatMarkdown')
      case 'json': return t('mods.export.formatJson')
      case 'csv': return t('mods.export.formatCsv')
      default: return t('mods.export.formatPlain')
    }
  })

  const previewVirtualName = $derived.by(() => {
    switch (format) {
      case 'html': return 'preview.html'
      case 'markdown': return 'preview.md'
      case 'json': return 'preview.json'
      case 'csv': return 'preview.csv'
      default: return 'preview'
    }
  })
  const highlightedResult = $derived(highlightCode(previewVirtualName, result))

  const formatChoices: { value: typeof format; label: string }[] = [
    { value: 'markdown', label: t('mods.export.formatMarkdown') },
    { value: 'html', label: t('mods.export.formatHtml') },
    { value: 'plain', label: t('mods.export.formatPlain') },
    { value: 'json', label: t('mods.export.formatJson') },
    { value: 'csv', label: t('mods.export.formatCsv') },
  ]

  let lastOpen = false
  $effect(() => {
    if (open) {
      if (!lastOpen) {
        format = 'markdown'
        authors = true
        url = true
        version = true
        fileName = false
        onlyEnabled = true
        scope = selectedFileNames.length > 0 ? 'selected' : 'all'
        result = ''
        busy = false
        error = ''
        doExport()
      }
      lastOpen = true
    } else {
      lastOpen = false
    }
  })

  async function doExport() {
    busy = true; error = ''
    try {
      result = await App.ExportModList(packId, opts)
      if (!result.trim()) toast(t('mods.export.empty'), 'error')
    } catch (e: any) {
      error = String(e?.message ?? e)
    } finally { busy = false }
  }

  async function copyResult() {
    try {
      await navigator.clipboard.writeText(result)
      toast(t('mods.export.copied'), 'success')
    } catch { error = t('mods.export.copyFailed') }
  }
</script>

{#if open}
  <UiModal
    open={true}
    size="xl"
    title={t('mods.export.title')}
    icon="ti-list-details"
    color="var(--orange)"
    locked={busy}
    onclose={onClose}
  >
        <div class="mel-body">
          <div class="mel-cols">
            <div class="mel-settings">
              {#if selectedFileNames.length > 0}
                <div class="mel-section-label">{t('mods.export.scope')}</div>
                <div class="mel-previews">
                  <button
                    class="mel-format-pill {scope === 'all' ? 'sel' : ''}"
                    onclick={() => { scope = 'all'; doExport() }}
                  ><i class="ti ti-list"></i> {t('mods.export.scopeAll')}</button>
                  <button
                    class="mel-format-pill {scope === 'selected' ? 'sel' : ''}"
                    onclick={() => { scope = 'selected'; doExport() }}
                  ><i class="ti ti-square-check"></i> {t('mods.export.selectedOnly', { n: selectedFileNames.length })}</button>
                </div>
              {/if}

              <div class="mel-section-label">{t('mods.export.format')}</div>
              <div class="mel-previews">
                {#each formatChoices as fc (fc.value)}
                  <button
                    class="mel-format-pill {format === fc.value ? 'sel' : ''}"
                    onclick={() => { format = fc.value; doExport() }}
                    use:launcherTip={fc.label}
                  >
                    <i class="ti {fc.value === 'html' ? 'ti-code' : fc.value === 'json' ? 'ti-braces' : fc.value === 'csv' ? 'ti-table' : fc.value === 'plain' ? 'ti-file-text' : 'ti-markdown'}"></i>
                    {fc.label}
                  </button>
                {/each}
              </div>

              <div class="mel-section-label">{t('mods.export.fields')}</div>
              <div class="mel-fields">
                <label class="mel-check"><input type="checkbox" checked={authors} onchange={(e: any) => { authors = e.target.checked; doExport() }} /> {t('mods.export.fieldAuthors')}</label>
                <label class="mel-check"><input type="checkbox" checked={url} onchange={(e: any) => { url = e.target.checked; doExport() }} /> {t('mods.export.fieldUrl')}</label>
                <label class="mel-check"><input type="checkbox" checked={version} onchange={(e: any) => { version = e.target.checked; doExport() }} /> {t('mods.export.fieldVersion')}</label>
                <label class="mel-check"><input type="checkbox" checked={fileName} onchange={(e: any) => { fileName = e.target.checked; doExport() }} /> {t('mods.export.fieldFileName')}</label>
                {#if !(scope === 'selected' && selectedFileNames.length > 0)}
                  <label class="mel-check"><input type="checkbox" checked={onlyEnabled} onchange={(e: any) => { onlyEnabled = e.target.checked; doExport() }} /> {t('mods.export.onlyEnabled')}</label>
                {/if}
              </div>

              <div class="mel-actions">
                <button class="btn btn-ghost btn-sm" onclick={doExport} disabled={busy}>
                  {#if busy}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-refresh"></i>{/if} {t('mods.export.refresh')}
                </button>
                <button class="btn btn-primary btn-sm" onclick={copyResult} disabled={busy || !result}>
                  <i class="ti ti-copy"></i> {t('mods.export.copy')}
                </button>
              </div>

              {#if error}<div class="mel-error">{error}</div>{/if}
            </div>

            <div class="mel-preview">
              <div class="mel-preview-head">
                <span>{formatLabel}</span><span class="mono">{result.split('\n').length} {t('mods.export.lines')}</span>
              </div>
              <pre class="mel-pre">{#if result}{@html highlightedResult}{:else}{busy ? t('mods.export.generating') : t('mods.export.previewHint')}{/if}</pre>
            </div>
          </div>
        </div>
  </UiModal>
{/if}

<style>
  .mel-body { display: flex; flex-direction: column; gap: 14px; overflow: hidden; height: 460px; }

  .mel-cols { display: grid; grid-template-columns: 260px 1fr; gap: 18px; flex: 1; min-height: 0; }

  .mel-settings {
    display: flex; flex-direction: column; gap: 10px;
    overflow-y: auto; padding-right: 4px; min-height: 0;
  }
  .mel-section-label {
    font-size: 11px; font-weight: 700; color: var(--text-mute);
    text-transform: uppercase; letter-spacing: .3px; margin-top: 4px;
  }
  .mel-fields { display: flex; flex-direction: column; gap: 8px; }
  .mel-check { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text); cursor: pointer; }
  .mel-check input { accent-color: var(--orange); }

  .mel-previews { display: flex; flex-wrap: wrap; gap: 6px; }
  .mel-format-pill {
    display: inline-flex; align-items: center; gap: 6px;
    padding: 5px 11px; border-radius: 999px;
    border: 1px solid var(--border); background: var(--bg-input);
    color: var(--text-mute); font-size: 11px; font-weight: 700; font-family: inherit;
    cursor: pointer; transition: all .15s;
  }
  .mel-format-pill i { font-size: 12px; }
  .mel-format-pill:hover { color: var(--text); border-color: var(--border-hi); }
  .mel-format-pill.sel {
    background: rgba(157,124,255,.12); border-color: rgba(157,124,255,.45);
    color: var(--violet-l);
  }

  .mel-actions { display: flex; gap: 8px; margin-top: auto; padding-top: 6px; }
  .mel-error { font-size: 12px; color: var(--red); }

  .mel-preview { display: flex; flex-direction: column; gap: 6px; min-height: 0; height: 100%; }
  .mel-preview-head { display: flex; justify-content: space-between; font-size: 11px; font-weight: 700; color: var(--text-mute); flex-shrink: 0; }
  .mel-pre {
    flex: 1; min-height: 0; overflow: auto;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: 10px;
    padding: 12px; font-size: 11.5px; line-height: 1.55; color: var(--text);
    white-space: pre-wrap; word-break: break-word;
  }
</style>
