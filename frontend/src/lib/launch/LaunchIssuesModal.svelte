<script lang="ts">
  import { App } from '../wails'
  import { t } from '../i18n.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import type { LaunchIssue } from '../types'

  // Чого бракує збірці під час запуску: кожен мод окремим рядком, з місцем, де він лежав, і діями.
  let { packName, issues, onclose }: { packName: string; issues: LaunchIssue[]; onclose: () => void } = $props()

  let settled = $state<Record<string, 'linked' | 'kept'>>({})
  let busy = $state('')
  const key = (i: LaunchIssue) => i.kind + '|' + (i.packId ?? '') + '|' + (i.sourceId || i.path || i.detail)
  const lost = (i: LaunchIssue) => i.kind === 'file' || i.kind === 'pick' || i.kind === 'folder'

  // Заголовок називає спільну причину, а як причини різні — лише те, що вони є.
  const about = $derived(issues.every((i) => i.kind === 'offline') ? 'offline'
    : issues.every((i) => i.kind === 'base') ? 'base'
    : issues.every((i) => i.kind === 'error') ? 'error'
    : issues.every(lost) ? 'lost' : 'mixed')
  // Одна причина — одразу назва мода в заголовку, без «: 1».
  const one = $derived(issues.length === 1 && issues[0].name ? { file: 'launch.issue.one.file', pick: 'launch.issue.one.folder', folder: 'launch.issue.one.folder', base: 'launch.issue.one.base', error: '', offline: '' }[issues[0].kind] : '')
  const title = $derived(about === 'offline' ? t('offline.launchTitle') : one ? t(one, { name: issues[0].name ?? '' }) : t(`launch.issue.${about}`, { n: issues.length }))
  const icon = $derived({ offline: 'ti-wifi-off', base: 'ti-puzzle-off', error: 'ti-alert-triangle', lost: 'ti-unlink', mixed: 'ti-alert-triangle' }[about])

  function effect(i: LaunchIssue): string {
    const done = settled[key(i)]
    if (done) return t('launch.issue.' + (done === 'kept' && !i.copies ? 'keptNone' : done))
    if (i.kind === 'error') return i.detail ?? ''
    if (i.kind === 'base') return t('launch.issue.baseHint')
    if (i.kind === 'file') return t(i.copies ? 'launch.issue.copy' : 'launch.issue.noCopy')
    return i.copies ? t('launch.issue.copies', { n: i.copies }) : t('launch.issue.noCopies')
  }

  async function act(i: LaunchIssue, done: 'linked' | 'kept') {
    if (busy || !i.packId || !i.sourceId) return
    busy = key(i)
    try {
      if (done === 'kept') await App.KeepSourceMods(i.packId, i.sourceId)
      else if (!(await App.RelinkModSource(i.packId, i.sourceId))) return
      settled = { ...settled, [key(i)]: done }
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
    finally { busy = '' }
  }
</script>

<UiModal open={true} {title} subtitle={packName} {icon} color={about === 'offline' ? 'var(--orange)' : 'var(--yellow)'} width={about === 'offline' ? '480px' : '620px'} {onclose}>
  {#if about === 'offline'}
    <p>{issues[0].detail}</p>
  {:else}
    <div class="list">
      {#each issues as i (key(i))}
        <div class="row" class:done={!!settled[key(i)]}>
          {#if i.kind !== 'offline'}
            <span class="ic" class:dir={i.kind === 'pick' || i.kind === 'folder'}>
              {#if i.icon}<img src={i.icon} alt="" />{:else}<i class="ti {i.kind === 'pick' || i.kind === 'folder' ? 'ti-folder-off' : i.kind === 'error' ? 'ti-alert-triangle' : 'ti-puzzle'}"></i>{/if}
            </span>
          {/if}
          <div class="info">
            {#if i.name}<div class="name"><b>{i.name}</b>{#if i.version}<span>{i.version}</span>{/if}</div>{/if}
            {#if i.path}<div class="path" use:launcherTip={i.path}>{i.path}</div>{/if}
            <div class="effect" class:bad={!settled[key(i)] && (i.kind === 'error' || !i.copies)}>{i.kind === 'offline' ? i.detail : effect(i)}</div>
          </div>
          {#if lost(i) && !settled[key(i)]}
            <div class="acts">
              <button class="btn btn-primary btn-sm" disabled={!!busy} onclick={() => act(i, 'linked')}>
                <i class="ti {busy === key(i) ? 'ti-loader spin' : i.kind === 'file' ? 'ti-file-search' : 'ti-folder-search'}"></i> {t(i.kind === 'file' ? 'launch.issue.find' : 'launch.issue.findFolder')}
              </button>
              <button class="btn btn-ghost btn-sm" disabled={!!busy} onclick={() => act(i, 'kept')} use:launcherTip={i.copies ? t('launch.issue.keepHint') : ''}>
                <i class="ti ti-unlink"></i> {t('modsrc.detach')}
              </button>
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
  {#snippet footer()}
    <button class="btn {about === 'offline' || Object.keys(settled).length ? 'btn-primary' : 'btn-ghost'}" onclick={onclose}>{t('offline.gotIt')}</button>
  {/snippet}
</UiModal>

<style>
  p { margin: 0; font-size: 13px; line-height: 1.6; color: var(--text-mute); }
  .list { display: flex; flex-direction: column; border: 1px solid var(--border); border-radius: 13px; overflow: hidden; }
  .row { display: flex; align-items: center; gap: 12px; padding: 12px; background: var(--bg-card); }
  .row + .row { border-top: 1px solid var(--border); }
  .ic { flex: none; width: 42px; height: 42px; display: grid; place-items: center; overflow: hidden; border-radius: 11px; font-size: 20px; color: var(--violet); background: color-mix(in srgb, var(--violet) 13%, var(--bg-input)); }
  .ic.dir { color: var(--orange); background: rgba(var(--orange-rgb), .13); }
  .ic img { width: 100%; height: 100%; object-fit: cover; }
  .info { flex: 1; min-width: 0; }
  .name { display: flex; align-items: baseline; gap: 8px; min-width: 0; font-size: 14px; }
  .name b { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 650; }
  .name span { flex: none; font: 500 11.5px var(--font-mono); color: var(--text-mute); }
  .path { margin-top: 3px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 500 11.5px var(--font-mono); color: var(--text-dim); }
  .effect { margin-top: 5px; font-size: 12.5px; line-height: 1.4; color: var(--text-mute); overflow-wrap: anywhere; }
  .effect.bad { color: var(--yellow); }
  .done .effect { color: var(--green); }
  .acts { flex: none; display: flex; flex-direction: column; gap: 6px; }
  .acts .btn { justify-content: center; }
</style>
