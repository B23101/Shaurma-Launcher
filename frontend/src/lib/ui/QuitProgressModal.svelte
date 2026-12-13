<script lang="ts">
  import { onMount, tick } from 'svelte'
  import UiModal from './UiModal.svelte'
  import { on } from '../wails'
  import { t } from '../i18n.svelte'

  type Row = { id: string; name: string; status: 'stopping' | 'stopped' | 'crashed' | 'error' }
  type Line = { n: number; serverId: string; level: string; text: string }

  const MAX_LINES = 300

  let open = $state(false)
  let done = $state(false)
  let rows = $state<Row[]>([])
  let lines = $state<Line[]>([])
  let startedAt = $state(0)
  let now = $state(0)
  let logEl: HTMLDivElement | undefined = $state()
  let seq = 0

  const finished = (s: Row['status']) => s !== 'stopping'
  const stoppedCount = $derived(rows.filter((r) => finished(r.status)).length)
  const percent = $derived(done ? 100 : rows.length ? Math.round((stoppedCount / rows.length) * 100) : 0)
  const elapsed = $derived(startedAt ? Math.max(0, Math.floor((now - startedAt) / 1000)) : 0)
  const multi = $derived(rows.length > 1)

  function nameOf(id: string) {
    return rows.find((r) => r.id === id)?.name ?? ''
  }

  async function pushLine(l: Omit<Line, 'n'>) {
    lines.push({ ...l, n: ++seq })
    if (lines.length > MAX_LINES) lines.splice(0, lines.length - MAX_LINES)
    const el = logEl
    const stick = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 40
    await tick()
    if (stick && logEl) logEl.scrollTop = logEl.scrollHeight
  }

  onMount(() => {
    const offs = [
      on('app:quit-progress', (p: { phase: string; servers?: { id: string; name: string }[] }) => {
        if (p?.phase === 'start') {
          rows = (p.servers ?? []).map((s) => ({ id: s.id, name: s.name, status: 'stopping' as const }))
          lines = []
          done = false
          startedAt = now = Date.now()
          open = true
        } else if (p?.phase === 'done') {
          for (const r of rows) if (!finished(r.status)) r.status = 'stopped'
          done = true
        }
      }),
      on('server:status', (e: { serverId: string; status: string }) => {
        if (!open) return
        const r = rows.find((x) => x.id === e?.serverId)
        if (!r) return
        if (e.status === 'stopped' || e.status === 'crashed' || e.status === 'error') r.status = e.status
      }),
      on('app:quit-line', (e: { serverId: string; level: string; text: string }) => {
        if (open && e?.text) void pushLine({ serverId: e.serverId, level: e.level, text: e.text })
      }),
    ]
    const timer = setInterval(() => { if (open && !done) now = Date.now() }, 500)
    return () => { offs.forEach((f) => f()); clearInterval(timer) }
  })
</script>

{#if open}
  <UiModal
    open={true}
    size="lg"
    title={done ? t('quit.stoppedTitle') : t('quit.stoppingTitle')}
    icon={done ? 'ti-circle-check' : 'ti-player-stop'}
    color={done ? 'var(--green)' : 'var(--orange)'}
    zIndex="2100001"
    locked={true}
    dismissible={false}
    onclose={() => {}}
  >
    <div class="qp">
      <div class="qp-bar" class:done role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={percent}>
        <div class="qp-fill" style="width:{percent}%"></div>
      </div>
      <div class="qp-meta">
        <span>{multi ? t('quit.progress', { done: stoppedCount, total: rows.length }) : ''}</span>
        <span>{elapsed} {t('quit.sec')}</span>
      </div>

      <ul class="qp-list">
        {#each rows as r (r.id)}
          <li class="qp-row" class:ok={r.status === 'stopped'} class:bad={r.status === 'crashed' || r.status === 'error'}>
            {#if r.status === 'stopping'}
              <span class="spinner qp-spin"></span>
            {:else if r.status === 'stopped'}
              <i class="ti ti-check"></i>
            {:else}
              <i class="ti ti-alert-triangle"></i>
            {/if}
            <span class="qp-name">{r.name}</span>
            <span class="qp-state">{t('quit.st.' + r.status)}</span>
          </li>
        {/each}
      </ul>

      <div class="qp-log" bind:this={logEl} aria-live="off">
        {#each lines as l (l.n)}
          <div class="qp-line" class:warn={/warn/i.test(l.level)} class:err={/err|fatal/i.test(l.level)}>
            {#if multi}<span class="qp-tag">{nameOf(l.serverId)}</span>{/if}{l.text}
          </div>
        {:else}
          <div class="qp-line dim">{t('quit.waiting')}</div>
        {/each}
      </div>
    </div>
  </UiModal>
{/if}

<style>
  .qp { display:flex; flex-direction:column; gap:10px; }
  .qp-bar { height:6px; border-radius:99px; background:rgba(var(--orange-rgb),.18); overflow:hidden; position:relative; }
  .qp-fill { height:100%; background:var(--orange); border-radius:99px; transition:width .35s ease; min-width:6%; position:relative; overflow:hidden; }
  .qp-fill::after { content:''; position:absolute; inset:0; background:linear-gradient(90deg,transparent,rgba(255,255,255,.35),transparent); animation:qp-sweep 1.2s linear infinite; }
  .qp-bar.done .qp-fill { background:var(--green); }
  .qp-bar.done .qp-fill::after { animation:none; opacity:0; }
  @keyframes qp-sweep { from { transform:translateX(-100%) } to { transform:translateX(100%) } }
  .qp-meta { display:flex; justify-content:space-between; font-size:12px; color:var(--text-mute); min-height:16px; }
  .qp-list { list-style:none; margin:0; padding:0; display:flex; flex-direction:column; gap:4px; max-height:150px; overflow:auto; }
  .qp-row { display:flex; align-items:center; gap:10px; font-size:13px; padding:6px 8px; border-radius:var(--r-md); background:rgba(255,255,255,.03); }
  .qp-row .ti { font-size:16px; width:16px; text-align:center; }
  .qp-row.ok .ti { color:var(--green); }
  .qp-row.bad .ti { color:var(--red); }
  .qp-spin { width:14px; height:14px; border-width:2px; flex:none; }
  .qp-name { flex:1; min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .qp-state { font-size:12px; color:var(--text-mute); }
  .qp-log { height:200px; overflow:auto; border:1px solid var(--border); border-radius:var(--r-md); background:rgba(0,0,0,.35); padding:8px 10px; font:12px/1.5 ui-monospace,Consolas,monospace; }
  .qp-line { white-space:pre-wrap; word-break:break-word; color:var(--text-mute); }
  .qp-line.warn { color:var(--orange); }
  .qp-line.err { color:var(--red); }
  .qp-line.dim { opacity:.6; }
  .qp-tag { color:var(--orange); margin-right:6px; }
  .qp-tag::after { content:' ›'; }
  @media (prefers-reduced-motion: reduce) { .qp-fill::after { animation:none; } }
</style>
