<script lang="ts">
  import type { CheckState } from './selection'

  let { state, label, onclick, disabled = false }: { state: CheckState; label: string; onclick: () => void; disabled?: boolean } = $props()
</script>

<button type="button" class="box" class:on={state === 'checked'} class:mid={state === 'indeterminate'} role="checkbox"
        aria-checked={state === 'indeterminate' ? 'mixed' : state === 'checked'} aria-label={label} {disabled} {onclick}>
  <i class="ti {state === 'indeterminate' ? 'ti-minus' : 'ti-check'}" aria-hidden="true"></i>
</button>

<style>
  .box {
    flex: none; width: 20px; height: 20px; padding: 0; border-radius: 6px; display: grid; place-items: center; cursor: pointer;
    border: 1.5px solid var(--border-hi); background: var(--bg-panel); color: transparent; font-size: 13px;
  }
  .box.on, .box.mid { background: var(--orange); border-color: var(--orange); color: #fff; }
  .box.mid { background: color-mix(in srgb, var(--orange) 55%, var(--bg-panel)); }
  .box:disabled { opacity: .5; cursor: default; }
  .box:focus-visible { outline: 2px solid var(--orange); outline-offset: 2px; }
</style>
