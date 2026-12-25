<script lang="ts">
  import './multi.css'
  import '../settings/settings.css'
  import StSelect from '../ui/StSelect.svelte'
  import { t } from '../i18n.svelte'
  import type { InheritLaunch, InheritRules } from '../types'

  let { rules = $bindable() }: { rules: InheritRules } = $props()

  const launchKeys: (keyof InheritLaunch)[] = ['ram', 'java', 'jvmArgs', 'window', 'commands', 'account', 'autoJoin']
</script>

{#if rules.categories.config?.mode === 'sync'}
  <div class="st-row">
    <div class="st-row-text"><div class="st-row-name">{t('multi.edit')}</div></div>
    <div class="st-row-ctl">
      <StSelect ariaLabel={t('multi.edit')} minWidth="230px" value={rules.categories.config.edit ?? 'keep-mine'}
                options={['keep-mine', 'parent-wins', 'merge'].map((v) => ({ value: v, label: t(`multi.edit.${v}`) }))}
                onchange={(v) => (rules.categories = { ...rules.categories, config: { mode: 'sync', edit: v as any } })} />
    </div>
  </div>
{/if}
<div class="st-row stack">
  <div class="st-row-text"><div class="st-row-name">{t('multi.launchParams')}</div></div>
  <div class="mv-checks flat">
    {#each launchKeys as k (k)}
      <label><input type="checkbox" bind:checked={rules.launch[k]} />{t(`multi.launch.${k}`)}</label>
    {/each}
  </div>
</div>
