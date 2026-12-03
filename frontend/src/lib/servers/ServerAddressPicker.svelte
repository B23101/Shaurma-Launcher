<script lang="ts">
  // Вибір сервера кліком: збережені в збірці, власні сервери на цьому ПК і P2P-сервери друзів — з іконками й станом.
  // Вписати адресу можна лише свідомо: пункт «Своя адреса…» в кінці списку.
  import { onMount, tick } from 'svelte'
  import StSelect, { type StOption } from '../ui/StSelect.svelte'
  import '../settings/settings.css'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { serverVisual, coreName } from './serverTargets'
  import { remote, startRemote } from './remoteServers.svelte'
  import type { InstanceServer, ServerView } from '../types'

  let {
    value, onchange, onpick,
    mcVersion = '', packServers = [], placeholder = '', ariaLabel = '', minWidth = '240px',
  }: {
    value: string
    onchange: (address: string) => void
    /** Вибрано сервер зі списку: назва — для автозаповнення. */
    onpick?: (address: string, name: string) => void
    mcVersion?: string
    packServers?: InstanceServer[]
    placeholder?: string
    ariaLabel?: string
    minWidth?: string
  } = $props()

  const CUSTOM = '__custom__'
  const FILTER_KEY = 'serverPicker.onlyCompatible'
  let onlyCompatible = $state(typeof localStorage !== 'undefined' && localStorage.getItem(FILTER_KEY) !== '0')
  function setOnlyCompatible(v: boolean) {
    onlyCompatible = v
    try { localStorage.setItem(FILTER_KEY, v ? '1' : '0') } catch {}
  }

  let local = $state<ServerView[]>([])
  onMount(() => {
    App.ListServers().then((l: ServerView[] | null) => { local = l ?? [] }).catch(() => {})
    return startRemote()
  })

  const RUNNING = new Set(['running', 'starting'])
  const compatible = (v?: string) => !onlyCompatible || !mcVersion || !v || v === mcVersion
  const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

  // Повний список (без фільтра) — щоб поточний вибір завжди мав назву й іконку.
  const all = $derived.by((): (StOption & { mc?: string })[] => {
    const out: (StOption & { mc?: string })[] = []
    const add = (o: StOption & { mc?: string }) => { if (o.value && !out.some(x => same(x.value, o.value))) out.push(o) }
    for (const s of local) {
      const v = serverVisual(s)
      add({ value: `localhost:${s.port || 25565}`, label: s.name, group: t('serverPicker.mine'), mc: s.mcVersion,
            sub: [coreName({ core: s.core, coreLabel: s.coreLabel } as any), s.mcVersion].filter(Boolean).join(' · '),
            img: v.src, icon: v.ti || 'ti-server-2', color: v.color})
    }
    for (const r of remote.servers) {
      if (!r.p2p || !r.p2pAddr) continue
      const v = serverVisual({ core: r.core, color: r.color, icon: r.icon, launcherIconData: r.img } as any)
      add({ value: r.p2pAddr, label: r.name, group: t('serverPicker.friends'), sub: remote.nicks[r.ownerId] || '',
            img: v.src, icon: v.ti || 'ti-affiliate', color: v.color})
    }
    for (const s of packServers) {
      if (!s.address) continue
      const named = s.name && !same(s.name, s.address)
      add({ value: s.address, label: named ? s.name : t('pack.servers.kindRemote'), group: t('serverPicker.saved'),
            img: s.icon, icon: 'ti-bookmark', color: 'var(--orange)' })
    }
    return out
  })

  const options = $derived.by((): StOption[] => {
    const shown: StOption[] = all.filter(o => compatible(o.mc))
    if (value && !all.some(o => same(o.value, value))) {
      shown.push({ value, label: value, icon: 'ti-world', group: t('serverPicker.custom') })
    }
    shown.push({ value: CUSTOM, label: t('serverPicker.typeAddress'), icon: 'ti-pencil' })
    return shown
  })

  let editing = $state(false)
  let draft = $state('')
  let inputEl = $state<HTMLInputElement | undefined>()

  async function change(v: string) {
    if (v === CUSTOM) {
      draft = all.some(o => same(o.value, value)) ? '' : value
      editing = true
      await tick()
      inputEl?.focus()
      return
    }
    onchange(v)
    const o = all.find(x => same(x.value, v))
    if (o) onpick?.(v, o.label)
  }
  function commit() {
    const v = draft.trim()
    editing = false
    if (v) onchange(v)
  }
</script>

{#snippet header()}
  <div class="sap-filter" role="radiogroup" aria-label={t('serverPicker.filter')}>
    <button type="button" role="radio" aria-checked={onlyCompatible} class:on={onlyCompatible}
            onclick={() => setOnlyCompatible(true)}>{mcVersion}</button>
    <button type="button" role="radio" aria-checked={!onlyCompatible} class:on={!onlyCompatible}
            onclick={() => setOnlyCompatible(false)}>{t('serverPicker.all')}</button>
  </div>
{/snippet}

{#if editing}
  <div class="sap-edit" style="min-width:{minWidth}">
    <input class="st-input mono" bind:this={inputEl} bind:value={draft} placeholder="play.example.com" aria-label={ariaLabel}
           onkeydown={(e) => { if (e.key === 'Enter') commit(); else if (e.key === 'Escape') editing = false }} />
    <button type="button" class="st-iconbtn" onclick={commit} aria-label="OK"><i class="ti ti-check"></i></button>
    <button type="button" class="st-iconbtn" onclick={() => (editing = false)} aria-label={t('cancel')}><i class="ti ti-x"></i></button>
  </div>
{:else}
  <StSelect {value} {options} {minWidth} {ariaLabel}
            placeholder={placeholder || t('serverPicker.placeholder')}
            menuHeader={mcVersion ? header : undefined}
            onchange={change} />
{/if}

<style>
  .sap-filter { display: flex; gap: 4px; }
  .sap-filter button {
    flex: 1; padding: 5px 8px !important; border-radius: 7px; font-size: 11.5px !important; font-weight: 600;
    color: var(--text-mute); background: transparent; justify-content: center !important;
  }
  .sap-filter button.on { color: var(--text); background: var(--hover-strong, rgba(255,255,255,.08)); }
  .sap-edit { display: flex; gap: 6px; align-items: center; }
  .sap-edit .st-input { flex: 1; min-width: 0; }
</style>
