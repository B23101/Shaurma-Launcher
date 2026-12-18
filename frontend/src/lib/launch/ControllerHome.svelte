<script module lang="ts">
  export interface BpItem {
    id: string
    kind: 'pack' | 'folder'
    name: string
    sub: string
    color: string
    iconSrc: string
    icon: string
    live: boolean
    actionLabel: string
    actionIcon: string
  }
</script>

<script lang="ts">
  import { t } from '../i18n.svelte'
  import ControllerGlyph from '../ui/ControllerGlyph.svelte'

  let {
    items,
    onopen,
    onmenu,
    oncreate,
    onselect = null,
    offers = {},
    onoffer = null,
  }: {
    items: BpItem[]
    // A на картці: сторінка збірки (або тека). Запускають уже там, як у Steam.
    onopen: (it: BpItem) => void
    onmenu: (e: MouseEvent, it: BpItem) => void
    oncreate: () => void
    onselect?: null | ((it: BpItem) => void)
    // Збірки, для яких можна запропонувати мод для геймпада.
    offers?: Record<string, boolean>
    onoffer?: null | ((it: BpItem) => void)
  } = $props()

  let selId = $state('')
  const sel = $derived(items.find(i => i.id === selId) ?? items[0] ?? null)
  const col = $derived(sel?.color || 'var(--orange)')
</script>

<section class="bph" style="--hc:{col}">
  {#if sel}
    <div class="bph-hero">
      <div class="bph-art" class:has-icon={!!sel.iconSrc} >
        {#if sel.iconSrc}<img src={sel.iconSrc} alt="" />{:else}<i class="ti {sel.icon || 'ti-puzzle'}"></i>{/if}
      </div>
      <div class="bph-meta">
        <h2 class="bph-name">{sel.name}</h2>
        <div class="bph-sub" class:live={sel.live}>{sel.sub}</div>
        {#if sel.kind === 'pack' && offers[sel.id]}
          <div class="bph-acts">
            <button class="btn btn-ghost bph-open" onclick={() => onoffer?.(sel)}>
              <i class="ti ti-device-gamepad-2"></i> {t('pad.bp.getMod')}
            </button>
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <div class="bph-empty">
      <i class="ti ti-packages"></i>
      <div>{t('instances.empty')}</div>
    </div>
  {/if}

  <div class="bph-shelf" data-pad-shelf>
    {#each items as it, i (it.kind + it.id)}
      <button
        class="bph-card" class:sel={sel?.id === it.id} class:live={it.live}
        style="--pc:{it.color || 'var(--orange)'}"
        data-pad
        data-pad-default={i === 0 ? '' : undefined}
        data-pack-id={it.kind === 'pack' ? it.id : undefined}
        data-folder-id={it.kind === 'folder' ? it.id : undefined}
        onfocus={() => { selId = it.id; onselect?.(it) }}
        onclick={() => onopen(it)}
        oncontextmenu={(e) => { e.preventDefault(); onmenu(e, it) }}
      >
        <span class="bph-ic">
          {#if it.iconSrc}<img src={it.iconSrc} alt="" />{:else}<i class="ti {it.icon || (it.kind === 'folder' ? 'ti-folder' : 'ti-puzzle')}"></i>{/if}
        </span>
        <span class="bph-cn">{it.name}</span>
      </button>
    {/each}
    <button class="bph-card bph-new" data-pad onclick={oncreate}>
      <span class="bph-ic"><i class="ti ti-plus"></i></span>
      <span class="bph-cn">{t('instances.create')}</span>
    </button>
  </div>

  {#if sel}
    <div class="bph-keys" aria-hidden="true">
      <span><ControllerGlyph name="south" size={22} /> {t('pad.open')}</span>
      {#if sel.kind === 'pack'}<span><ControllerGlyph name="west" size={22} /> {t('pad.menu')}</span>{/if}
    </div>
  {/if}
</section>

<style>
  .bph { display: flex; flex-direction: column; gap: 22px; min-height: 0; padding: 4px 6px 0; }
  .bph-hero {
    display: flex; align-items: center; gap: 28px; padding: 26px 30px; border-radius: 22px;
    background: radial-gradient(120% 140% at 0% 0%, color-mix(in srgb, var(--hc) 30%, var(--bg-card, #161616)), var(--bg-card, #161616) 70%);
    border: 1px solid color-mix(in srgb, var(--hc) 40%, transparent);
    transition: background .25s ease, border-color .25s ease;
  }
  .bph-art {
    width: 148px; height: 148px; flex: none; display: grid; place-items: center; border-radius: 28px; overflow: hidden;
    background: color-mix(in srgb, var(--hc) 20%, transparent); font-size: 72px; color: var(--hc);
  }
  .bph-art img { width: 100%; height: 100%; object-fit: cover; }
  .bph-meta { min-width: 0; display: flex; flex-direction: column; gap: 6px; }
  .bph-name { margin: 0; font-size: 34px; font-weight: 800; line-height: 1.1; color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bph-sub { font-size: 16px; color: var(--text-mute); }
  .bph-sub.live { color: var(--hc); font-weight: 700; }
  .bph-acts { display: flex; gap: 12px; margin-top: 14px; }
  .bph-play, .bph-open { height: 52px; padding: 0 28px; font-size: 18px; font-weight: 800; border-radius: 14px; gap: 10px; }
  .bph-empty { display: grid; place-items: center; gap: 10px; padding: 40px; font-size: 20px; color: var(--text-mute); }
  .bph-empty i { font-size: 56px; }

  .bph-shelf {
    display: flex; gap: 16px; overflow-x: auto; overflow-y: hidden; padding: 14px 6px 22px; scroll-snap-type: x proximity; scrollbar-width: none;
  }
  .bph-shelf::-webkit-scrollbar { display: none; }
  .bph-card {
    flex: none; width: 168px; display: flex; flex-direction: column; align-items: center; gap: 12px; padding: 18px 12px 14px;
    border-radius: 20px; font: inherit; color: var(--text); cursor: pointer; scroll-snap-align: center;
    background: var(--bg-card, #161616); border: 2px solid var(--border, rgba(255,255,255,.08));
    transition: transform .15s ease, border-color .15s ease, background .15s ease;
  }
  .bph-card.sel { border-color: color-mix(in srgb, var(--pc) 70%, transparent); }
  .bph-card:focus-visible, .bph-card:focus { transform: scale(1.08); background: color-mix(in srgb, var(--pc) 16%, var(--bg-card, #161616)); }
  .bph-card.live { box-shadow: 0 0 0 2px color-mix(in srgb, #4caf50 70%, transparent); }
  .bph-ic { width: 104px; height: 104px; display: grid; place-items: center; border-radius: 22px; overflow: hidden; font-size: 48px; color: var(--pc); background: color-mix(in srgb, var(--pc) 16%, transparent); }
  .bph-ic img { width: 100%; height: 100%; object-fit: cover; }
  .bph-cn { max-width: 100%; font-size: 15px; font-weight: 700; text-align: center; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bph-new { --pc: var(--text-mute); border-style: dashed; }
  .bph-keys { display: flex; gap: 24px; justify-content: center; font-size: 14px; font-weight: 600; color: var(--text-mute); }
  .bph-keys span { display: inline-flex; align-items: center; gap: 8px; }
  @media (prefers-reduced-motion: reduce) { .bph-card, .bph-hero { transition: none; } .bph-card:focus { transform: none; } }
</style>
