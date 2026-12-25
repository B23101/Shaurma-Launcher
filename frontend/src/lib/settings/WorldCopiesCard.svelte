<script lang="ts">
  import { onMount } from 'svelte'
  import SCard from './SCard.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'

  let dir = $state('')

  const fail = (e: any) => toast(String(e?.message ?? e), 'error', 8000)
  const load = async () => { try { dir = await App.GetBackupDefaultDir() } catch (e) { fail(e) } }

  onMount(() => void load())

  async function pick() {
    try {
      const choice = await App.PickBackupFolder()
      if (!choice.path) return
      await App.SetBackupDefaultDir(choice.path)
      await load()
    } catch (e) { fail(e) }
  }

  async function reset() {
    try { await App.SetBackupDefaultDir(''); await load() } catch (e) { fail(e) }
  }
</script>

<SCard id="x:worldCopies" icon="ti-world" tone="green" title={t('wb.card')} desc={t('wb.card.d')}>
  <div class="st-row stack">
    <div class="st-row-text">
      <div class="st-row-name">{t('wb.folder')}</div>
      <div class="st-row-hint path">{dir}</div>
    </div>
    <div class="st-row-ctl">
      <button class="btn btn-ghost btn-sm" onclick={pick}><i class="ti ti-folder-open"></i> {t('wb.pickFolder')}</button>
      <button class="btn btn-ghost btn-sm" onclick={reset}>{t('wb.defaultFolder')}</button>
    </div>
  </div>
</SCard>

<style>
  .path { overflow-wrap: anywhere; font-family: var(--font-mono); }
</style>
