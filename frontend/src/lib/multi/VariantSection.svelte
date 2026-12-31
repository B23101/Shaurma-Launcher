<script lang="ts">
  import { formatDate } from '../ui/format'
  import './multi.css'
  import '../settings/settings.css'
  import ConflictDiffModal from './ConflictDiffModal.svelte'
  import SCard from '../settings/SCard.svelte'
  import StSelect from '../ui/StSelect.svelte'
  import RulesEditor from './RulesEditor.svelte'
  import RulesExtra from './RulesExtra.svelte'
  import VariantTree from './VariantTree.svelte'
  import VariantProblems from './VariantProblems.svelte'
  import { App, on } from '../wails'
  import { t } from '../i18n.svelte'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { errText, variantLabel } from './variantSel'
  import type { InheritRules, MultiView, TrashedVariant, VariantPreview, VariantReport } from '../types'

  let { packId, busy = false, rev = 0, onchanged: changed = () => {}, onopen, oncreate }: {
    packId: string
    busy?: boolean
    rev?: number
    onchanged?: () => void
    onopen: (id: string) => void
    oncreate: (base: string) => void
  } = $props()

  let view = $state<MultiView>({ root: '', name: '', variants: [], shared: [] })
  let diffPath = $state<string | null>(null)
  let working = $state(false)
  let rules = $state<InheritRules | null>(null)
  let saved = ''
  let preview = $state<VariantPreview | null>(null)
  let change = $state<VariantReport | null>(null)
  let trash = $state<TrashedVariant[]>([])
  let draft = $state('')

  async function load() {
    try {
      view = await App.GetMultiBuild(packId)
      trash = (await App.ListVariantTrash()) ?? []
      const v = view.variants.find((x) => x.id === packId)
      if (v) draft = variantLabel(v)
    } catch (e) { toast(errText(e), 'error', 6000) }
  }
  $effect(() => { void rev; void packId; rules = null; void load() })
  $effect(() => on('multi:changed', () => void load()))

  const me = $derived(view.variants.find((v) => v.id === packId) ?? null)
  const variant = $derived(!!me && !me.root)
  const base = $derived(me?.parent || me?.copiedFrom || '')
  const many = $derived(view.variants.length > 1)
  const sharedConflict = $derived(view.shared.find((s) => s.conflicts > 0 && s.members.includes(packId)) ?? null)
  const nameOf = (id: string) => { const v = view.variants.find((x) => x.id === id); return v ? variantLabel(v) : id }

  async function onchanged() {
    await load()
    changed()
  }

  async function run(fn: () => Promise<unknown>, done = '') {
    if (working) return
    working = true
    try {
      await fn()
      await onchanged()
      if (done) toast(done, 'success')
    } catch (e) {
      toast(errText(e), 'error', 6000)
      await load() // картка покаже, на якому файлі все зупинилося
    }
    working = false
  }

  function rename() {
    const next = draft.trim()
    if (!me || next === variantLabel(me)) return
    if (!next) { draft = variantLabel(me); return }
    void run(() => App.RenameVariant(packId, next))
  }

  let opening = $state(false)
  async function editRules() {
    opening = true
    try {
      const r = await App.GetVariantRules(packId)
      r.paths ??= []
      r.mods ??= []
      preview = await App.PreviewVariant(r.parent)
      saved = JSON.stringify(r)
      rules = r
    } catch (e) { toast(errText(e), 'error', 6000) }
    opening = false
  }
  const dirty = $derived(!!rules && JSON.stringify(rules) !== saved)

  // Перед застосуванням показуємо, скільки файлів зникне.
  let seq = 0
  $effect(() => {
    if (!dirty || !rules) { change = null; return }
    const snapshot = $state.snapshot(rules) as InheritRules
    const n = ++seq
    const timer = setTimeout(() => {
      App.PreviewRulesChange(packId, snapshot).then((r) => { if (n === seq) change = r }).catch(() => {})
    }, 400)
    return () => clearTimeout(timer)
  })

  const applyRules = () => run(async () => {
    await App.UpdateVariantRules(packId, $state.snapshot(rules) as InheritRules)
    rules = null
  }, t('multi.applied'))

  // Ще раз узяти свіжу версію того, що скопійовано один раз.
  async function again(paths: string[]) {
    const ok = await confirmDialog(t('multi.againTitle', { n: paths.length }), t('multi.againMsg'), { confirmLabel: t('multi.copy'), cancelLabel: t('cancel'), danger: false })
    if (ok) await run(() => App.TakeOnce(packId, paths), t('multi.tookOnce', { n: paths.length }))
  }

  async function detach() {
    if (!(await confirmDialog(t('multi.detachTitle'), t('multi.detachMsg'), { confirmLabel: t('multi.detach'), cancelLabel: t('cancel') }))) return
    await run(() => App.DetachVariant(packId))
  }

  const targets = $derived([{ value: '', label: t('multi.useOpened') }, ...view.variants.map((v) => ({ value: v.id, label: variantLabel(v) }))])
