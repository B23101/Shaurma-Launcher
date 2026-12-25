<script lang="ts">
  import '../settings/settings.css'
  import type { Snippet } from 'svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { t } from '../i18n.svelte'
  import { formatAgo } from '../ui/format'
  import { App } from '../wails'
  import type { CloudKind } from '../types'

  export interface EditChoice { id: string; icon: string; title: string; hint: string; danger?: boolean }

  // Одне вікно на всі правки світу: що станеться, чи робити копію, скасувати.
  let {
    kind, id, world, title, message = '', icon = 'ti-alert-triangle', choices = [], confirmLabel = '', danger = true, played = 0, run, onclose, extra, blocked = false,
  }: {
    kind: CloudKind
    id: string
    world: string
    title: string
    message?: string
    icon?: string
    choices?: EditChoice[]
    confirmLabel?: string
    danger?: boolean
    /** Коли у світі востаннє грали (мс): свіжіша за це копія вже захищає світ. */
    played?: number
    /** Повертає true, якщо вікно можна закрити. */
    run: (choice: string, backup: boolean) => Promise<boolean>
    onclose: () => void
    extra?: Snippet
    blocked?: boolean
  } = $props()

  // svelte-ignore state_referenced_locally
  let picked = $state(choices[0]?.id ?? '')
  let backup = $state(true)
  let copyAt = $state('')
  let busy = $state(false)

  $effect(() => {
    App.ListWorldCopies(kind, id, world).then((list) => {
      const at = list?.[0]?.created
      if (at && Date.parse(at) > played) { copyAt = at; backup = false }
    }).catch(() => {})
  })

  const choice = $derived(choices.find((c) => c.id === picked))

  async function go() {
    busy = true
    try { if (await run(picked, backup)) onclose() }
    finally { busy = false }
  }
</script>

<UiModal open {title} {icon} size="md" locked={busy} color={danger ? 'var(--red)' : 'var(--orange)'} {onclose}>
  {#if message}<p class="msg">{message}</p>{/if}
  {@render extra?.()}
  {#if choices.length}
    <div class="choices" role="radiogroup" aria-label={title}>
      {#each choices as c (c.id)}
        <button type="button" role="radio" aria-checked={picked === c.id} class="choice" class:on={picked === c.id} disabled={busy} onclick={() => (picked = c.id)}>
          <span class="c-ic"><i class="ti {c.icon}"></i></span>
          <span class="c-tx"><b>{c.title}</b><small>{c.hint}</small></span>
          <i class="ti {picked === c.id ? 'ti-circle-check-filled' : 'ti-circle'} mark"></i>
        </button>
      {/each}
    </div>
  {/if}
  <button type="button" class="backup" class:on={backup} role="switch" aria-checked={backup} disabled={busy} onclick={() => (backup = !backup)}>
    <i class="ti ti-shield-check"></i>
    <span class="c-tx"><b>{t('wm.backupFirst')}</b><small>{t(copyAt ? 'wm.backupFreshHint' : backup ? 'wm.backupOnHint' : 'wm.backupOffHint', { ago: copyAt ? formatAgo(copyAt) : '' })}</small></span>
    <span class="st-switch" class:on={backup} aria-hidden="true"></span>
  </button>

  {#snippet footer()}
    <button class="btn btn-ghost" onclick={onclose} disabled={busy}>{t('cancel')}</button>
    <button class="btn {(choice?.danger ?? danger) ? 'btn-danger-solid' : 'btn-primary'}" onclick={go} disabled={busy || blocked}>
      {#if busy}<i class="ti ti-loader spin"></i>{/if} {confirmLabel || choice?.title}
    </button>
  {/snippet}
</UiModal>

<style>
  .msg { margin: 0 0 14px; font-size: 13px; line-height: 1.5; color: var(--text-mute); }
  .choices { display: flex; flex-direction: column; gap: 8px; margin-bottom: 12px; }
  .choice, .backup {
    display: flex; align-items: center; gap: 12px; width: 100%; padding: 12px 14px; text-align: left; cursor: pointer;
    border: 1px solid var(--border); border-radius: 14px; background: var(--bg-card); color: var(--text); font: inherit;
    transition: border-color .15s, background .15s;
  }
  .choice:hover, .backup:hover { border-color: var(--border-hi); }
  .choice.on { border-color: var(--orange); background: color-mix(in srgb, var(--orange) 8%, var(--bg-card)); }
  .c-ic { width: 38px; height: 38px; flex: none; display: grid; place-items: center; border-radius: 11px; font-size: 19px; background: var(--hover); color: var(--text-mute); }
  .choice.on .c-ic { color: var(--orange); background: color-mix(in srgb, var(--orange) 15%, transparent); }
  .c-tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  .c-tx b { font-size: 13.5px; font-weight: 700; }
  .c-tx small { font-size: 12px; line-height: 1.4; color: var(--text-mute); }
  .mark { font-size: 18px; color: var(--text-dim); }
  .choice.on .mark { color: var(--orange); }
  .backup > i { font-size: 20px; color: var(--text-dim); }
  .backup.on > i { color: var(--green); }
  :global(.btn-danger-solid) { background: var(--red); color: #fff; }
  :global(.btn-danger-solid:hover:not(:disabled)) { filter: brightness(1.08); }
</style>
