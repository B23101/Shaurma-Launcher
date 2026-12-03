<script lang="ts">
  // Швидке налаштування у вікні: той самий рядок, що й у «Налаштуваннях», без переходу туди.
  // Хто хоче в повні налаштування — кнопка «Усі налаштування» веде до цього ж пункту.
  import { onMount } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import Setting from './Setting.svelte'
  import './settings.css'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import type { Settings, SettingDef } from '../types'

  let {
    keys, invert = [], title, icon = 'ti-settings', onclose, onsaved,
  }: {
    /** Ключі налаштувань, які показати (зі схеми GetSettingsSchema). */
    keys: string[]
    /** Ключі з інвертованим перемикачем (напр. disableP2P показується як «увімкнено»). */
    invert?: string[]
    title: string
    icon?: string
    onclose: () => void
    /** Після кожного збереження — щоб викликач перечитав стан. */
    onsaved?: () => void
  } = $props()

  let settings = $state<Settings | null>(null)
  let defs = $state<SettingDef[]>([])
  onMount(async () => {
    try {
      const [s, schema] = await Promise.all([App.GetSettings(), App.GetSettingsSchema()])
      settings = s
      defs = (schema ?? []).filter((d) => keys.includes(d.key))
    } catch (e: any) { toast(String(e?.message ?? e), 'error') }
  })

  async function update(key: string, v: any) {
    if (!settings) return
    const next = { ...settings, [key]: v } as Settings
    settings = next
    try {
      await App.SaveSettings(next)
      onsaved?.()
    } catch (e: any) { toast(String(e?.message ?? e), 'error') }
  }

  function openFull() {
    onclose()
    window.dispatchEvent(new CustomEvent('open-setting', { detail: keys[0] }))
  }
</script>

<UiModal open={true} size="sm" {title} {icon} {onclose}>
  <div class="qs">
    {#each defs as def (def.key)}
      <Setting {def} value={(settings as any)?.[def.key]} invert={invert.includes(def.key)} onchange={(v) => update(def.key, v)} />
    {/each}
  </div>
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={openFull}><i class="ti ti-settings"></i> {t('qs.allSettings')}</button>
    <button class="btn btn-primary" onclick={onclose}>{t('qs.done')}</button>
  {/snippet}
</UiModal>

<style>
  .qs { display: flex; flex-direction: column; margin: -4px -6px; }
</style>