</script>

<div class="mv-section">
  {#if me}
    {#if many}
      <SCard icon="ti-versions" title={t('multi.variants')} desc={t('multi.about')}>
        {#snippet actions()}
          <button class="btn btn-primary btn-sm" onclick={() => oncreate(packId)}><i class="ti ti-plus"></i> {t('multi.create')}</button>
        {/snippet}
        <div class="st-pad"><VariantTree {view} current={packId} onpick={(id) => { if (id !== packId) onopen(id) }} {oncreate} />
          <p class="mv-note mvg-how">{t('multi.clickToOpen')}</p></div>
      </SCard>
    {:else}
      <section class="st-card mv-empty">
        <!-- Те саме дерево, що й у готових варіантів: збірка і місця, де вони виростуть. -->
        <div class="mv-sprout" aria-hidden="true">
          <svg viewBox="0 0 320 150" fill="none"><path d="M160 56C160 92 64 72 64 104M160 56V104M160 56C160 92 256 72 256 104" /></svg>
          <span class="seed"><i class="ti ti-package"></i></span>
          {#each [['ti-feather', 'multi.idea.light'], ['ti-sparkles', 'multi.idea.pretty'], ['ti-flask', 'multi.idea.test']] as [icon, label] (label)}
            <span class="bud"><i class="ti {icon}"></i><small>{t(label)}</small></span>
          {/each}
        </div>
        <h3>{t('multi.empty')}</h3>
        <p>{t('multi.about')}</p>
        <button class="btn btn-primary" onclick={() => oncreate(packId)}><i class="ti ti-plus"></i> {t('multi.create')}</button>
      </section>
    {/if}

    {#if many}
      <SCard icon="ti-adjustments" tone="orange" title={variantLabel(me)}>
        {#if me.problems?.length}
          <VariantProblems {packId} {base} baseName={nameOf(base)} problems={me.problems} busy={busy || working} {run} />
        {/if}
        {#each me.conflicts ?? [] as path (path)}
          <div class="st-row">
            <div class="st-row-text">
              <div class="st-row-name mv-path">{path}</div>
              <div class="st-row-hint mv-warn">{t('multi.newerInBase')}</div>
            </div>
            <div class="st-row-ctl wrap">
              <button class="btn btn-ghost btn-sm" disabled={busy || working} onclick={() => run(() => App.ResolveInheritConflict(packId, path, true))}>{t('multi.takeBase')}</button>
              <button class="btn btn-ghost btn-sm" disabled={busy || working} onclick={() => run(() => App.ResolveInheritConflict(packId, path, false))}>{t('multi.keepMine')}</button>
            </div>
          </div>
        {/each}
        <div class="st-row">
          <div class="st-row-text"><div class="st-row-name">{t('multi.name')}</div></div>
          <div class="st-row-ctl">
            <input class="st-input mv-name-input" bind:value={draft} maxlength="40" aria-label={t('multi.name')} disabled={working}
                   onblur={rename} onkeydown={(e) => { if (e.key === 'Enter') e.currentTarget.blur() }} />
          </div>
        </div>
        {#if variant}
          <div class="st-row">
            <div class="st-row-text">
              <div class="st-row-name">{base ? t('multi.takeFrom', { name: nameOf(base) }) : t('multi.rules')}</div>
              <div class="st-row-hint">{t('multi.syncHint')}</div>
            </div>
            <div class="st-row-ctl wrap">
              {#if me.canRollback && !rules}
                <button class="btn btn-ghost btn-sm" disabled={busy || working} onclick={() => run(() => App.RollbackVariant(packId), t('multi.rolledBack'))}>{t('multi.rollback')}</button>
              {/if}
              <button class="btn btn-ghost btn-sm" disabled={busy || working || opening} aria-expanded={!!rules} onclick={() => (rules ? (rules = null) : editRules())}>
                <i class="ti {opening ? 'ti-loader spin' : 'ti-settings'}"></i> {t('multi.configure')} <i class="ti {rules ? 'ti-chevron-up' : 'ti-chevron-down'}"></i>
              </button>
            </div>
          </div>
          {#if rules && preview}
            <div class="mv-inset st-card-body">
              <RulesEditor bind:rules {preview} onagain={again} />
              <RulesExtra bind:rules />
              <div class="st-row">
                <div class="st-row-text"><div class="st-row-hint">{change ? t('multi.change', { add: change.added, remove: change.removed }) : ''}</div></div>
                <div class="st-row-ctl">
                  <button class="btn btn-ghost btn-sm" disabled={working} onclick={() => (rules = null)}>{t('cancel')}</button>
                  <button class="btn btn-primary btn-sm" disabled={busy || working || !dirty} onclick={applyRules}>{t('multi.apply')}</button>
                </div>
              </div>
            </div>
          {/if}
          <div class="st-row">
            <div class="st-row-text"><div class="st-row-name">{t('multi.sidebar')}</div></div>
            <div class="st-row-ctl"><button type="button" class="st-switch" class:on={me.sidebar} role="switch" aria-checked={!!me.sidebar} aria-label={t('multi.sidebar')}
                    disabled={working} onclick={() => run(() => App.SetVariantSidebar(packId, !me!.sidebar))}></button></div>
          </div>
          <div class="st-row">
            <div class="st-row-text"><div class="st-row-name">{t('multi.detachTitle')}</div></div>
            <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" disabled={busy || working} onclick={detach}>{t('multi.detach')}</button></div>
          </div>
        {/if}
      </SCard>

      <SCard icon="ti-share-3" tone="violet" title={t('multi.forAll')}>
        <div class="st-row">
          <div class="st-row-text"><div class="st-row-name">{t('multi.useExport')}</div></div>
          <div class="st-row-ctl"><StSelect ariaLabel={t('multi.useExport')} minWidth="220px" value={view.exportId ?? ''} options={targets} onchange={(v) => run(() => App.SetVariantDefault(view.root, 'export', v))} /></div>
        </div>
        <div class="st-row">
          <div class="st-row-text"><div class="st-row-name">{t('multi.useShare')}</div></div>
          <div class="st-row-ctl"><StSelect ariaLabel={t('multi.useShare')} minWidth="220px" value={view.shareId ?? ''} options={targets} onchange={(v) => run(() => App.SetVariantDefault(view.root, 'share', v))} /></div>
        </div>
        <div class="st-row">
          <div class="st-row-text"><div class="st-row-name">{t('multi.same')}</div><div class="st-row-hint">{t('multi.sameHint')}</div></div>
          <div class="st-row-ctl">
            {#if sharedConflict}<button class="btn btn-primary btn-sm" onclick={() => (diffPath = sharedConflict!.path)}>{t('multi.compare')}</button>{/if}
            <button type="button" class="st-switch" class:on={view.shared.length > 0} role="switch" aria-checked={view.shared.length > 0} aria-label={t('multi.same')}
                    disabled={busy || working} onclick={() => run(() => App.SetSameOptions(packId, view.shared.length === 0))}></button>
          </div>
        </div>
      </SCard>
    {/if}

    {#if trash.length}
      <SCard icon="ti-trash" tone="gray" title={t('multi.trashTitle')}>
        {#each trash as x (x.key)}
          <div class="st-row">
            <div class="st-row-text"><div class="st-row-name">{x.name}</div><div class="st-row-hint">{t('multi.trashUntil', { date: formatDate(x.until) })}{#if x.worlds} · {t('multi.trashWorlds', { n: x.worlds })}{/if}</div></div>
            <div class="st-row-ctl"><button class="btn btn-ghost btn-sm" disabled={working} onclick={() => run(() => App.RestoreVariant(x.key))}><i class="ti ti-arrow-back-up"></i> {t('multi.restore')}</button></div>
          </div>
        {/each}
      </SCard>
    {/if}
  {/if}
</div>

{#if diffPath}
  <ConflictDiffModal {view} path={diffPath} onclose={() => (diffPath = null)} {onchanged} />
{/if}

<style>
  .mv-empty { display: flex; flex-direction: column; align-items: center; gap: 8px; padding: 30px 24px 34px; text-align: center; }
  .mv-empty h3 { margin: 10px 0 0; font: 700 17px var(--font-ui); color: var(--text); }
  .mv-empty p { margin: 0 0 12px; max-width: 420px; font-size: 13px; line-height: 1.5; color: var(--text-mute); }
  .mv-sprout { position: relative; width: 320px; height: 170px; max-width: 100%; }
  .mv-sprout svg { position: absolute; left: 0; top: 0; width: 320px; height: 150px; }
  .mv-sprout path { stroke: var(--orange); stroke-width: 2.5; stroke-linecap: round; stroke-dasharray: 5 7; opacity: .55; animation: flow 1.6s linear infinite; }
  .seed, .bud i { display: grid; place-items: center; }
  .seed { position: absolute; left: 132px; top: 0; width: 56px; height: 56px; border-radius: 17px; font-size: 27px; color: #fff; background: linear-gradient(145deg, var(--orange), color-mix(in srgb, var(--orange) 65%, #000)); box-shadow: 0 8px 24px rgba(var(--orange-rgb), .35); }
  .bud { position: absolute; top: 104px; width: 96px; margin-left: -48px; display: flex; flex-direction: column; align-items: center; gap: 6px; }
  .bud:nth-of-type(2) { left: 64px; } .bud:nth-of-type(3) { left: 160px; } .bud:nth-of-type(4) { left: 256px; }
  .bud i { width: 42px; height: 42px; border: 2px dashed color-mix(in srgb, var(--orange) 45%, transparent); border-radius: 13px; background: var(--bg-card); color: var(--orange); font-size: 19px; }
  .bud small { font: 600 11.5px var(--font-ui); color: var(--text-mute); white-space: nowrap; }
  @keyframes flow { to { stroke-dashoffset: -24; } }
  @media (prefers-reduced-motion: reduce) { .mv-sprout path { animation: none; } }
</style>
