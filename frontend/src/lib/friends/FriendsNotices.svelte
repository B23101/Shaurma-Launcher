<script lang="ts">
  import { useFriendsStore } from './FriendsStore.svelte'
  import { t } from '../i18n.svelte'

  const s = useFriendsStore()
  const errMsg = $derived(s.st.error ? s.codeText(s.st.error) : '')
</script>

{#if errMsg}
  <div class="fn-wrap">
    <div class="fn"><i class="ti ti-wifi-off"></i><div class="fn-b"><span>{errMsg}</span></div></div>
  </div>
{/if}

<style>
  .fn-wrap { display: flex; flex-direction: column; gap: 6px; padding: 0 12px 8px; flex: 0 0 auto; }
  .fn { display: flex; gap: 9px; align-items: flex-start; padding: 9px 11px; border-radius: 11px; animation: fn-in .24s var(--ff-ease) both;
    border: 1px solid color-mix(in srgb, var(--ff-warn) 40%, transparent); background: color-mix(in srgb, var(--ff-warn) 9%, transparent); }
  .fn > i { flex: 0 0 auto; margin-top: 1px; font-size: 15px; color: var(--ff-warn); }
  .fn-b { min-width: 0; display: flex; flex-direction: column; align-items: flex-start; gap: 4px; font: 400 11.5px/1.45 var(--font-ui); color: var(--text); overflow-wrap: anywhere; }
  @keyframes fn-in { from { opacity: 0; transform: translateY(-4px); } to { opacity: 1; transform: none; } }
  @media (prefers-reduced-motion: reduce) { .fn { animation: none; } }
</style>
