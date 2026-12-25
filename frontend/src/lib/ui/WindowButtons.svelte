<script lang="ts">
  import { onMount } from 'svelte'
  import { Window } from '../wails'
  import { t } from '../i18n.svelte'
  import { tip as launcherTip } from '../friends/tooltip'

  // Кнопки вікна, однакові для головного вікна й консолей.
  let { maximized, onmin, onmax, onclose, closeTip = '' }: {
    /** Без нього стан вікна визначається тут. */
    maximized?: boolean
    onmin?: (() => void) | null
    onmax?: (() => void) | null
    onclose?: (() => void) | null
    closeTip?: string
  } = $props()

  let own = $state(false)
  const big = $derived(maximized ?? own)
  // Вікно розгортають і подвійним кліком чи клавішами, тож стан читається після кожної зміни розміру.
  const sync = () => { Window.IsMaximised().then((v: boolean) => (own = !!v)).catch(() => {}) }
  onMount(() => { if (maximized === undefined) sync() })
  function toggle() {
    if (onmax) { onmax(); return }
    if (big) Window.UnMaximise()
    else Window.Maximise()
  }
</script>

<svelte:window onresize={() => { if (maximized === undefined) sync() }} />

<div class="ctrl-box">
  <button aria-label={t('win.minimize')} class="ctrl-btn" use:launcherTip={t('win.minimize')} onclick={() => (onmin ? onmin() : Window.Minimise())}><i class="ti ti-minus"></i></button>
  <button aria-label={t('win.maximize')} class="ctrl-btn" use:launcherTip={t('win.maximize')} onclick={toggle}><i class="ti {big ? 'ti-copy' : 'ti-square'}"></i></button>
  <button aria-label={t('win.close')} class="ctrl-btn close" use:launcherTip={closeTip || t('win.close')} onclick={() => onclose?.()}><i class="ti ti-x"></i></button>
</div>

<style>
  .ctrl-box {
    display:flex; align-items:center; flex:none;
    background:var(--hover);
    border:1px solid var(--border);
    border-radius:12px;
    padding:5px;
    margin-left:auto; margin-right:0;
    --wails-draggable: no-drag;
  }
  .ctrl-btn {
    width:34px; height:34px; border-radius:8px;
    border:none; background:transparent; cursor:pointer;
    color:var(--text-mute); font-size:15px;
    display:flex; align-items:center; justify-content:center;
    transition:background .15s, color .15s;
    --wails-draggable: no-drag;
  }
  .ctrl-btn:hover { background:var(--hover-strong); color:var(--text); }
  .ctrl-btn.close:hover { background:var(--red); color:#fff; }
  @media (max-height: 760px) {
    .ctrl-box { padding:4px; }
    .ctrl-btn { width:30px; height:30px; }
  }
</style>
