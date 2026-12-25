<script lang="ts">
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { onMount } from 'svelte'
  import ExportTreeNode, { type ExportTreeNodeData } from '../packs/ExportTreeNode.svelte'
  import GroupBox from './GroupBox.svelte'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import { FILE_GROUPS, GROUP_ICONS, combine, groupOf, makeNodes, setNodes, syncChecks, type GroupId, type Totals } from './selection'
  import type { CloudKind, CloudPushRequest, CloudState } from '../types'

  // Що відправити з однієї збірки чи сервера. Кожен учасник мультизбірки має свій вибір.
  let {
    kind, id, onsum, onstate, onfail,
  }: {
    kind: CloudKind
    id: string
    /** Підсумок вибору після кожної зміни; nothing — відправляти нема чого. */
    onsum: (totals: Totals, nothing: boolean) => void
    onstate?: (state: CloudState | null, defaults: boolean) => void
    onfail: () => void
  } = $props()

  let loading = $state(true)
  let tree = $state<ExportTreeNodeData[]>([])
  let included = $state<string[]>([])
  let excluded = $state<string[]>([])
  let look = $state(true)
  let settings = $state(true)
  let totals = $state<Totals>({ files: 0, bytes: 0, uncounted: false })
  let open = $state<Partial<Record<GroupId, boolean>>>({})

  const groups = $derived(
    FILE_GROUPS.map((g) => ({ id: g, nodes: tree.filter((n) => groupOf(n.path) === g) })).filter((g) => g.nodes.length > 0),
  )
  $effect(() => {
    if (!loading) onsum(totals, !look && !settings && totals.files === 0 && !totals.uncounted)
  })

  export function request(): Pick<CloudPushRequest, 'kind' | 'id' | 'included' | 'excluded' | 'look' | 'settings'> {
    return { kind, id, included: [...included], excluded: [...excluded], look, settings }
  }

  const sync = () => { totals = syncChecks(tree, included, excluded) }

  async function loadFolder(node: ExportTreeNodeData, resync = true) {
    if (node.loadingChildren || !node.hasUnloadedChildren) return
    node.loadingChildren = true
    try {
      node.children = makeNodes((await App.CloudScanFolder(kind, id, node.path)) ?? [])
      node.hasUnloadedChildren = false
      if (resync) sync()
    } catch (e: any) {
      node.collapsed = true
      toast(String(e?.message ?? e), 'error')
    } finally {
      node.loadingChildren = false
    }
  }

  // Теки вибраного довантажуються у тлі, щоб унизу був справжній розмір, а не «3 теки».
  async function measure() {
    let budget = 400
    const queue = tree.filter((n) => n.type === 'directory' && groupOf(n.path) !== 'worlds' && n.state !== 'unchecked')
    // Теки читаються пачками, а розмір перераховується раз на пачку.
    while (queue.length && budget > 0) {
      const batch = queue.splice(0, Math.min(16, budget))
      budget -= batch.length
      await Promise.all(batch.map((node) => loadFolder(node, false)))
      sync()
      for (const node of batch) queue.push(...node.children.filter((c) => c.type === 'directory' && c.state !== 'unchecked'))
    }
  }

  async function load() {
    try {
      const [entries, state] = await Promise.all([
        App.CloudScanFolder(kind, id, ''),
        App.CloudCheck(kind, id, false).catch(() => null as CloudState | null),
      ])
      tree = makeNodes(entries ?? [])
      if (state?.linked) {
        included = [...(state.included ?? [])]
        excluded = [...(state.excluded ?? [])]
        look = state.look
        settings = state.settings
      } else {
        included = tree.filter((n) => n.defaultSelected).map((n) => n.path)
      }
      sync()
      loading = false
      onstate?.(state, !state?.linked)
      void measure()
    } catch (e: any) {
      toast(String(e?.message ?? e), 'error', 6000)
      onfail()
    }
  }

  onMount(() => { void load() })

  function toggleNode(node: ExportTreeNodeData) {
    ;({ included, excluded } = setNodes([node], node.state !== 'checked', included, excluded))
    sync()
  }

  function toggleGroup(nodes: ExportTreeNodeData[]) {
    const on = combine(nodes.map((n) => n.state)) !== 'checked'
    ;({ included, excluded } = setNodes(nodes, on, included, excluded))
    sync()
    if (on) void measure()
  }

</script>

{#if loading}
  <SkeletonRows count={6} height={48} icon={24} />
{:else}
  <ul class="groups">
    {#each [{ id: 'look' as const, on: look, flip: () => (look = !look) }, { id: 'settings' as const, on: settings, flip: () => (settings = !settings) }] as g (g.id)}
      <li>
        <div class="group">
          <GroupBox state={g.on ? 'checked' : 'unchecked'} label={t('cloud.group.' + g.id)} onclick={g.flip} />
          <button type="button" class="g-main" onclick={g.flip}>
            <i class="ti {GROUP_ICONS[g.id]}"></i>
            <span><b>{t('cloud.group.' + g.id)}</b><small>{t('cloud.group.' + g.id + 'Hint')}</small></span>
          </button>
        </div>
      </li>
    {/each}
    {#each groups as g (g.id)}
      <li>
        <div class="group">
          <GroupBox state={combine(g.nodes.map((n) => n.state))} label={t('cloud.group.' + g.id)} onclick={() => toggleGroup(g.nodes)} />
          <button type="button" class="g-main" onclick={() => (open[g.id] = !open[g.id])} aria-expanded={!!open[g.id]}>
            <i class="ti {GROUP_ICONS[g.id]}"></i>
            <span><b>{t('cloud.group.' + g.id)}</b><small>{g.nodes.map((n) => n.path).join(', ')}</small></span>
            <i class="ti ti-chevron-right chev" class:turned={open[g.id]}></i>
          </button>
        </div>
        {#if open[g.id]}
          <div class="tree">
            {#each g.nodes as node (node.path)}
              <ExportTreeNode {node} onToggle={toggleNode} onExpand={loadFolder} />
            {/each}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .wait { display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 30px 10px; font-size: 13px; color: var(--text-mute); }
  .groups { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .groups li { border: 1px solid var(--border); border-radius: 12px; background: var(--bg-card); }
  .group { display: flex; align-items: center; gap: 10px; padding: 0 0 0 12px; }
  .g-main {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 10px; padding: 9px 12px 9px 0; border: 0; background: none;
    color: var(--text); font: inherit; text-align: left; cursor: pointer;
  }
  .g-main > i { font-size: 18px; color: var(--text-mute); }
  .g-main span { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .g-main b { font-size: 13px; }
  .g-main small { font-size: 11.5px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chev { transition: transform .18s; }
  .chev.turned { transform: rotate(90deg); }
  .tree { border-top: 1px solid var(--border); padding: 6px 10px; max-height: 240px; overflow-y: auto; }
</style>
