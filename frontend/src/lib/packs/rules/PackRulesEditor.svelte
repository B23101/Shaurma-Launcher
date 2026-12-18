<script lang="ts">
  import '../../settings/settings.css'
  import { t } from '../../i18n.svelte'
  import { tip as launcherTip } from '../../friends/tooltip'
  import StSelect, { type StOption } from '../../ui/StSelect.svelte'
  import { MODES, MODE_ICON, kindOf, type PackRules, type ValueRule, type RuleMode } from './packRules'

  let {
    rules = $bindable({}),
    optionKeys = [],
    configs = [],
    folders = [],
    showFolders = false,
    loadKeys,
  }: {
    rules?: PackRules
    optionKeys?: string[]
    configs?: string[]
    folders?: string[]
    showFolders?: boolean
    /** Параметри файлу гри (ключ → поточне значення) для підказок. */
    loadKeys?: (file: string) => Promise<Record<string, string>>
  } = $props()

  const optLabel = (k: string) => { const s = t('rules.opt.' + k); return s === 'rules.opt.' + k ? k : s }
  const modeOptions: StOption[] = MODES.map((m) => ({ value: m, label: t('rules.mode.' + m), icon: MODE_ICON[m], sub: t('rules.modeHint.' + m) }))

  const configRules = $derived((rules.values ?? []).map((r, i) => ({ r, i })).filter((x) => !!x.r.file))

  function setValues(list: ValueRule[]) { rules = { ...rules, values: list } }
  function patch(i: number, p: Partial<ValueRule>) {
    const list = [...(rules.values ?? [])]
    list[i] = { ...list[i], ...p }
    setValues(list)
  }
  function removeAt(i: number) { setValues((rules.values ?? []).filter((_, j) => j !== i)) }

  // options.txt: усі параметри файлу показуються одразу; правило створюється лише при зміні.
  let optionValues = $state<Record<string, string>>({})
  $effect(() => { loadKeys?.('').then((m) => { optionValues = m ?? {} }).catch(() => {}) })

  type OptionRow = { key: string; value: string; mode: RuleMode; hasRule: boolean }
  const optionRows = $derived.by((): OptionRow[] => {
    const ruleByKey = new Map<string, ValueRule>()
    for (const r of rules.values ?? []) {
      if (!r.file) ruleByKey.set(r.key, r)
    }
    const keys = Array.from(new Set([...Object.keys(optionValues), ...optionKeys, ...ruleByKey.keys()]))
    keys.sort((a, b) => {
      const ak = optLabel(a) !== a, bk = optLabel(b) !== b
      return ak === bk ? a.localeCompare(b) : ak ? -1 : 1
    })
    return keys.map((key) => {
      const r = ruleByKey.get(key)
      return {
        key,
        value: r ? (r.value ?? '') : (optionValues[key] ?? ''),
        mode: (r?.mode ?? 'default') as RuleMode,
        hasRule: !!r,
      }
    })
  })
  function setOption(key: string, p: Partial<ValueRule>) {
    const list = [...(rules.values ?? [])]
    const i = list.findIndex((v) => !v.file && v.key === key)
    if (i >= 0) list[i] = { ...list[i], ...p }
    else list.push({ key, value: optionValues[key] ?? '', mode: 'default', ...p })
    setValues(list)
  }
  function removeOption(key: string) {
    setValues((rules.values ?? []).filter((v) => v.file || v.key !== key))
  }
  const knownOptionOptions = $derived.by((): StOption[] => {
    const used = new Set(optionRows.map((r) => r.key))
    const keys = Array.from(new Set([...Object.keys(optionValues), ...optionKeys]))
    const nice = keys.filter((k) => !used.has(k)).sort((a, b) => a.localeCompare(b))
    return nice.slice(0, 400).map((k) => ({ value: k, label: optLabel(k), sub: optLabel(k) !== k ? k : optionValues[k] }))
  })
  function addOption(key: string) {
    key = key.trim()
    if (!key) return
    setValues([...(rules.values ?? []), { key, value: optionValues[key] ?? '', mode: 'default' }])
  }

  // Конфіги модів.
  let cfgFile = $state('')
  let cfgKeys = $state<Record<string, string>>({})
  const keyCache: Record<string, Record<string, string>> = {}
  async function keysFor(file: string): Promise<Record<string, string>> {
    if (!file || !loadKeys) return {}
    if (!keyCache[file]) keyCache[file] = (await loadKeys(file).catch(() => ({}))) ?? {}
    return keyCache[file]
  }
  $effect(() => { const f = cfgFile; keysFor(f).then((m) => { if (f === cfgFile) cfgKeys = m }) })
  const configOptions = $derived(configs.map((c) => ({ value: c, label: c })))
  const cfgKeyOptions = $derived(Object.entries(cfgKeys).slice(0, 500).map(([k, v]) => ({ value: k, label: k, sub: v })))
  function addConfig(key: string) {
    key = key.trim()
    if (!cfgFile || !key) return
    setValues([...(rules.values ?? []), { file: cfgFile, key, value: cfgKeys[key] ?? '', mode: 'once' }])
  }

  // Теки.
  const folderOptions = $derived(folders.map((f) => ({ value: f, label: f })))
  function addFolder(path: string) {
    path = path.trim().replace(/\\/g, '/').replace(/\/+$/, '')
    if (!path || (rules.folders ?? []).some((f) => f.path === path)) return
    rules = { ...rules, folders: [...(rules.folders ?? []), { path, clean: 'mirror' }] }
  }
  function patchFolder(i: number, p: Partial<{ clean: 'keep' | 'mirror'; pattern: string }>) {
    const list = [...(rules.folders ?? [])]
    list[i] = { ...list[i], ...p }
    rules = { ...rules, folders: list }
  }
  function removeFolder(i: number) { rules = { ...rules, folders: (rules.folders ?? []).filter((_, j) => j !== i) } }
  const cleanOptions: StOption[] = [
    { value: 'mirror', label: t('rules.clean.mirror'), icon: 'ti-trash', sub: t('rules.cleanHint.mirror') },
    { value: 'keep', label: t('rules.clean.keep'), icon: 'ti-shield', sub: t('rules.cleanHint.keep') },
  ]
