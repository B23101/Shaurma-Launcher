<script lang="ts">
  import { onMount } from 'svelte'
  import StSelect from '../ui/StSelect.svelte'
  import CloudSelection from './CloudSelection.svelte'
  import ConnectPrompt from './ConnectPrompt.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { formatBytes } from '../ui/format'
  import { cloud, hasCloudAccount, refreshCloudStatus, type CloudTarget } from './cloudStore.svelte'
  import { FILE_GROUPS, groupOf, type Totals } from './selection'
  import { variantLabel } from '../multi/variantSel'
  import type { CloudPushRequest, CloudState, VariantInfo } from '../types'

  let {
    target, onfail, onsent, onreview, onlinked,
  }: {
    target: CloudTarget
    /** Вміст збірки не прочитався. */
    onfail: () => void
    /** Відправлення пішло у фон. */
    onsent: () => void
    /** На Диску є новіша версія: перейти до її огляду. */
    onreview: () => void
    /** Акаунт підключили просто тут, а збірка з ним уже пов'язана. */
    onlinked: () => void
  } = $props()

  let ready = $state(false)
  let account = $state('')
  let free = $state<number | null>(null)
  let sending = $state(false)
  let newer = $state('')
  let linked = $state(false)
  let lostEmail = $state('')
  let sameName = $state(false)
  // Мультизбірка: головна та її варіанти, кожен зі своїм вибором файлів.
  let variants = $state<VariantInfo[]>([])
  let withVariants = $state<string[]>([])
  let shown = $state('')
  // Якщо відкрито сам варіант — назва його головної збірки.
  let variantOf = $state('')
  let grouped = $state(false)
  let sums = $state<Record<string, { totals: Totals; nothing: boolean }>>({})
  let picks = $state<Record<string, CloudSelection | undefined>>({})
  let askedToConnect = false

  const members = $derived([target.id, ...withVariants])
  const waiting = $derived(members.some((id) => !sums[id]))
  const nothing = $derived(members.some((id) => sums[id]?.nothing))
  const total = $derived(members.reduce((s, id) => ({
    files: s.files + (sums[id]?.totals.files ?? 0),
    bytes: s.bytes + (sums[id]?.totals.bytes ?? 0),
    uncounted: s.uncounted || !!sums[id]?.totals.uncounted,
  }), { files: 0, bytes: 0, uncounted: false }))

  // Розділи, які варіанти беруть від основної, а її саму відправляють без них.
  const orphaned = $derived.by(() => {
    if (waiting) return []
    const tops = (id: string) => new Set((picks[id]?.request().included ?? []).map((p) => p.split('/')[0]))
    const main = tops(target.id)
    const heirs = variants.filter((v) => v.parent && withVariants.includes(v.id))
    return FILE_GROUPS.filter((g) => heirs.some((v) => [...tops(v.id)].some((p) => groupOf(p) === g)) && ![...main].some((p) => groupOf(p) === g))
  })

  function mainState(state: CloudState | null) {
    linked = !!state?.linked
    grouped = !!state?.grouped
    lostEmail = state?.lostEmail ?? ''
    if (linked && askedToConnect) { onlinked(); return }
    if (!linked && !lostEmail) void lookForTwin()
    if (state?.linked) {
      account = state.account ?? account
      if (state.update) newer = state.update.deviceName || t('cloud.otherDevice')
    }
    void loadQuota()
  }

  // Копія з такою самою назвою вже в хмарі: гравець має знати, що вона не оновиться.
  async function lookForTwin() {
    try {
      const list = (await App.CloudList(account)) ?? []
      sameName = list.some((e) => e.name === target.name && !e.localId)
    } catch { sameName = false }
  }

  async function loadVariants() {
    if (target.kind !== 'pack') return
    try {
      const view = await App.GetMultiBuild(target.id)
      if (view.variants.length < 2) return
      if (view.root !== target.id) {
        variantOf = view.name
        return
      }
      variants = view.variants.filter((v) => !v.root)
      withVariants = variants.map((v) => v.id)
    } catch { variants = [] }
  }

  // Основа йде раніше за тих, хто від неї залежить: інакше зв'язок не запишеться.
  function parentsFirst(ids: string[]): string[] {
    const depth = (id: string): number => {
      const v = variants.find((x) => x.id === id)
      return v?.parent ? 1 + depth(v.parent) : 0
    }
    return [...ids].sort((a, b) => depth(a) - depth(b))
  }

  function toggleVariant(id: string) {
    withVariants = withVariants.includes(id) ? withVariants.filter((x) => x !== id) : [...withVariants, id]
    if (!withVariants.includes(id)) {
      delete sums[id]
      if (shown === id) shown = target.id
    } else shown = id
  }

  async function loadQuota() {
    free = null
    try {
      const q = await App.CloudQuota(account)
      if (q.limit > 0) free = Math.max(0, q.limit - q.used)
    } catch { }
  }

  let started = false
  $effect(() => {
    if (!hasCloudAccount() || started) return
    started = true
    account = cloud.status!.active
    shown = target.id
    ready = true
    void loadVariants()
  })

  onMount(() => {
    void refreshCloudStatus().then(() => { askedToConnect = !hasCloudAccount() })
  })

  async function send(force = false) {
    sending = true
    try {
      const list: CloudPushRequest[] = [{ ...picks[target.id]!.request(), account, force }]
      for (const id of parentsFirst(withVariants)) list.push({ ...picks[id]!.request(), account, force: false, together: true })
      await App.CloudPushStart(list)
      toast(t('cloud.started'), 'info')
      onsent()
    } catch (e: any) {
      toast(String(e?.message ?? e), 'error', 8000)
      sending = false
    }
  }
