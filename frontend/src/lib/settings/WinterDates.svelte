<script lang="ts">
  import StSelect from '../ui/StSelect.svelte'
  import { getLanguage, t } from '../i18n.svelte'
  import { DEFAULT_END, DEFAULT_START, daysInMonth } from '../winter/season'

  let { start, end, onchange }: { start: string; end: string; onchange: (key: string, value: string) => void } = $props()

  const pad = (n: number) => String(n).padStart(2, '0')
  const months = $derived.by(() => {
    const f = new Intl.DateTimeFormat(getLanguage() === 'en' ? 'en' : 'uk', { month: 'long' })
    return Array.from({ length: 12 }, (_, i) => ({ value: pad(i + 1), label: f.format(new Date(2000, i, 1)) }))
  })
  const days = (month: string) =>
    Array.from({ length: daysInMonth(Number(month)) }, (_, i) => ({ value: pad(i + 1), label: String(i + 1) }))

  const fields = $derived([
    { key: 'winterStart', value: start || DEFAULT_START },
    { key: 'winterEnd', value: end || DEFAULT_END },
  ])

  function pick(key: string, month: string, day: string) {
    // 31 → лютий: день підрізається до довжини місяця.
    onchange(key, `${month}-${pad(Math.min(Number(day), daysInMonth(Number(month))))}`)
  }
</script>

<div class="wd">
  {#each fields as f (f.key)}
    {@const [month, day] = f.value.split('-')}
    <div class="wd-pair">
      <div class="wd-day">
        <StSelect value={day} options={days(month)} minWidth="0" ariaLabel={t('st.x.winterDates')}
                  onchange={(v) => pick(f.key, month, v)} />
      </div>
      <div class="wd-month">
        <StSelect value={month} options={months} minWidth="0" ariaLabel={t('st.x.winterDates')}
                  onchange={(v) => pick(f.key, v, day)} />
      </div>
    </div>
  {/each}
</div>

<style>
  .wd { display: flex; flex-direction: column; align-items: flex-end; gap: 6px; }
  .wd-pair { display: flex; gap: 6px; }
  .wd-day { width: 68px; display: flex; flex-direction: column; }
  .wd-month { width: 124px; display: flex; flex-direction: column; }
  /* Загальний min-width кнопки вибору тут завеликий: поля вилазили за картку. */
  .wd :global(.st-select-btn) { min-width: 0; }
</style>