</script>

{#snippet valueControl(r: ValueRule, i: number)}
  {@const k = r.file ? { type: 'text' as const } : kindOf(r.key)}
  {#if r.mode === 'remove'}
    <span class="pr-dim">{t('rules.removed')}</span>
  {:else if k.type === 'bool'}
    <button class="pr-switch" class:on={r.value === 'true'} role="switch" aria-checked={r.value === 'true'} aria-label={r.key}
            onclick={() => patch(i, { value: r.value === 'true' ? 'false' : 'true' })}></button>
  {:else if k.type === 'select'}
    <StSelect value={r.value ?? ''} minWidth="130px" ariaLabel={r.key}
              options={k.values.map((v) => ({ value: v, label: (() => { const s = t(`rules.val.${r.key}.${v.replace(/"/g, '')}`); return s.startsWith('rules.val.') ? v : s })() }))}
              onchange={(v) => patch(i, { value: v })} />
  {:else if k.type === 'num'}
    <input class="st-input mono pr-num" type="number" min={k.min} max={k.max} step={k.step ?? 1} value={r.value ?? ''}
           aria-label={r.key} onchange={(e) => patch(i, { value: (e.currentTarget as HTMLInputElement).value })} />
  {:else}
    <input class="st-input mono pr-text" type="text" value={r.value ?? ''} spellcheck="false" aria-label={r.key}
           onchange={(e) => patch(i, { value: (e.currentTarget as HTMLInputElement).value })} />
  {/if}
{/snippet}

{#snippet optionValueControl(row: OptionRow)}
  {@const k = kindOf(row.key)}
  {#if row.mode === 'remove'}
    <span class="pr-dim">{t('rules.removed')}</span>
  {:else if k.type === 'bool'}
    <button class="pr-switch" class:on={row.value === 'true'} role="switch" aria-checked={row.value === 'true'} aria-label={row.key}
            onclick={() => setOption(row.key, { value: row.value === 'true' ? 'false' : 'true' })}></button>
  {:else if k.type === 'select'}
    <StSelect value={row.value} minWidth="130px" ariaLabel={row.key}
              options={k.values.map((v) => ({ value: v, label: (() => { const s = t(`rules.val.${row.key}.${v.replace(/"/g, '')}`); return s.startsWith('rules.val.') ? v : s })() }))}
              onchange={(v) => setOption(row.key, { value: v })} />
  {:else if k.type === 'num'}
    <input class="st-input mono pr-num" type="number" min={k.min} max={k.max} step={k.step ?? 1} value={row.value}
           aria-label={row.key} onchange={(e) => setOption(row.key, { value: (e.currentTarget as HTMLInputElement).value })} />
  {:else}
    <input class="st-input mono pr-text" type="text" value={row.value} spellcheck="false" aria-label={row.key}
           onchange={(e) => setOption(row.key, { value: (e.currentTarget as HTMLInputElement).value })} />
  {/if}
{/snippet}

{#snippet optionRow(row: OptionRow)}
  <div class="st-row pr-row">
    <div class="st-row-text">
      <div class="st-row-name">{optLabel(row.key)}</div>
      <div class="st-row-hint mono">{row.key}</div>
    </div>
    <div class="st-row-ctl">
      {@render optionValueControl(row)}
      <StSelect value={row.mode} options={modeOptions} minWidth="150px" ariaLabel={t('rules.modeLabel')}
                onchange={(v) => setOption(row.key, { mode: v as RuleMode })} />
      {#if row.hasRule}
        <button class="icon-btn" aria-label={t('rules.delete')} use:launcherTip={t('rules.delete')} onclick={() => removeOption(row.key)}><i class="ti ti-x"></i></button>
      {:else}
        <span class="pr-del-ph" aria-hidden="true"></span>
      {/if}
    </div>
  </div>
{/snippet}

{#snippet ruleRow(r: ValueRule, i: number, title: string, sub: string)}
  <div class="st-row pr-row">
    <div class="st-row-text">
      <div class="st-row-name">{title}</div>
      <div class="st-row-hint mono">{sub}</div>
    </div>
    <div class="st-row-ctl">
      {@render valueControl(r, i)}
      <StSelect value={r.mode} options={modeOptions} minWidth="150px" ariaLabel={t('rules.modeLabel')}
                onchange={(v) => patch(i, { mode: v as RuleMode })} />
      <button class="icon-btn" aria-label={t('rules.delete')} use:launcherTip={t('rules.delete')} onclick={() => removeAt(i)}><i class="ti ti-x"></i></button>
    </div>
  </div>
{/snippet}

<div class="pr">
  <section class="st-card pr-card">
    <header class="pr-head"><i class="ti ti-adjustments"></i> options.txt</header>
    {#each optionRows as row (row.key)}
      {@render optionRow(row)}
    {/each}
    <div class="st-row pr-add">
      <div class="st-row-text"><div class="st-row-name">{t('rules.addOption')}</div></div>
      <div class="st-row-ctl">
        <StSelect value="" editable options={knownOptionOptions} placeholder={t('rules.optionPlaceholder')} minWidth="260px"
                  ariaLabel={t('rules.addOption')} onchange={addOption} />
      </div>
    </div>
  </section>

  <section class="st-card pr-card">
    <header class="pr-head"><i class="ti ti-settings-cog"></i> {t('rules.configs')}</header>
    {#each configRules as { r, i } (i)}
      {@render ruleRow(r, i, r.key, r.file ?? '')}
    {/each}
    <div class="st-row pr-add">
      <div class="st-row-text"><div class="st-row-name">{t('rules.addConfig')}</div></div>
      <div class="st-row-ctl wrap">
        <StSelect value={cfgFile} editable options={configOptions} placeholder="config/sodium-options.json" minWidth="240px"
                  ariaLabel={t('rules.configFile')} onchange={(v) => (cfgFile = v)} />
        <StSelect value="" editable options={cfgKeyOptions} placeholder={t('rules.keyPlaceholder')} minWidth="200px"
                  disabled={!cfgFile} ariaLabel={t('rules.key')} onchange={addConfig} />
      </div>
    </div>
  </section>

  {#if showFolders}
    <section class="st-card pr-card">
      <header class="pr-head"><i class="ti ti-folders"></i> {t('rules.folders')}</header>
      {#each rules.folders ?? [] as f, i (f.path)}
        <div class="st-row pr-row">
          <div class="st-row-text">
            <div class="st-row-name mono">{f.path}/</div>
            <div class="st-row-hint">{t('rules.cleanHint.' + f.clean)}</div>
          </div>
          <div class="st-row-ctl">
            {#if f.clean === 'mirror'}
              <input class="st-input mono pr-text" type="text" value={f.pattern ?? ''} placeholder="*.zip" aria-label={t('rules.pattern')}
                     use:launcherTip={t('rules.patternHint')} onchange={(e) => patchFolder(i, { pattern: (e.currentTarget as HTMLInputElement).value })} />
            {/if}
            <StSelect value={f.clean} options={cleanOptions} minWidth="170px" ariaLabel={t('rules.folders')} onchange={(v) => patchFolder(i, { clean: v as any })} />
            <button class="icon-btn" aria-label={t('rules.delete')} onclick={() => removeFolder(i)}><i class="ti ti-x"></i></button>
          </div>
        </div>
      {/each}
      <div class="st-row pr-add">
        <div class="st-row-text"><div class="st-row-name">{t('rules.addFolder')}</div></div>
        <div class="st-row-ctl">
          <StSelect value="" editable options={folderOptions} placeholder="baker/resources" minWidth="240px" ariaLabel={t('rules.addFolder')} onchange={addFolder} />
        </div>
      </div>
    </section>
  {/if}
</div>

<style>
  .pr { display: flex; flex-direction: column; gap: 12px; }
  .pr-card { padding: 0; overflow: visible; }
  .pr-head { display: flex; align-items: center; gap: 8px; padding: 12px 20px 4px; font: 700 12px var(--font-ui); color: var(--text-mute); text-transform: uppercase; letter-spacing: .4px; }
  .pr-del-ph { display: inline-block; width: 30px; height: 30px; flex: 0 0 auto; }
  .pr-dim { color: var(--text-dim); font-size: 12px; }
  .pr-num { width: 90px; }
  .pr-text { width: 160px; }
  .pr-add .st-row-name { color: var(--text-mute); font-weight: 500; }
  .mono { font-family: var(--font-mono); }
  .pr-switch { width: 38px; height: 22px; border-radius: 999px; border: none; background: var(--hover); position: relative; cursor: pointer; transition: background .15s; }
  .pr-switch::after { content: ''; position: absolute; left: 3px; top: 3px; width: 16px; height: 16px; border-radius: 50%; background: var(--text-mute); transition: transform .15s, background .15s; }
  .pr-switch.on { background: var(--orange); }
  .pr-switch.on::after { transform: translateX(16px); background: #fff; }
</style>
