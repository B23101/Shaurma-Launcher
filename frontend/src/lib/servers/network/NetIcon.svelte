<script lang="ts">
  let { visual, status = '', size = 38 }: { visual: { src?: string; ti: string; color: string }; status?: string; size?: number } = $props()
</script>

<span class="ni" style="--c:{visual.color};--s:{size}px">
  {#if visual.src}<img src={visual.src} alt="" />{:else}<i class="ti {visual.ti}"></i>{/if}
  {#if status}<span class="ni-dot" class:on={status === 'running'} class:mid={status === 'starting' || status === 'stopping' || status === 'installing'} class:bad={status === 'crashed' || status === 'error'}></span>{/if}
</span>

<style>
  .ni {
    position: relative; width: var(--s); height: var(--s); flex: none; border-radius: 10px;
    display: flex; align-items: center; justify-content: center; font-size: calc(var(--s) * .48);
    color: var(--c); background: color-mix(in srgb, var(--c) 14%, transparent);
  }
  .ni img { width: 100%; height: 100%; object-fit: cover; border-radius: inherit; }
  .ni-dot {
    position: absolute; right: -3px; bottom: -3px; width: 9px; height: 9px; border-radius: 50%;
    background: var(--text-dim); border: 2.5px solid var(--bg-card);
  }
  .ni-dot.on { background: var(--green); }
  .ni-dot.mid { background: var(--yellow); }
  .ni-dot.bad { background: var(--red); }
</style>
