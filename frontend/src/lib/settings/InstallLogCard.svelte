<script lang="ts">
  import SCard from './SCard.svelte'
  import InstallJournal from '../layout/InstallJournal.svelte'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
</script>

<SCard id="x:installLog" icon="ti-history" tone="blue" title={t('st.c.installLog')} desc={t('st.x.installLog.d')} flush>
  {#snippet actions()}
    <button class="btn btn-ghost btn-sm" onclick={() => window.dispatchEvent(new Event('install-journal:open'))}>{t('ij.all')}</button>
    <button class="st-iconbtn" aria-label={t('ij.clear')} use:launcherTip={t('ij.clear')} onclick={() => App.ClearInstalls()}><i class="ti ti-eraser"></i></button>
  {/snippet}
  <InstallJournal limit={5} />
</SCard>
