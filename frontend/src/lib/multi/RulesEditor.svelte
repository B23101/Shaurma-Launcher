<script lang="ts">
  import './multi.css'
  import '../settings/settings.css'
  import StSelect from '../ui/StSelect.svelte'
  import ModePick from './ModePick.svelte'
  import ModeTree from './ModeTree.svelte'
  import { t } from '../i18n.svelte'
  import { formatBytes } from '../ui/format'
  import { CATEGORIES, categoryOf, inside, modeOf, modeTree, takenOf, withMode, type ModeNode } from './variantFiles'
  import type { InheritMode, InheritRules, VariantPreview } from '../types'

  let { rules = $bindable(), preview, otherLoader = false, onagain }: {
    rules: InheritRules
    preview: VariantPreview
    otherLoader?: boolean
    onagain?: (paths: string[]) => void
  } = $props()

  let open = $state<string | null>(null)
  let query = $state('')
  let opened = $state<Record<string, boolean>>({})
  // «Частинами» вибрано, але файли ще не позначено: інакше вибір одразу стрибнув би назад.
  // «Інші файли» завжди частинами: там тисячі файлів ігор і модів, усе разом майже ніколи не потрібне.
  let parts = $state<Record<string, boolean>>({})

  const info = (c: string) => preview.categories.find((x) => x.id === c) ?? { files: 0, bytes: 0 }
  const locked = (c: string) => otherLoader && (c === 'mods' || c === 'config')
  const filesOf = (c: string) => preview.files.filter((f) => categoryOf(f.path) === c)
  const taken = $derived(Object.fromEntries(CATEGORIES.map((c) => [c, takenOf(rules, preview, c)])))
  // Однаковий режим у всіх файлів — це він і є, різні — «Частинами».
  const uniform = $derived(Object.fromEntries(CATEGORIES.map((c) => {
    const files = filesOf(c)
    const first = files.length ? modeOf(rules, files[0], c) : rules.categories[c]?.mode ?? 'off'
    return [c, files.every((f) => modeOf(rules, f, c) === first) ? first : null]
  })) as Record<string, InheritMode | null>)
  const byParts = (c: string) => c === 'other' || !!parts[c] || uniform[c] === null
  const options = ['off', 'sync', 'once'].map((v) => ({ value: v, label: t(`multi.mode.${v}`) }))
  const tree = $derived(open ? modeTree(rules, filesOf(open), open, query) : [])

  function setMode(c: string, mode: InheritMode) {
    parts[c] = false
    rules.paths = (rules.paths ?? []).filter((p) => categoryOf(p.path) !== c)
    if (c === 'mods') rules.mods = []
    rules.categories = { ...rules.categories, [c]: { ...rules.categories[c], mode } }
  }

  function setParts(c: string, on: boolean) {
    if (on === byParts(c)) return
    if (on) { parts[c] = true; show(c); return }
    if (open === c) open = null
    // Знову все разом: режим той, що був у категорії, а якщо нічого не бралось — постійно.
    const was = rules.categories[c]?.mode ?? 'off'
    setMode(c, uniform[c] ?? (was === 'off' ? 'sync' : was))
  }

  function show(c: string | null) {
    open = c
    query = ''
    opened = {}
  }

  // Знайдене пошуком показується розгорнутим.
  const isOpen = (path: string) => opened[path] ?? !!query.trim()
  const leaves = (n: ModeNode): string[] => (n.dir ? n.children.flatMap(leaves) : [n.path])

  function pick(nodes: ModeNode[], mode: InheritMode) {
    const c = open
    if (!c) return
    const files = filesOf(c)
    let next = $state.snapshot(rules) as InheritRules
    // Під час пошуку тека діє лише на знайдене в ній.
    for (const n of nodes) for (const p of query.trim() ? leaves(n) : [n.path]) next = withMode(next, files, c, p, mode)
    rules = next
  }

  function hint(c: string): string {
    const x = taken[c]
    if (!x.files) return t('multi.filesInfo', { n: info(c).files, size: formatBytes(info(c).bytes) })
    const sync = x.files - x.once
    const text = t('multi.takenInfo', { n: x.files, total: info(c).files, size: formatBytes(x.bytes) })
    return x.once && sync ? `${text} · ${t('multi.takenSplit', { sync, once: x.once })}` : text
  }
</script>

{#each CATEGORIES as c (c)}
  {@const empty = info(c).files === 0}
  <div class="mv-cat">
    <div class="st-row" class:off={empty}>
      <div class="st-row-text">
        <div class="st-row-name">{t(`multi.cat.${c}`)}</div>
        <div class="st-row-hint">{locked(c) ? t('multi.otherLoader') : empty ? t('multi.nothing') : hint(c)}</div>
      </div>
      <div class="st-row-ctl">
        {#if !empty && !locked(c)}
          {#if !byParts(c)}
            <StSelect ariaLabel={t(`multi.cat.${c}`)} minWidth="140px" value={uniform[c] ?? 'off'} {options} onchange={(v) => setMode(c, v as InheritMode)} />
          {/if}
          {#if c !== 'other'}
            <span class="mv-seg" role="group" aria-label={t(`multi.cat.${c}`)}>
              <button type="button" class:on={!byParts(c)} aria-pressed={!byParts(c)} onclick={() => setParts(c, false)}>{t('multi.whole')}</button>
              <button type="button" class:on={byParts(c)} aria-pressed={byParts(c)} onclick={() => setParts(c, true)}>{t('multi.parts')}</button>
            </span>
          {/if}
          <button type="button" class="btn btn-ghost btn-sm" aria-expanded={open === c} onclick={() => show(open === c ? null : c)}>
            {t(c === 'other' ? 'multi.pick' : 'multi.pickFiles')} <i class="ti {open === c ? 'ti-chevron-up' : 'ti-chevron-down'}"></i>
          </button>
        {/if}
      </div>
    </div>
    {#if open === c && !locked(c)}
      <div class="mv-line">
        <input class="st-input mv-search" placeholder={t('multi.search')} aria-label={t('multi.search')} bind:value={query} />
        <span>{t(query.trim() ? 'multi.found' : 'multi.all')}</span>
        <ModePick value={tree.length && tree.every((n) => n.mode === tree[0].mode) ? tree[0].mode : null} label={t('multi.all')} onchange={(m) => pick(tree, m)} />
      </div>
      <div class="mv-list">
        <ModeTree nodes={tree} {isOpen} onmode={(n, m) => pick([n], m)} onopen={(p) => (opened[p] = !isOpen(p))}
                  onagain={onagain ? (n) => onagain(filesOf(c).filter((f) => inside(f.path, n.path) && modeOf(rules, f, c) === 'once').map((f) => f.path)) : undefined} />
      </div>
    {/if}
  </div>
{/each}
