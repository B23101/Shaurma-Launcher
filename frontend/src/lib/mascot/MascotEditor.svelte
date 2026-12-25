<script lang="ts">
  import { onMount } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import MiniSkin3D from '../wardrobe/MiniSkin3D.svelte'
  import MascotFigure from './MascotFigure.svelte'
  import type { MascotStage } from './mascot3d.svelte'
  import { motions } from './poses'
  import { seasons, type MascotItem, type Season } from './types'
  import { App } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'

  let { item, accountId, onclose }: { item: MascotItem | null; accountId: string; onclose: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let draft = $state<MascotItem>(item
    ? { ...($state.snapshot(item) as MascotItem), pose: { ...item.pose }, seasons: [...(item.seasons ?? [])] }
    : { id: '', name: t('mascot.newName'), kind: 'character', file: '', anim: 'life', pose: {}, seasons: [], yaw: 0.35, speed: 1, createdAt: 0 })
  let skin = $state<string | undefined>()
  let cape = $state<string | undefined>()
  let dropCape = $state(false)
  let nick = $state('')
  let looking = $state(false)
  let busy = $state(false)
  let failed = $state('')
  let clips = $state<string[]>([])
  let stage: MascotStage | null = null
  type Choice = { key: string; name: string; skin: string; cape?: string; slim: boolean }
  let choices = $state.raw<Choice[] | null>(null)
  let chosen = $state('')

  const person = $derived(draft.kind === 'character')
  const canSave = $derived(!busy && !!draft.name.trim() && (!person || !!skin || !!draft.file))

  onMount(async () => {
    if (!person) return
    const list: Choice[] = []
    const [look, presets] = await Promise.all([App.GetWardrobeActiveLook(accountId).catch(() => null), App.GetWardrobePresets(accountId).catch(() => [])])
    if (look?.skinDataUrl) list.push({ key: 'mine', name: t('mascot.mySkin'), skin: look.skinDataUrl, cape: look.capeDataUrl, slim: look.slimArms })
    for (const p of presets ?? []) {
      const url = await App.GetWardrobeTextureDataURL(p.skinPath).catch(() => '')
      if (url) list.push({ key: p.id, name: p.name, skin: url, slim: p.slimArms })
    }
    choices = list
    if (!draft.id && !skin && list[0]) use(list[0])
  })

  function use(c: Choice) {
    chosen = c.key; skin = c.skin; cape = c.cape; dropCape = !c.cape; draft.slim = c.slim; failed = ''
  }
  async function byNick() {
    if (!nick.trim() || looking) return
    looking = true
    try {
      const p = await App.LookupWardrobePlayer(nick.trim())
      const [s, c] = await Promise.all([App.GetWardrobeRemoteSkinDataURL(p.skinUrl), p.capeUrl ? App.GetWardrobeCapeDataURL(p.capeUrl).catch(() => '') : ''])
      const found: Choice = { key: 'nick:' + p.nickname, name: p.nickname, skin: s, cape: c || undefined, slim: p.slimArms }
      choices = [found, ...(choices ?? []).filter((x) => x.key !== found.key)]
      use(found)
      if (draft.name === t('mascot.newName')) draft.name = p.nickname
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
    finally { looking = false }
  }
  function fromFile(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    const f = input.files?.[0]
    input.value = ''
    if (!f) return
    const r = new FileReader()
    r.onload = () => {
      const url = String(r.result)
      const img = new Image()
      img.onload = () => {
        if (img.width < 64 || (img.width !== img.height && img.width !== img.height * 2)) { toast(t('mascot.badSkin'), 'error'); return }
        const c: Choice = { key: 'file:' + f.name, name: f.name.replace(/\.png$/i, ''), skin: url, slim: !!draft.slim }
        choices = [c, ...(choices ?? [])]
        use(c)
      }
      img.onerror = () => toast(t('mascot.badSkin'), 'error')
      img.src = url
    }
    r.readAsDataURL(f)
  }

  // Суглоб: назва, канали нахилу, повороту й відведення.
  const joints: [string, string][] = [['head', 'h'], ['body', 'w'], ['rightArm', 'ra'], ['leftArm', 'la'], ['rightLeg', 'rl'], ['leftLeg', 'll'], ['whole', 'r']]
  let joint = $state('h')
  const deg = (v: number) => Math.round((v * 180) / Math.PI)
  const setPose = (ch: string, v: number) => { draft.pose = { ...draft.pose, [ch]: (v * Math.PI) / 180 } }
  const posed = $derived(Object.values(draft.pose ?? {}).some((v) => v !== 0))
  const toggleSeason = (s: Season) => { draft.seasons = draft.seasons?.includes(s) ? draft.seasons.filter((x) => x !== s) : [...(draft.seasons ?? []), s] }

  async function save() {
    if (!canSave) return
    busy = true
    try {
      const it = $state.snapshot(draft) as MascotItem
      if (person) await App.SaveMascotCharacter(it, skin ?? '', cape ?? '', dropCape && !cape)
      else await App.EditMascot(it)
      onclose()
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 8000) }
    finally { busy = false }
  }
  async function picture() {
    try {
      const url = await stage?.snapshot(1600)
      const path = url && (await App.SaveMascotPicture(url, draft.name))
      if (path) toast(t('mascot.pictureSaved'), 'success', 6000, { label: t('wm.photo.show'), onClick: () => { void App.RevealPath(path) } })
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
  }
</script>

<UiModal open title={item ? t('mascot.edit') : t('mascot.newCharacter')} icon="ti-mood-smile" width="980px" locked={busy} {onclose}>
  <div class="ed">
    <div class="view">
      {#if failed}<div class="bad"><i class="ti ti-alert-triangle"></i> {t('mascot.loadFailed')}<small>{failed}</small></div>{/if}
      {#if draft.file || skin}
        <MascotFigure item={draft} {skin} cape={cape ?? (dropCape ? '' : undefined)} turn={(yaw) => (draft.yaw = yaw)}
          onstage={(s) => { stage = s; clips = s?.clips() ?? [] }} onerror={(m) => (failed = m)} />
      {/if}
      {#if draft.kind !== 'image'}<span class="tip">{t('mascot.dragHint')}</span>{/if}
    </div>

    <div class="side">
      <label class="fld"><span>{t('mascot.name')}</span><input bind:value={draft.name} maxlength="60" /></label>

      {#if person}
        <section>
          <h4>{t('mascot.skin')}</h4>
          {#if !choices}<SkeletonRows count={3} grid={74} height={96} gap={8} icon={0} />
          {:else}
            <div class="skins">
              {#each choices as c (c.key)}
                <button type="button" class:on={chosen === c.key} aria-pressed={chosen === c.key} onclick={() => use(c)} title={c.name}>
                  <span><MiniSkin3D slim={c.slim} textureUrl={c.skin} capeTextureUrl={c.cape} /></span><small>{c.name}</small>
                </button>
              {/each}
              <label class="up"><input type="file" accept="image/png" onchange={fromFile} /><i class="ti ti-file-plus"></i><small>{t('mascot.skinFile')}</small></label>
            </div>
          {/if}
          <form class="nick" onsubmit={(e) => { e.preventDefault(); void byNick() }}>
            <input bind:value={nick} placeholder={t('mascot.nick')} aria-label={t('mascot.nick')} maxlength="16" spellcheck="false" />
            <button class="btn btn-ghost btn-sm" disabled={looking || !nick.trim()}><i class="ti {looking ? 'ti-loader spin' : 'ti-search'}"></i> {t('mascot.find')}</button>
          </form>
          <div class="seg" role="radiogroup" aria-label={t('mascot.arms')}>
            <button type="button" role="radio" aria-checked={!draft.slim} class:on={!draft.slim} onclick={() => (draft.slim = false)}>{t('mascot.classic')}</button>
            <button type="button" role="radio" aria-checked={!!draft.slim} class:on={draft.slim} onclick={() => (draft.slim = true)}>{t('mascot.slim')}</button>
          </div>
        </section>
      {/if}

      {#if draft.kind !== 'image'}
        <section>
          <h4>{t('mascot.motion')}</h4>
          {#if person}
            <div class="chips">
              {#each motions as m (m)}<button type="button" class:on={(draft.anim || 'life') === m} onclick={() => (draft.anim = m)}>{t('mascot.m.' + m)}</button>{/each}
            </div>
          {:else if clips.length}
            <div class="chips">
              <button type="button" class:on={!draft.anim} onclick={() => (draft.anim = '')}>{t('mascot.auto')}</button>
              {#each clips as c (c)}<button type="button" class:on={draft.anim === c} onclick={() => (draft.anim = c)}>{c}</button>{/each}
            </div>
          {:else}<p>{t('mascot.noClips')}</p>{/if}
          <label class="sl"><span>{t('mascot.still')}</span><input type="checkbox" checked={!!draft.still} onchange={(e) => (draft.still = e.currentTarget.checked)} /></label>
          {#if !draft.still}<label class="sl"><span>{t('mascot.speed')}</span><input type="range" min="0.2" max="3" step="0.1" bind:value={draft.speed} /><b>×{draft.speed.toFixed(1)}</b></label>{/if}
        </section>
      {/if}

      {#if person}
        <section>
          <h4>{t('mascot.pose')} {#if posed}<button type="button" class="link" onclick={() => (draft.pose = {})}>{t('mascot.reset')}</button>{/if}</h4>
          <div class="chips">{#each joints as [name, k] (k)}<button type="button" class:on={joint === k} onclick={() => (joint = k)}>{t('mascot.j.' + name)}</button>{/each}</div>
          {#each [['x', 'mascot.tilt'], ['y', 'mascot.turn'], ['z', 'mascot.lean']] as [axis, label] (axis)}
            {@const v = deg(draft.pose?.[joint + axis] ?? 0)}
            <label class="sl"><span>{t(label)}</span><input type="range" min="-180" max="180" step="1" value={v} oninput={(e) => setPose(joint + axis, Number(e.currentTarget.value))} /><b>{v}°</b></label>
          {/each}
        </section>
      {/if}

      <section>
        <h4>{t('mascot.seasons')}</h4>
        <div class="chips">{#each seasons as s (s)}<button type="button" class:on={draft.seasons?.includes(s)} aria-pressed={draft.seasons?.includes(s)} onclick={() => toggleSeason(s)}>{t('mascot.s.' + s)}</button>{/each}</div>
      </section>
    </div>
  </div>

  {#snippet footer()}
    {#if draft.kind !== 'image'}<button class="btn btn-ghost" onclick={picture} disabled={busy}><i class="ti ti-camera"></i> {t('mascot.picture')}</button>{/if}
    <span style="flex:1"></span>
    <button class="btn btn-ghost" onclick={onclose} disabled={busy}>{t('cancel')}</button>
    <button class="btn btn-primary" onclick={save} disabled={!canSave}><i class="ti {busy ? 'ti-loader spin' : 'ti-check'}"></i> {t('mascot.save')}</button>
  {/snippet}
</UiModal>

<style>
  .ed { display: grid; grid-template-columns: minmax(0, 1fr) 400px; gap: 18px; height: min(620px, 66vh); }
  .view { position: relative; min-width: 0; overflow: hidden; border: 1px solid var(--border); border-radius: 16px; background: radial-gradient(circle at 50% 70%, var(--hover-strong), var(--bg-input)); }
  .tip { position: absolute; left: 12px; bottom: 10px; font-size: 11.5px; color: var(--text-dim); pointer-events: none; }
  .bad { position: absolute; inset: 0; z-index: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 24px; text-align: center; color: var(--red); }
  .bad small { color: var(--text-mute); overflow-wrap: anywhere; }
  .side { display: flex; flex-direction: column; gap: 16px; overflow-y: auto; padding-right: 6px; }
  section { display: flex; flex-direction: column; gap: 10px; }
  h4 { display: flex; align-items: center; justify-content: space-between; margin: 0; font: 700 13px var(--font-ui); color: var(--text); }
  section p { margin: 0; font-size: 12px; color: var(--text-mute); }
  .fld { display: flex; flex-direction: column; gap: 6px; font-size: 12px; color: var(--text-mute); }
  .fld input, .nick input { padding: 9px 12px; border-radius: 11px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text); font: 500 13px var(--font-ui); outline: none; }
  .fld input:focus, .nick input:focus { border-color: var(--orange); }
  .nick { display: flex; gap: 8px; }
  .nick input { flex: 1; min-width: 0; }
  .skins { display: grid; grid-template-columns: repeat(auto-fill, minmax(76px, 1fr)); gap: 8px; max-height: 220px; overflow-y: auto; }
  .skins > * { display: flex; flex-direction: column; align-items: center; gap: 4px; height: 100px; box-sizing: border-box; padding: 6px; border: 1px solid var(--border); border-radius: 12px; background: var(--bg-card); color: var(--text-mute); cursor: pointer; overflow: hidden; }
  .skins > *:hover { border-color: var(--border-hi); }
  .skins > .on { border-color: var(--orange); color: var(--text); }
  .skins span { flex: 1; min-height: 0; width: 100%; }
  .skins small { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 11px; }
  .up { justify-content: center; border-style: dashed; }
  .up input { display: none; }
  .up i { font-size: 22px; color: var(--orange); }
  .seg { display: flex; gap: 2px; padding: 3px; border-radius: 11px; border: 1px solid var(--border); background: var(--bg-input); }
  .seg button { flex: 1; padding: 6px 10px; border: 0; border-radius: 8px; background: none; color: var(--text-mute); font: 600 12px var(--font-ui); cursor: pointer; }
  .seg .on { color: var(--orange); background: rgba(var(--orange-rgb), .15); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chips button { padding: 6px 11px; border: 1px solid var(--border); border-radius: 9px; background: none; color: var(--text-mute); font: 600 12px var(--font-ui); cursor: pointer; }
  .chips button:hover { color: var(--text); background: var(--hover); }
  .chips .on { color: var(--orange); border-color: rgba(var(--orange-rgb), .5); background: rgba(var(--orange-rgb), .12); }
  .sl { display: flex; align-items: center; gap: 12px; font-size: 12px; color: var(--text-mute); }
  .sl span { width: 96px; flex: none; }
  .sl input[type='range'] { flex: 1; min-width: 0; }
  .sl b { width: 44px; text-align: right; font: 600 12px var(--font-mono); color: var(--text); }
  .link { padding: 0; border: 0; background: none; color: var(--orange); font: 600 12px var(--font-ui); cursor: pointer; }
  @media (max-width: 900px) { .ed { grid-template-columns: 1fr 320px; } }
</style>
