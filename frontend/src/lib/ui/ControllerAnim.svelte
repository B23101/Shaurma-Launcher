<script lang="ts">
  let { size = 120 }: { size?: number } = $props()
</script>

<svg class="ctl-anim" viewBox="0 0 160 110" width={size} height={size * 110 / 160} aria-hidden="true">
  <g class="ctl-float">
  <g>
    <path d="M46 26h68c10 0 17 6 21 18l10 34c3 11-3 19-12 19-7 0-12-4-17-11l-6-9H50l-6 9c-5 7-10 11-17 11-9 0-15-8-12-19l10-34c4-12 11-18 21-18z"
          fill="var(--bg-card)" stroke="var(--ui-c, var(--orange))" stroke-width="3" stroke-linejoin="round" />
    <path d="M62 26c4 6 8 8 18 8s14-2 18-8" fill="none" stroke="var(--ui-c, var(--orange))" stroke-width="2" opacity=".5" stroke-linecap="round" />
  </g>

  <g fill="var(--text-mute)">
    <rect x="35" y="49" width="16" height="5" rx="2" />
    <rect x="40.5" y="43.5" width="5" height="16" rx="2" />
  </g>
  <g class="ctl-dpad" fill="var(--ui-c, var(--orange))">
    <rect x="35" y="49" width="16" height="5" rx="2" />
    <rect x="40.5" y="43.5" width="5" height="16" rx="2" />
  </g>

  <circle cx="64" cy="72" r="7.5" fill="var(--bg-card)" stroke="var(--text-mute)" stroke-width="1.5" />
  <circle class="ctl-stick" cx="64" cy="72" r="4.5" fill="var(--text-mute)" />
  <circle cx="96" cy="72" r="7.5" fill="var(--bg-card)" stroke="var(--text-mute)" stroke-width="1.5" />
  <circle cx="96" cy="72" r="4.5" fill="var(--text-mute)" />

  <circle class="ctl-btn b1" cx="120" cy="52" r="4.6" fill="var(--text-mute)" />
  <circle class="ctl-btn b2" cx="129" cy="45" r="4.6" fill="var(--text-mute)" />
  <circle class="ctl-btn b3" cx="111" cy="45" r="4.6" fill="var(--text-mute)" />
  <circle class="ctl-btn b4" cx="120" cy="38" r="4.6" fill="var(--text-mute)" />
  </g>
</svg>

<style>
  .ctl-anim { display: block; overflow: visible; }
  .ctl-float { animation: ctl-float 3.2s ease-in-out infinite; transform-origin: 80px 55px; }
  .ctl-btn { animation: ctl-press 3.2s ease-in-out infinite; transform-box: fill-box; transform-origin: center; }
  .ctl-btn.b1 { animation-delay: 0s; }
  .ctl-btn.b2 { animation-delay: .4s; }
  .ctl-btn.b4 { animation-delay: .8s; }
  .ctl-btn.b3 { animation-delay: 1.2s; }
  .ctl-dpad { animation: ctl-dpad 3.2s ease-in-out infinite; opacity: 0; }
  .ctl-stick { animation: ctl-stick 3.2s ease-in-out infinite; }

  @keyframes ctl-float {
    0%, 100% { transform: translateY(0) rotate(-2deg); }
    50%      { transform: translateY(-4px) rotate(2deg); }
  }
  @keyframes ctl-press {
    0%, 14%, 100% { fill: var(--text-mute); transform: scale(1); }
    5%            { fill: var(--ui-c, var(--orange)); transform: scale(1.35); }
  }
  @keyframes ctl-dpad {
    0%, 55%, 100% { opacity: 0; }
    62%, 80%      { opacity: .9; }
  }
  @keyframes ctl-stick {
    0%, 100% { transform: translate(0, 0); }
    25%      { transform: translate(2.5px, -1.5px); }
    50%      { transform: translate(-2px, 2px); }
    75%      { transform: translate(1.5px, 2px); }
  }

  @media (prefers-reduced-motion: reduce) {
    .ctl-anim *, .ctl-anim { animation: none !important; }
  }
</style>
