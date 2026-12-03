<script lang="ts" module>
  // Список релізів спільний для всіх рядків (один запит).
  let releasesCache: Promise<string[]> | null = null
</script>

<script lang="ts">
  // Діапазон версій кліками: «Усі» / «Від версії» (vX+, нові версії підхоплюються самі) / «Лише версія».
  import StSelect, { type StOption } from '../ui/StSelect.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'

  let { value = '', onchange }: { value?: string; onchange: (expr: string) => void } = $props()

  let releases = $state<string[]>([])
  $effect(() => {
    releasesCache ??= App.GetCustomPackMCVersions()
      .then((l) => (l ?? []).filter((v) => v.type === 'release').map((v) => v.id))
      .catch(() => [])
    releasesCache.then((r) => (releases = r))
  })

  // Розбір лише простих форм, які створює цей контрол; інше показується як є (старі ручні записи).
  const mode = $derived(!value.trim() ? 'all' : value.trim().endsWith('+') ? 'from' : 'only')
  const ver = $derived(value.trim().replace(/\+$/, ''))

  const modeOptions = $derived<StOption[]>([
    { value: 'all', label: t('vr.all'), icon: 'ti-infinity' },
    { value: 'from', label: t('vr.from'), icon: 'ti-arrow-bar-to-right' },
    { value: 'only', label: t('vr.only'), icon: 'ti-point' },
  ])
  const verOptions = $derived<StOption[]>(
    (releases.includes(ver) || !ver ? releases : [ver, ...releases]).map((v) => ({ value: v, label: v })),
  )

  function setMode(m: string) {
    if (m === 'all') return onchange('')
    const v = ver || releases[0] || ''
    onchange(m === 'from' ? `${v}+` : v)
  }
  function setVer(v: string) { onchange(mode === 'from' ? `${v}+` : v) }
</script>

<div class="vr">
  <StSelect value={mode} options={modeOptions} minWidth="128px" ariaLabel={t('vr.mode')} onchange={setMode} />
  {#if mode !== 'all'}
    <StSelect value={ver} options={verOptions} minWidth="96px" ariaLabel={t('vr.version')} onchange={setVer} />
  {/if}
</div>

<style>
  .vr { display: inline-flex; gap: 6px; align-items: center; justify-content: flex-end; min-width: 270px; }
  .vr > :global(.sts) { flex: none; }
</style>
