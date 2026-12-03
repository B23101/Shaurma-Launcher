<script lang="ts">
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'

  let { url, reportUrl = '', showOpen = true, point, onclose }: {
    url: string
    reportUrl?: string
    showOpen?: boolean
    point?: { x: number; y: number; origin: HTMLElement }
    onclose?: () => void
  } = $props()
  let menu = $state<HTMLDivElement>()
  let trigger = $state<HTMLButtonElement>()
  let origin: HTMLElement | undefined

  function open(x: number, y: number, from: HTMLElement) {
    if (!menu) return
    origin = from
    if (!menu.matches(':popover-open')) menu.showPopover()
    menu.style.left = Math.max(8, Math.min(x, window.innerWidth - menu.offsetWidth - 8)) + 'px'
    menu.style.top = Math.max(8, Math.min(y, window.innerHeight - menu.offsetHeight - 8)) + 'px'
    menu.querySelector<HTMLElement>('a, button')?.focus()
  }

  $effect(() => {
    if (point) open(point.x, point.y, point.origin)
  })

  function fromButton() {
    if (!trigger) return
    const rect = trigger.getBoundingClientRect()
    open(rect.left, rect.bottom + 4, trigger)
  }

  function close() {
    if (menu?.matches(':popover-open')) menu.hidePopover()
  }

  async function copyLink() {
    close()
    try {
      await App.CopyToClipboard(url)
      toast(t('browser.catalog.linkCopied'), 'success')
    } catch (error) {
      toast(t('error.withMessage', { message: String(error) }), 'error')
    }
  }
</script>

{#if !point}
  <button class="btn btn-ghost btn-sm" type="button" bind:this={trigger} onclick={fromButton}
    aria-label={t('browser.catalog.actions')} aria-haspopup="dialog" title={t('browser.catalog.actions')}><i class="ti ti-dots"></i></button>
{/if}
<div popover="auto" class="catalog-actions" bind:this={menu} role="dialog" aria-label={t('browser.catalog.actions')}
  ontoggle={event => {
    if (event.newState === 'closed') {
      if (menu?.contains(document.activeElement) || document.activeElement === document.body) origin?.focus()
      onclose?.()
    }
  }}>
  {#if showOpen}
    <a href={url} target="_blank" rel="noreferrer" onclick={close}><i class="ti ti-external-link"></i>{t('browser.project.openSource')}</a>
  {/if}
  <button type="button" onclick={copyLink}><i class="ti ti-link"></i>{t('browser.catalog.copyLink')}</button>
  {#if reportUrl && reportUrl !== url}<a href={reportUrl} target="_blank" rel="noreferrer" onclick={close}><i class="ti ti-flag"></i>{t('browser.catalog.report')}</a>{/if}
</div>

<style>
  .catalog-actions { position: fixed; inset: auto; margin: 0; padding: 5px; min-width: 170px; max-width: min(260px, calc(100vw - 16px)); background: var(--bg-card); color: var(--text); border: 1px solid var(--border); border-radius: 9px; box-shadow: 0 8px 24px var(--shadow); }
  .catalog-actions a, .catalog-actions button { display: flex; width: 100%; align-items: center; gap: 8px; padding: 7px 9px; border: 0; border-radius: 5px; background: transparent; color: inherit; font: inherit; font-size: 13px; text-decoration: none; text-align: start; cursor: pointer; }
  .catalog-actions :is(a, button):is(:hover, :focus-visible) { background: var(--hover); }
</style>
