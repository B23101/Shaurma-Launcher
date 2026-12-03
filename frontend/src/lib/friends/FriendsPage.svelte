<script lang="ts">
  import { t } from '../i18n.svelte'
  import ShaurmaFriends from './ShaurmaFriends.svelte'
  import './ff.css'

  let {
    shaurmaAvailable = false,
    openAccountId = '',
    activeId = $bindable(''),
    onOpenMod,
  }: {
    shaurmaAvailable?: boolean
    openAccountId?: string
    activeId?: string
    onOpenMod?: (source: string, projectId: string) => void
  } = $props()
</script>

<div class="fp">
  {#if shaurmaAvailable}
    <ShaurmaFriends {openAccountId} bind:activeId {onOpenMod} />
  {:else}
    <div class="fp-off">
      <i class="ti ti-user-shield"></i>
      <b>{t('social.loginTitle')}</b>
      <span>{t('social.loginHint')}</span>
    </div>
  {/if}
</div>

<style>
  .fp { display: flex; flex-direction: column; flex: 1 1 0; min-height: 0; min-width: 0; overflow: visible; animation: fp-in .25s ease-out both; }
  .fp > :global(*) { flex: 1; min-height: 0; min-width: 0; }
  @keyframes fp-in { from { opacity: 0; } to { opacity: 1; } }
  .fp-off { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 40px; text-align: center; color: var(--text-dim); font: 500 12.5px/1.5 var(--font-ui); }
  .fp-off i { font-size: 34px; color: var(--orange); }
  .fp-off b { color: var(--text); font-size: 14px; }
  @media (prefers-reduced-motion: reduce) { .fp { animation: none; } }
</style>
