<script lang="ts">
  import { t } from '../../i18n.svelte'
  import { App } from '../../wails'
  import { toast } from '../../ui/toast.svelte'
  import UiModal from '../../ui/UiModal.svelte'
  import PackRulesEditor from './PackRulesEditor.svelte'
  import { countRules, type PackRules } from './packRules'

  let { packId, onclose, onsaved }: { packId: string; onclose: () => void; onsaved?: (n: number) => void } = $props()

  let rules = $state<PackRules>({})
  let optionKeys = $state<string[]>([])
  let configs = $state<string[]>([])
  let loading = $state(true)
  let saving = $state(false)

  $effect(() => {
    App.GetPackExportRules(packId).then((v) => {
      rules = v?.rules ?? {}
      optionKeys = v?.options ?? []
      configs = v?.configs ?? []
    }).catch((e) => toast(t('error.withMessage', { message: e }), 'error')).finally(() => (loading = false))
  })

  async function save() {
    saving = true
    try {
      await App.SavePackExportRules(packId, $state.snapshot(rules) as PackRules)
      onsaved?.(countRules(rules))
      onclose()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      saving = false
    }
  }
</script>

<UiModal open title={t('rules.exportTitle')} subtitle={t('rules.exportSub')} icon="ti-users" color="var(--orange)"
         width="min(940px, 92vw)" onclose={onclose} locked={saving}>
  {#if loading}
    <div style="padding:24px;text-align:center"><i class="ti ti-loader spin"></i></div>
  {:else}
    <PackRulesEditor bind:rules {optionKeys} {configs} loadKeys={(f) => App.GetPackFileKeys(packId, f)} />
  {/if}
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose}>{t('cancel')}</button>
    <button class="btn btn-primary" onclick={save} disabled={saving || loading}><i class="ti ti-check"></i> {t('rules.save')}</button>
  {/snippet}
</UiModal>
