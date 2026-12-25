<script lang="ts">
  import { untrack } from 'svelte'
  import MascotFigure from './MascotFigure.svelte'
  import type { MascotStage } from './mascot3d.svelte'
  import { pickMascot } from './types'
  import { loadMascots, mascots } from './mascots.svelte'
  import { tossable, type TossView } from './toss'
  import MascotBody from './MascotBody.svelte'
  import MascotGuest from './MascotGuest.svelte'
  import MascotBoard from './MascotBoard.svelte'
  import { callFriend, playTogether, type Actor, type Board, type Friend } from './play'
  import { tumbler, type Tumbler } from './tumble'
  import { fly, prey, temptation, theft, tileOf } from './theft.svelte'
  import { toast } from '../ui/toast.svelte'
  import { t as t9n } from '../i18n.svelte'

  loadMascots()
  // Число тримається, доки сторінку відкрито: «щоразу інший» не міняється від кожної правки.
  const opened = Math.random()
  const item = $derived(pickMascot(mascots.view, opened))
  const id = $derived(item?.id)
  const s = $derived(mascots.view?.settings)
  let failed = $state('')
  let body = $state<HTMLElement | null>(null)
  let stage: MascotStage | null = null
  let v = $state.raw<TossView>({ x: 0, y: 0, angle: 0, squash: 0 })

  let man: Tumbler | null = null
  let dazed = $state(false)
  let loot = $state<{ icon: string; color: string; name: string } | null>(null)
  let pocket = $state({ x: 0, up: 0, unit: 1 })

  $effect(() => {
    void id; void s?.side; void s?.size; void s?.offsetX; void s?.offsetY; void s?.flip
    const el = body, area = el?.parentElement
    if (!el || !area) return
    const person = untrack(() => item?.kind === 'character')
    untrack(() => { failed = ''; v = { x: 0, y: 0, angle: 0, squash: 0 }; stage?.act(null); stage?.face(null) })
    if (!person) return tossable({
      area, body: el,
      girth: () => (item?.kind === 'image' ? el.offsetWidth / (el.offsetHeight || 1) : 0.5),
      ondraw: (next) => (v = next),
      onact: (act) => stage?.act(act),
    })
    const mirror = () => !!s?.flip
    const t = man = tumbler({
      area, body: el, mirror,
      stance: () => stage?.stance(mirror()) ?? null,
      ondraw: (next) => (v = next),
      onlimbs: (limbs) => stage?.limp(limbs, mirror()),
      onpoke: () => void poked(area),
      onhit: () => { stage?.hurt(); void giveBack(area) },
      ondazed: (on) => (dazed = on),
    })
    const calm = temptation(() => {
      if (guest || calling || !t.free() || !stage?.stance(mirror())) return false
      const rob = () => { const tile = prey(area); if (tile) void steal(area, t, tile); return !!tile }
      if (Math.random() < 0.5 && rob()) return true
      calling = true
      callFriend().then((f) => { if (man === t && t.free()) { if (f) guest = f; else rob() } }).finally(() => (calling = false))
      return true
    })
    return () => { calm(); doing++; t.dispose(); man = null; loot = null; guest = null; board = null; theft.id = '' }
  })

  let guest = $state.raw<Friend | null>(null)
  let calling = false
  let board = $state.raw<Board | null>(null)
  async function host(visitor: Actor) {
    const t = man, area = body?.parentElement
    if (!t || !area) { guest = null; return }
    const my = ++doing, came = guest
    const me: Actor = {
      body: t, act: (m) => stage?.act(m),
      look: (dir) => stage?.face(dir ? dir * 1.2 * (s?.flip ? -1 : 1) : null),
    }
    const home = t.at()?.x ?? 0
    // Клацання по господареві перебиває лише його позу, гра триває.
    await playTogether(me, visitor, area.clientWidth, home, () => man === t && guest === came, (b) => (board = b))
    if (guest === came) guest = null
    if (my === doing) { me.act(null); me.look(0) }
  }

  const hip = (t: Tumbler) => { const p = t.at(); return p && { x: p.x + pocketSide() * p.unit, y: p.y - 0.72 * p.unit } }
  // Права кишеня на екрані: зліва, а віддзеркалена — справа.
  const pocketSide = () => -0.2 * Math.cos(item?.yaw ?? 0) * (s?.flip ? -1 : 1)
  // Кожна нова дія перериває попередню: стара бачить, що номер змінився, і зупиняється.
  let doing = 0
  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

  async function steal(area: HTMLElement, t: Tumbler, tile: HTMLElement) {
    const packId = tile.dataset.packId!, home = t.at()?.x ?? 0
    const my = ++doing
    const go = async (to: number) => {
      stage?.act('walk')
      stage?.face((to > (t.at()?.x ?? 0) ? 1.2 : -1.2) * (s?.flip ? -1 : 1))
      const ok = await t.walk(to)
      if (my !== doing) { stage?.face(null); return false }
      stage?.face(null)
      stage?.act(null)
      return ok
    }
    const box = tile.getBoundingClientRect(), a = area.getBoundingClientRect()
    if (!(await go(((box.left + box.width / 2 - a.left) * area.offsetWidth) / a.width))) return
    stage?.act('reach')
    await sleep(500)
    // Поки він ішов, збірку могли запустити, перетягнути чи навести на неї курсор.
    if (my !== doing) return
    if (man !== t || !t.free() || !tile.isConnected || tile.matches('.running, .drag-src, :hover, :focus-within') || tile.querySelector('.it-sub.live')) { stage?.act(null); return }
    const p = hip(t)
    if (!p) { stage?.act(null); return }
    const name = tile.querySelector('.it-name')?.textContent?.trim() ?? ''
    const ic = tile.querySelector<HTMLElement>('.it-ic')
    const flight = fly(area, tile, p, false)
    theft.id = packId
    await sleep(350)
    if (my === doing && theft.id === packId) stage?.act('pocket')
    await flight
    if (man !== t || theft.id !== packId) return
    const st = stage?.stance(!!s?.flip)
    if (st) pocket = { x: st.x + pocketSide() * st.unit, up: st.up + 0.66 * st.unit, unit: st.unit }
    loot = { icon: ic?.querySelector('img')?.src ?? '', color: ic?.style.getPropertyValue('--pcol') || 'var(--orange)', name }
    toast(t9n('mascot.stole', { name: item?.name ?? '', pack: name }), 'info', 9000)
    await sleep(700)
    if (my === doing && t.free()) await go(home)
    if (my === doing && theft.id === packId) stage?.act('innocent')
  }

  // Від удару червоніє й сахається; спійманий на крадіжці кається й віддає збірку.
  async function poked(area: HTMLElement) {
    const my = ++doing
    stage?.hurt()
    stage?.face(null)
    stage?.act('ouch')
    await sleep(420)
    if (my !== doing) return
    if (theft.id) {
      stage?.act('sorry')
      await sleep(700)
      // Навіть якщо його вдарили ще раз посеред вибачень, збірка повертається.
      void giveBack(area)
      await sleep(1500)
    }
    if (my === doing) stage?.act(null)
  }

  async function giveBack(area: HTMLElement) {
    const packId = theft.id, t = man
    if (!packId || !t || !loot) { if (packId) theft.id = ''; return }
    loot = null
    const tile = tileOf(area, packId), p = hip(t)
    if (tile && p) await fly(area, tile, p, true)
    if (theft.id === packId) theft.id = ''
  }
