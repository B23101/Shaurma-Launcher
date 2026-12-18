<script lang="ts">
  import UiModal from './UiModal.svelte'
  import { t } from '../i18n.svelte'
  import { pad } from './controllerState.svelte'
  import { padSoundOn, setPadSound, playPadSound } from './controllerSound'
  import ControllerGlyph, { type GlyphName } from './ControllerGlyph.svelte'

  let { ontoggle = null as null | ((on: boolean) => void) }: { ontoggle?: null | ((on: boolean) => void) } = $props()

  const rows: { g: GlyphName[]; key: string }[] = [
    { g: ['dpad', 'lstick'], key: 'pad.help.move' },
    { g: ['south'], key: 'pad.select' },
    { g: ['east'], key: 'pad.help.back' },
    { g: ['west'], key: 'pad.help.menu' },
    { g: ['north'], key: 'pad.search' },
    { g: ['lb', 'rb'], key: 'pad.help.tabs' },
    { g: ['lt', 'rt'], key: 'pad.help.sections' },
    { g: ['select'], key: 'pad.help.zone' },
    { g: ['rstick'], key: 'pad.help.scroll' },
    { g: ['start'], key: 'pad.help.toggle' },
    { g: ['start'], key: 'pad.help.mode' },
  ]

  let sound = $state(padSoundOn())
  function toggleSound() {
    sound = !sound
    setPadSound(sound)
    if (sound) playPadSound('select')
  }
</script>

<UiModal open={pad.helpOpen} size="md" icon="ti-device-gamepad-2" color="var(--blue)"
         title={t('pad.title')} onclose={() => { pad.helpOpen = false }}>
  <ul class="ph-list">
    {#each rows as r (r.key)}
      <li class="ph-row">
        <span class="ph-g">{#each r.g as g (g)}<ControllerGlyph name={g} size={26} />{/each}{#if r.key === 'pad.help.mode'}<span class="ph-hold">{t('pad.hold')}</span>{/if}</span>
        <span class="ph-t">{t(r.key)}</span>
      </li>
    {/each}
  </ul>
  {#snippet footer()}
    <button class="btn btn-ghost" aria-pressed={sound} onclick={toggleSound}>
      <i class="ti {sound ? 'ti-volume' : 'ti-volume-off'}"></i> {t('pad.sound')}
    </button>
    <button class="btn btn-ghost" aria-pressed={pad.bigPicture} onclick={() => ontoggle?.(!pad.bigPicture)}>
      <i class="ti {pad.bigPicture ? 'ti-layout-grid' : 'ti-device-tv'}"></i>
      {pad.bigPicture ? t('pad.bp.off') : t('pad.bp.on')}
    </button>
    <button class="btn btn-primary" data-pad-default onclick={() => { pad.helpOpen = false }}>{t('pad.close')}</button>
  {/snippet}
</UiModal>

<style>
  .ph-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .ph-row { display: flex; align-items: center; gap: 14px; padding: 6px 4px; }
  .ph-g { display: inline-flex; gap: 4px; min-width: 96px; }
  .ph-hold { align-self: center; font-size: 12px; color: var(--text-mute); white-space: nowrap; }
  .ph-t { font-size: 14px; font-weight: 600; color: var(--text); }
</style>