</script>

<div>
  {#if !hasCloudAccount()}
    <ConnectPrompt />
  {:else if ready}
    {#if newer}
      <div class="newer" role="alert">
        <span><i class="ti ti-alert-circle"></i> {t('cloud.newerOnDisk', { device: newer })}</span>
        <button class="btn btn-primary btn-sm" onclick={onreview}>{t('cloud.mergeFirst')}</button>
        <button class="btn btn-ghost btn-sm" disabled={sending} onclick={() => send(true)}>{t('cloud.sendAnyway')}</button>
      </div>
    {/if}
    {#if (cloud.status?.accounts.length ?? 0) > 1}
      <div class="account">
        <span>{t('cloud.account')}</span>
        <StSelect ariaLabel={t('cloud.account')} value={account}
                  options={cloud.status!.accounts.map((a) => ({ value: a.id, label: a.email }))}
                  onchange={(v) => { account = v; void loadQuota() }} />
      </div>
    {/if}

    {#if lostEmail}<p class="keep warn" role="alert">{t('cloud.lost', { email: lostEmail })}</p>
    {:else if sameName}<p class="keep warn">{t('cloud.sameName', { name: target.name })}</p>
    {:else if linked}<p class="keep">{t('cloud.keepUnselected')}</p>{/if}
    {#if variantOf}<p class="keep">{grouped ? t('cloud.variantGrouped', { name: variantOf }) : t('cloud.variantAlone', { name: variantOf })}</p>{/if}
    {#if variants.length}
      <p class="keep">{t('cloud.withVariants')}</p>
      <div class="members">
        {#each [{ id: target.id, label: t('multi.main'), main: true }, ...variants.map((v) => ({ id: v.id, label: variantLabel(v), main: false }))] as v (v.id)}
          {@const on = v.main || withVariants.includes(v.id)}
          <div class="member" class:on={shown === v.id} class:off={!on}>
            <input type="checkbox" checked={on} disabled={v.main} aria-label={v.label} onchange={() => toggleVariant(v.id)} />
            <button type="button" disabled={!on} aria-pressed={shown === v.id} onclick={() => (shown = v.id)}>
              <b>{v.label}</b>
              <small>{!on ? '—' : sums[v.id] ? formatBytes(sums[v.id].totals.bytes) + (sums[v.id].totals.uncounted ? '+' : '') : '…'}</small>
            </button>
          </div>
        {/each}
      </div>
    {/if}
    {#if orphaned.length}<p class="keep warn" role="alert">{t('cloud.orphaned', { what: orphaned.map((g) => t('cloud.group.' + g)).join(', ') })}</p>{/if}
    {#if variants.length}<p class="keep">{t(variants.find((v) => v.id === shown)?.parent ? 'cloud.variantFiles' : 'cloud.mainFiles')}</p>{/if}
    {#each members as id (id)}
      <div hidden={shown !== id}>
        <CloudSelection bind:this={picks[id]} kind={target.kind} {id}
                        onsum={(totals, none) => (sums[id] = { totals, nothing: none })}
                        onstate={id === target.id ? mainState : undefined} {onfail} />
      </div>
    {/each}
  {/if}

    {#if hasCloudAccount() && ready}
    <div class="create-footer">
      <span class="sum">
        {t('cloud.selected', { n: total.uncounted ? `${total.files}+` : total.files, size: formatBytes(total.bytes) })}
        {#if free !== null} · {t('cloud.free', { size: formatBytes(free) })}{/if}
      </span>
      <button class="btn btn-primary" onclick={() => send(false)} disabled={waiting || nothing || sending}><i class="ti ti-cloud-upload"></i> {t('cloud.sendUp')}</button>
    </div>
    {/if}
</div>

<style>
  .create-footer { margin-top: 18px; }
  .keep { margin: 0 0 10px; font-size: 12px; color: var(--text-mute); }
  .keep.warn { color: var(--yellow, #eab308); }
  .members { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
  .member { display: flex; align-items: center; gap: 9px; padding-left: 11px; border: 1px solid var(--border); border-radius: 12px; background: var(--bg-card); }
  .member.on { border-color: var(--orange); background: rgba(var(--orange-rgb), .1); }
  .member.off { opacity: .55; }
  .member button { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; padding: 8px 14px 8px 0; border: 0; background: none; color: var(--text); font: inherit; cursor: pointer; }
  .member button:disabled { cursor: default; }
  .member b { font-size: 13px; }
  .member small { font-size: 11.5px; color: var(--text-mute); font-variant-numeric: tabular-nums; }
  .account { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 10px; font-size: 13px; }
  .newer {
    display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 10px; padding: 10px 12px; border-radius: 12px; font-size: 12.5px;
    background: rgba(234, 179, 8, .08); border: 1px solid rgba(234, 179, 8, .25);
  }
  .newer span { flex: 1; min-width: 200px; }
  .sum { margin-right: auto; font-size: 12px; color: var(--text-mute); }
</style>
