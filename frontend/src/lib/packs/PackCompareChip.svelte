<script lang="ts">
  import CompareChip from '../ui/CompareChip.svelte'
  import { packAsset } from './packAssets.svelte'
  import type { ModComparePack } from '../types'

  let {
    pack = null as null | ModComparePack,
    label = '',
    clickable = true,
    onclick = () => {},
  }: {
    pack?: null | ModComparePack
    label?: string
    clickable?: boolean
    onclick?: () => void
  } = $props()

  const src = $derived(pack ? packAsset(pack.iconUrl) : undefined)
</script>

<CompareChip
  {label}
  {clickable}
  {onclick}
  name={pack?.name ?? ''}
  meta={pack ? `${pack.loader} · ${pack.mcVersion}` : ''}
  src={src}
  ti={pack?.icon ?? ''}
  color={pack?.color ?? ''}
  empty={!pack}
/>
