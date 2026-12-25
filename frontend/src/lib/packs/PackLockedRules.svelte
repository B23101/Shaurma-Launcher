<script lang="ts">
  import SCard from '../settings/SCard.svelte'
  import '../settings/settings.css'
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { formatKeyName } from './keybinds'
  import type { LockedRule } from './rules/packRules'
  import type { KeyBindLabel } from '../types'

  // Що збірка повертає при кожному запуску. Вимкнене лишається таким, як налаштував гравець.
  let { packId }: { packId: string } = $props()

  let rules = $state<LockedRule[]>([])
  let labels = $state<Record<string, KeyBindLabel>>({})
  let busy = $state(false)

  const NAMES: Record<string, string> = {
    lang: 'locked.lang', guiScale: 'locked.guiScale', fov: 'locked.fov', renderDistance: 'locked.renderDistance',
  }
  const bindOf = (r: LockedRule) => (r.file === 'options.txt' && r.key?.startsWith('key_') ? r.key.slice(4) : '')
  const anyOn = $derived(rules.some((r) => !r.off))

  function nameOf(r: LockedRule): string {
    if (!r.key) return r.file
    const bind = bindOf(r)
    if (bind) return t('locked.key', { name: labels[bind]?.label ?? bind.replace(/^key\./, '') })
    return r.file === 'options.txt' && NAMES[r.key] ? t(NAMES[r.key]) : r.key
  }
  function hintOf(r: LockedRule): string {
    const value = r.mode === 'remove' ? t('rules.mode.remove') : !r.key ? '' : bindOf(r) ? formatKeyName(r.value) : r.value ?? ''
    return [r.file === 'options.txt' || !r.key ? '' : r.file, value].filter(Boolean).join(' · ')
  }

  async function load(id: string) {
    try {
      const list = (await App.GetPackLockedRules(id)) ?? []
      if (id !== packId) return
      rules = list
      const binds = list.map(bindOf).filter(Boolean)
      if (binds.length) labels = (await App.GetKeyBindLabels(id, binds)) ?? {}
    } catch (e) { toast(String((e as any)?.message ?? e), 'error', 6000) }
  }
  $effect(() => { rules = []; void load(packId) })

  async function set(ids: string[], off: boolean) {
    if (busy) return
    busy = true
    try {
      await App.SetPackLockedRules(packId, ids, off)
      await load(packId)
    } catch (e) { toast(String((e as any)?.message ?? e), 'error', 6000) }
    busy = false
  }
</script>

{#if rules.length}
  <SCard icon="ti-lock" tone="orange" title={t('locked.title')} desc={t('locked.desc')}>
    {#snippet actions()}
      <button class="btn btn-ghost btn-sm" disabled={busy} onclick={() => set(rules.map((r) => r.id), anyOn)}>{t(anyOn ? 'locked.allOff' : 'locked.allOn')}</button>
    {/snippet}
    <div class="locked-list">
      {#each rules as r (r.id)}
        <div class="st-row">
          <div class="st-row-text">
            <div class="st-row-name">{nameOf(r)}</div>
            {#if hintOf(r)}<div class="st-row-hint">{hintOf(r)}</div>{/if}
          </div>
          <div class="st-row-ctl">
            <button type="button" class="st-switch" class:on={!r.off} role="switch" aria-checked={!r.off} aria-label={nameOf(r)}
                    disabled={busy} onclick={() => set([r.id], !r.off)}></button>
          </div>
        </div>
      {/each}
    </div>
  </SCard>
{/if}

<style>
  .locked-list { max-height: 340px; overflow: auto; }
</style>