</script>

{#if item && s && failed !== item.id}
  <div bind:this={body} class="mascot {s.side}" class:free={item.kind === 'image'} aria-hidden="true"
    style:height="{s.size}%" style:opacity={s.opacity / 100} style:margin-bottom="{-s.offsetY}px" style:--dx="{s.offsetX}px">
    <MascotBody {v} {dazed} flip={s.flip}>
      {#key item.id}<MascotFigure {item} loose={item.kind === 'character'} onstage={(x) => (stage = x)} onerror={() => (failed = item.id)} />{/key}
      {#snippet extra()}
        {#if loot}
          <div class="loot" title={loot.name} style:left="calc(50% + {pocket.x}px)" style:bottom="{pocket.up}px" style:width="{pocket.unit * 0.3}px" style:color={loot.color}>
            {#if loot.icon}<img src={loot.icon} alt="" />{:else}<i class="ti ti-package" style:font-size="{pocket.unit * 0.28}px"></i>{/if}
          </div>
        {/if}
      {/snippet}
    </MascotBody>
  </div>
  {#if board}<MascotBoard {board} />{/if}
  {#if guest}
    <MascotGuest friend={guest} host={item} size={s.size} opacity={s.opacity} lift={s.offsetY} onactor={(a) => { if (a) void host(a) }} />
  {/if}
{/if}

<style>
  .mascot { position: absolute; bottom: 0; z-index: 0; aspect-ratio: 1; max-width: 100%; pointer-events: none; animation: come .35s ease-out; }
  /* Збірка стирчить із кишені: нижня частина схована. */
  .loot { position: absolute; aspect-ratio: 1; display: grid; place-items: center; translate: -50% 0; rotate: -10deg; clip-path: inset(0 0 38% 0); animation: come .2s; }
  .loot img { width: 100%; height: 100%; border-radius: 18%; object-fit: cover; }
  .right { right: calc(14px - var(--dx)); }
  .left { left: calc(14px + var(--dx)); }
  .center { left: calc(50% + var(--dx)); translate: -50% 0; }
  .free { aspect-ratio: auto; }
  .free :global(.face img) { width: auto; max-width: 60vw; }
  @keyframes come { from { opacity: 0; } }
</style>
