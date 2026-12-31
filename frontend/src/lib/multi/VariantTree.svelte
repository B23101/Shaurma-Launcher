<script lang="ts" module>
  /** Варіант, якого ще немає: на дереві він пунктирний. */
  export interface DraftVariant { label: string; parent: string; once: boolean; loader: string; mcVersion: string }
</script>

<script lang="ts">
  import './multi.css'
  import Portal from '../ui/Portal.svelte'
  import { t } from '../i18n.svelte'
  import { variantLabel as label } from './variantSel'
  import type { MultiView, VariantInfo } from '../types'

  let { view, current = '', draft = null, onpick, oncreate }: {
    view: MultiView
    /** Підсвічений вузол. */
    current?: string
    draft?: DraftVariant | null
    onpick?: (id: string) => void
    oncreate?: (id: string) => void
  } = $props()

  const DRAFT = '*draft'

  // Граф того самого вигляду, що й залежності модів: основа згори, спадкоємці під нею.
  const R = 26
  const PITCH = 132
  const ROW = 132
  const PAD = 24

  type TNode = { v: VariantInfo; x: number; y: number; color: string }
  type TEdge = { from: TNode; to: TNode; once: boolean }

  function colorOf(v: VariantInfo): string {
    if (v.root) return 'var(--orange)'
    let h = 0
    for (let i = 0; i < v.id.length; i++) h = (h * 31 + v.id.charCodeAt(i)) >>> 0
    return `hsl(${h % 360} 60% 62%)`
  }

  let canvasW = $state(0)

  const variants = $derived<VariantInfo[]>(draft
    ? [...view.variants, { id: DRAFT, name: '', label: draft.label, root: false, running: false, launchInherit: false, canRollback: false,
        parent: draft.once ? '' : draft.parent, copiedFrom: draft.once ? draft.parent : '', loader: draft.loader, mcVersion: draft.mcVersion }]
    : view.variants)

  const model = $derived.by(() => {
    const nodes: TNode[] = []
    const edges: TEdge[] = []
    let col = 0
    let depthMax = 0
    const ids = new Set(variants.map((v) => v.id))
    // Варіант без основи все одно належить головній збірці — висить під нею без лінії.
    const up = (v: VariantInfo) => (v.root ? '' : [v.parent, v.copiedFrom].find((x) => x && ids.has(x)) || view.root)
    const linked = (v: VariantInfo) => !!(v.parent || v.copiedFrom)
    const seen = new Set<string>()
    const place = (v: VariantInfo, depth: number): TNode => {
      seen.add(v.id)
      depthMax = Math.max(depthMax, depth)
      const kids = variants.filter((k) => up(k) === v.id && !seen.has(k.id)).map((k) => place(k, depth + 1))
      const x = kids.length ? (kids[0].x + kids[kids.length - 1].x) / 2 : col++ * PITCH
      const n: TNode = { v, x, y: PAD + R + depth * ROW, color: colorOf(v) }
      nodes.push(n)
      for (const k of kids) if (linked(k.v)) edges.push({ from: n, to: k, once: !k.v.parent })
      return n
    }
    for (const v of variants) if (!seen.has(v.id) && !up(v)) place(v, 0)
    const span = Math.max(0, col - 1) * PITCH
    const W = Math.max(span + PITCH + PAD * 2, canvasW)
    const shift = (W - span) / 2
    for (const n of nodes) n.x += shift
    return { nodes, edges, W, H: nodes.length ? PAD * 2 + R * 2 + depthMax * ROW + 44 : 0 }
  })

  function pathOf(e: TEdge): string {
    const x1 = e.from.x, y1 = e.from.y + R + 48, x2 = e.to.x, y2 = e.to.y - R
    const dy = Math.max(20, (y2 - y1) * 0.6)
    return `M ${x1} ${y1} C ${x1} ${y1 + dy}, ${x2} ${y2 - dy}, ${x2} ${y2}`
  }

  const takes = (v: VariantInfo, mode: 'sync' | 'once') =>
    Object.entries(v.modes ?? {}).filter(([, m]) => m === mode).map(([c]) => t(`multi.cat.${c}`))

  let hover = $state<TNode | null>(null)
  let tipPos = $state({ x: 0, y: 0 })
  const TIP_W = 270

  function enter(n: TNode, ev: Event) {
    const r = (ev.currentTarget as HTMLElement).getBoundingClientRect()
    let x = r.right + 12
    if (x + TIP_W > window.innerWidth - 8) x = Math.max(8, r.left - TIP_W - 12)
    tipPos = { x, y: Math.max(8, Math.min(r.top - 8, window.innerHeight - 190)) }
    hover = n
  }
  const leave = () => (hover = null)
  const lit = (e: TEdge) => !!hover && (e.from.v.id === hover.v.id || e.to.v.id === hover.v.id)

  let canvasEl = $state<HTMLElement | undefined>()
  let pan: { x: number; y: number; sl: number; st: number } | null = null
  function panStart(ev: PointerEvent) {
    if (ev.button !== 0 || !canvasEl || (ev.target as HTMLElement).closest('button')) return
    pan = { x: ev.clientX, y: ev.clientY, sl: canvasEl.scrollLeft, st: canvasEl.scrollTop }
    canvasEl.setPointerCapture(ev.pointerId)
  }
  function panMove(ev: PointerEvent) {
    if (!pan || !canvasEl) return
    canvasEl.scrollLeft = pan.sl - (ev.clientX - pan.x)
    canvasEl.scrollTop = pan.st - (ev.clientY - pan.y)
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="mvg-canvas" bind:this={canvasEl} bind:clientWidth={canvasW}
     onpointerdown={panStart} onpointermove={panMove} onpointerup={() => (pan = null)} onpointercancel={() => (pan = null)}>
  <div class="mvg-stage" style="width:{model.W}px;height:{model.H}px">
    <svg width={model.W} height={model.H} aria-hidden="true">
      {#each model.edges as e (e.from.v.id + '>' + e.to.v.id)}
        <path d={pathOf(e)} fill="none" stroke={e.to.color} class="mvg-edge"
              class:once={e.once} class:on={lit(e)} class:dim={hover ? !lit(e) : false} />
      {/each}
    </svg>
    {#each model.nodes as n (n.v.id)}
      {@const isDraft = n.v.id === DRAFT}
      <div class="mvg-item" class:draft={isDraft} class:cur={n.v.id === current} style="left:{n.x}px;top:{n.y - R}px;--c:{n.color}">
        {#if isDraft}
          <span class="mvg-node">{(n.v.label || '+').charAt(0).toUpperCase()}</span>
        {:else}
          <button type="button" class="mvg-node" disabled={!onpick} onclick={() => onpick?.(n.v.id)} aria-label={label(n.v)} aria-current={n.v.id === current}
                  onmouseenter={(ev) => enter(n, ev)} onmouseleave={leave} onfocus={(ev) => enter(n, ev)} onblur={leave}>
            <span>{label(n.v).charAt(0).toUpperCase()}</span>
            {#if n.v.conflicts?.length || n.v.problems?.some((p) => p.kind !== 'skipped')}<i class="ti ti-alert-triangle mvg-badge"></i>{/if}
          </button>
          {#if oncreate}
            <button type="button" class="mvg-add" aria-label={t('multi.createFrom')} title={t('multi.createFrom')} onclick={() => oncreate(n.v.id)}><i class="ti ti-plus"></i></button>
          {/if}
        {/if}
        <strong>{isDraft ? n.v.label || t('multi.newVariant') : label(n.v)}</strong>
        <small>{n.v.loader} · {n.v.mcVersion}</small>
      </div>
    {/each}
  </div>
</div>
{#if model.edges.length}
  <div class="mvg-legend">
    {#if model.edges.some((e) => !e.once)}<span><i class="mvg-ln"></i>{t('multi.legend.sync')}</span>{/if}
    {#if model.edges.some((e) => e.once)}<span><i class="mvg-ln once"></i>{t('multi.legend.once')}</span>{/if}
  </div>
{/if}

{#if hover}
  <Portal>
    <div class="mvg-tip" role="tooltip" style="left:{tipPos.x}px;top:{tipPos.y}px;width:{TIP_W}px;--c:{hover.color}">
      <strong>{label(hover.v)}</strong>
      <small>{hover.v.loader} · {hover.v.mcVersion}</small>
      {#if takes(hover.v, 'sync').length}<p><b>{t('multi.mode.sync')}:</b> {takes(hover.v, 'sync').join(', ')}</p>{/if}
      {#if takes(hover.v, 'once').length}<p><b>{t('multi.mode.once')}:</b> {takes(hover.v, 'once').join(', ')}</p>{/if}
      {#if hover.v.launchInherit}<p>{t('multi.launchParams')}</p>{/if}
      {#if hover.v.conflicts?.length}<p class="mv-warn">{t('multi.conflicts', { n: hover.v.conflicts.length })}</p>{/if}
    </div>
  </Portal>
{/if}
