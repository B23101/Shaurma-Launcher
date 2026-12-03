<script lang="ts">
  // Сервери, які лаунчер сам додає в кожну нову збірку (з фільтром версій). Усе — кліками.
  import { onMount } from 'svelte'
  import SCard from './SCard.svelte'
  import './settings.css'
  import ServerAddressPicker from '../servers/ServerAddressPicker.svelte'
  import VersionRangePicker from './VersionRangePicker.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import type { DefaultServer } from '../types'

  let list = $state<DefaultServer[]>([])
  // Назви й іконки — з тих самих джерел, що й у виборі сервера (ім'я запам'ятовується при виборі).
  onMount(async () => {
    try { list = (await App.GetDefaultServers()) ?? [] } catch (e) { console.error('GetDefaultServers:', e) }
  })

  let saveTimer: ReturnType<typeof setTimeout> | undefined
  function persist() {
    clearTimeout(saveTimer)
    saveTimer = setTimeout(async () => {
      try { await App.SetDefaultServers(list) } catch (e: any) { toast(String(e?.message ?? e), 'error') }
    }, 300)
  }
  function patch(id: string, p: Partial<DefaultServer>) { list = list.map(x => x.id === id ? { ...x, ...p } : x); persist() }
  function remove(id: string) { list = list.filter(x => x.id !== id); persist() }

  // Вибір у пікері одразу додає сервер — без окремих полів і кнопки.
  let pickerKey = $state(0)
  function add(address: string, name = '') {
    address = address.trim()
    if (!address) return
    if (list.some(x => x.address.toLowerCase() === address.toLowerCase())) { toast(t('defSrv.dup'), 'info'); return }
    list = [...list, { id: `ds${Date.now()}`, name: name || address, address, versions: '', enabled: true }]
    pickerKey++
    persist()
  }
  let picked = ''

  function kind(addr: string): { ti: string; c: string } {
    const h = addr.trim().toLowerCase().replace(/:\d+$/, '')
    if (h.endsWith('.play.shaurma-launcher.org')) return { ti: 'ti-affiliate', c: '#6ea8ff' }
    if (h === 'localhost' || h.startsWith('127.') || h.startsWith('192.168.') || h.startsWith('10.')) return { ti: 'ti-device-desktop', c: '#2ecc71' }
    return { ti: 'ti-server-2', c: 'var(--orange)' }
  }
</script>

<SCard icon="ti-server-2" tone="orange" title={t('defSrv.title')}>
  {#each list as s (s.id)}
    {@const k = kind(s.address)}
    <div class="st-row ds-row" class:off={!s.enabled}>
      <span class="ds-ic" style="--c:{k.c}"><i class="ti {k.ti}"></i></span>
      <div class="st-row-text"><div class="st-row-name" use:launcherTip={s.address}>{s.name || s.address}</div></div>
      <div class="st-row-ctl">
        <VersionRangePicker value={s.versions ?? ''} onchange={(v) => patch(s.id, { versions: v })} />
        <button type="button" class="st-switch" class:on={s.enabled} role="switch" aria-checked={s.enabled}
                aria-label={t('defSrv.enabled')} onclick={() => patch(s.id, { enabled: !s.enabled })}></button>
        <button type="button" class="st-iconbtn danger" onclick={() => remove(s.id)}
                use:launcherTip={t('defSrv.remove')} aria-label={t('defSrv.remove')}><i class="ti ti-trash"></i></button>
      </div>
    </div>
  {/each}

  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name dim">{t('defSrv.add')}</div></div>
    <div class="st-row-ctl">
      {#key pickerKey}
        <ServerAddressPicker value={picked} minWidth="260px" placeholder={t('defSrv.addPh')} ariaLabel={t('defSrv.add')}
                             onchange={(v) => add(v)} onpick={(a, n) => { list = list.map(x => x.address === a ? { ...x, name: n } : x); persist() }} />
      {/key}
    </div>
  </div>
</SCard>

<style>
  .ds-row.off { opacity: .55; }
  .ds-ic { width: 30px; height: 30px; border-radius: 8px; flex: none; display: grid; place-items: center; margin-right: 2px;
    background: color-mix(in srgb, var(--c) 16%, transparent); color: var(--c); font-size: 15px; }
  .dim { color: var(--text-mute); font-weight: 600; }
</style>
