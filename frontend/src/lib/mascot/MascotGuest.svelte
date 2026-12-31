<script lang="ts">
  import { onMount } from 'svelte'
  import MascotBody from './MascotBody.svelte'
  import MascotFigure from './MascotFigure.svelte'
  import type { MascotStage } from './mascot3d.svelte'
  import type { Actor, Friend } from './play'
  import type { TossView } from './toss'
  import { tumbler } from './tumble'
  import type { MascotItem } from './types'

  // Гість: персонаж зі скіном друга. З'являється за краєм сторінки, а рухає ним сценарій гри.
  let { friend, host, height, opacity, lift, above = false, onactor }: { friend: Friend; host: MascotItem; height: string; opacity: number; lift: number; above?: boolean; onactor: (a: Actor | null) => void } = $props()

  // Рух і поза — господаревого персонажа: за ними підбирається кадр, тож обидва одного зросту.
  const item: MascotItem = $derived({ ...host, id: 'guest', name: friend.name, file: '', cape: '', slim: friend.slim, yaw: 0 })
  let body = $state<HTMLElement | null>(null)
  let stage: MascotStage | null = null
  let v = $state.raw<TossView>({ x: 0, y: 0, angle: 0, squash: 0 })
  let dazed = $state(false)
  let entered = false
  const PATIENCE = 3 // стільки ударів терпить, перш ніж утекти
  let actor: Actor | null = null

  onMount(() => {
    const el = body, area = el?.parentElement
    if (!el || !area) return
    let hits = 0
    const upset = () => hits >= PATIENCE
    const t = tumbler({
      area, body: el, above,
      mirror: () => false,
      stance: () => stage?.stance(false) ?? null,
      ondraw: (next) => (v = next),
      onlimbs: (limbs) => stage?.limp(limbs, false),
      onpoke: () => {
        const my = ++hits
        stage?.hurt(); stage?.act('ouch')
        setTimeout(() => { if (my === hits && !upset()) stage?.act(null) }, 450)
      },
      onhit: () => { hits++; stage?.hurt() },
      ondazed: (on) => (dazed = on),
    })
    actor = { body: t, act: (m) => stage?.act(m), look: (dir) => stage?.face(dir ? dir * 1.2 : null), upset }
    return () => { t.dispose(); onactor(null) }
  })
  function ready(s: MascotStage | null) {
    stage = s
    if (s && actor && !entered) { entered = true; onactor(actor) }
  }
</script>

<div bind:this={body} class="guest" class:hidden={!v.head} class:above aria-hidden="true" style:height={height} style:opacity={opacity / 100} style:margin-bottom="{-lift}px">
  <MascotBody {v} {dazed} name={friend.name}>
    <MascotFigure {item} skin={friend.skin} cape={friend.cape} loose onstage={ready} />
  </MascotBody>
</div>

<style>
  .guest { position: absolute; left: 0; bottom: 0; z-index: 0; aspect-ratio: 1; max-width: 100%; pointer-events: none; }
  .above { z-index: 5; }
  .hidden { visibility: hidden; }
</style>
