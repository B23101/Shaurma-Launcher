<script lang="ts">

  import { onMount } from 'svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'

  let banner = $state('')
  let ready = $state(false)
  const seen = /* @__PURE__ */ new Set<string>()

  function applyBanner(dataUrl: string) {
    if (!dataUrl) return
    banner = dataUrl
    ready = seen.has(dataUrl)
    const probe = new Image()
    probe.onload = () => {
      ready = true
      seen.add(dataUrl)
    }
    probe.onerror = () => { ready = false }
    probe.src = dataUrl
  }

  onMount(() => {
    let disposed = false
    App.GetNewsBanner()
      .then((dataUrl) => { if (!disposed) applyBanner(dataUrl) })
      .catch(() => { })
    const off = on('news:banner', (p: { dataUrl?: string }) => {
      if (!disposed && p?.dataUrl) applyBanner(p.dataUrl)
    })
    return () => { disposed = true; off() }
  })
</script>

{#if banner}
  <div
    class="news-banner rise-in"
    class:ready
    style:background-image={`url('${banner}')`}
    role="img"
    aria-label={t('newsBanner.aria')}
  >
    <div class="nb-shade"></div>
    <div class="nb-content">
      <span class="nb-chip"><i class="ti ti-sparkles"></i> {t('newsBanner.chip')}</span>
    </div>
  </div>
{/if}

<style>
  .news-banner {
    position: relative;
    width: 100%;
    height: 150px;
    border-radius: var(--r-lg);
    overflow: hidden;
    margin-bottom: 16px;
    background-size: cover;
    background-position: center;
    background-color: var(--bg-card);
    transition: background-image 0.5s ease, opacity 0.5s ease;
    border: 1px solid var(--border);
  }
  .nb-shade {
    position: absolute;
    inset: 0;
    background:
      linear-gradient(180deg, rgba(0, 0, 0, 0.05) 0%, rgba(0, 0, 0, 0.42) 100%);
    pointer-events: none;
  }
  .news-banner:not(.ready) {
    opacity: 0;
  }
  .news-banner.ready {
    opacity: 1;
  }
  .nb-content {
    position: absolute;
    z-index: 1;
    left: 16px;
    bottom: 12px;
    display: flex;
    align-items: center;
  }
  .nb-chip {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 5px 12px;
    border-radius: 999px;
    font-size: 12px;
    font-weight: 700;
    color: var(--text);
    background: color-mix(in srgb, var(--bg-window) 72%, transparent);
    border: 1px solid var(--border-hi);
    backdrop-filter: blur(6px);
    transition: background 0.5s ease;
  }
  .nb-chip i {
    font-size: 13px;
    color: var(--orange);
  }
  :global(html[data-window-active='off']) .news-banner {
    transition-duration: 0s;
  }
</style>
