<script lang="ts">
  import './multi.css'
  import '../settings/settings.css'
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
  const ICONS: Record<string, string> = { mods: 'ti-puzzle', shaderpacks: 'ti-brush', resourcepacks: 'ti-photo', config: 'ti-settings', other: 'ti-files' }

  const info = (c: string) => preview.categories.find((x) => x.id === c) ?? { files: 0, bytes: 0 }
  const locked = (c: string) => otherLoader && (c === 'mods' || c === 'config')
  const filesOf = (c: string) => preview.files.filter((f) => categoryOf(f.path) === c)
  const taken = $derived(Object.fromEntries(CATEGORIES.map((c) => [c, takenOf(rules, preview, c)])))
  // Однаковий режим у всіх файлів — це він і є, різні — «Частково».
  const uniform = $derived(Object.fromEntries(CATEGORIES.map((c) => {
    const files = filesOf(c)
    const first = files.length ? modeOf(rules, files[0], c) : rules.categories[c]?.mode ?? 'off'
    return [c, files.every((f) => modeOf(rules, f, c) === first) ? first : null]
  })) as Record<string, InheritMode | null>)
  const tree = $derived(open ? modeTree(rules, filesOf(open), open, query) : [])

  function setMode(c: string, mode: InheritMode) {
    rules.paths = (rules.paths ?? []).filter((p) => categoryOf(p.path) !== c)
    if (c === 'mods') rules.mods = []
    rules.categories = { ...rules.categories, [c]: { ...rules.categories[c], mode } }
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
  {@const off = info(c).files === 0 || locked(c)}
  <div class="mv-cat" class:open={open === c && !off}>
    <div class="mv-cat-row" class:off>
      <button type="button" class="mv-cat-main" disabled={off} aria-expanded={off ? undefined : open === c} onclick={() => show(open === c ? null : c)}>
        <i class="ti ti-chevron-right mv-cat-arrow"></i>
        <span class="mv-cat-ic"><i class="ti {ICONS[c]}"></i></span>
        <span class="mv-cat-text">
          <b>{t(`multi.cat.${c}`)}</b>
          <small>{locked(c) ? t('multi.otherLoader') : off ? t('multi.nothing') : hint(c)}</small>
        </span>
      </button>
      {#if !off}
        {#if uniform[c] === null}<span class="mv-cat-mixed">{t('multi.partly')}</span>{/if}
        <!-- Серед інших файлів — тисячі файлів гри й модів: разом вони не беруться, лише вибрані. -->
        {#if c !== 'other'}<ModePick value={uniform[c]} label={t(`multi.cat.${c}`)} wide onchange={(m) => setMode(c, m)} />{/if}
      {/if}
    </div>
    {#if open === c && !off}
      <div class="mv-line">
        <input class="st-input mv-search" placeholder={t('multi.search')} aria-label={t('multi.search')} bind:value={query} />
        {#if query.trim() || c === 'other'}
          <span>{t(query.trim() ? 'multi.found' : 'multi.all')}</span>
          <ModePick value={tree.length && tree.every((n) => n.mode === tree[0].mode) ? tree[0].mode : null} label={t('multi.all')} onchange={(m) => pick(tree, m)} />
        {/if}
      </div>
      <div class="mv-list">
        <ModeTree nodes={tree} packId={rules.parent} {isOpen} onmode={(n, m) => pick([n], m)} onopen={(p) => (opened[p] = !isOpen(p))}
                  onagain={onagain ? (n) => onagain(filesOf(c).filter((f) => inside(f.path, n.path) && modeOf(rules, f, c) === 'once').map((f) => f.path)) : undefined} />
      </div>
    {/if}
  </div>
{/each}
