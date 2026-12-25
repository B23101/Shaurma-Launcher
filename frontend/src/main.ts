import { mount, tick } from 'svelte'
import App from './App.svelte'
import { App as Backend } from './lib/wails'
import { toast } from './lib/ui/toast.svelte'
import { t } from './lib/i18n.svelte'
import { initWindowCorners } from './lib/ui/windowCorners'
import { initColorPicker } from './lib/ui/colorPicker'
import { initScrollPanes } from './lib/ui/scrollPanes'
import { installClickGuard } from './lib/ui/clickGuard'

initWindowCorners()
initColorPicker()
initScrollPanes()
installClickGuard()

window.addEventListener('error', (e) => {
  if (!e?.message) return
  if (/^ResizeObserver loop/.test(e.message)) { e.stopImmediatePropagation(); return }
  let at = ''
  const st = e?.error?.stack ?? ''
  if (st) {
    const frame = st.split('\n').map((l: string) => l.trim()).find((l: string) => l.startsWith('at ') && !l.includes('vendor-') && !l.includes('svelte/internal'))
    if (frame) {
      const m = /at .*\(?((?:[a-zA-Z]:)?[^()]*\.(?:svelte|ts|js):\d+:\d+)/.exec(frame)
      if (m) at = ` [${m[1].split(/[\\/]/).pop()}]`
    }
  }
  if (!at && e.filename) at = ` [${e.filename.split(/[\\/]/).pop()}:${e.lineno}:${e.colno ?? 0}]`
  toast(t('error.withMessage', { message: e.message + at }), 'error')
})
window.addEventListener('unhandledrejection', (e) => {
  const msg = e?.reason?.message ?? String(e?.reason ?? '')
  if (!msg) return
  const st = (e?.reason?.stack ?? '').split('\n')[1]?.trim()
  toast(t('error.withMessage', { message: msg + (st ? ` [${st}]` : '') }), 'error')
})

// Усі зовнішні посилання (<a href="https://...">, зокрема згенеровані linkify:Html у ModpackPage та посилання сайдбару проєкту).
function openExternalLink(e: MouseEvent) {
  if (e.defaultPrevented || (e.type === 'auxclick' && e.button !== 1)) return
  const target = e.target instanceof Element ? e.target.closest('a[href]') : null
  if (!target) return
  const href = target.getAttribute('href')
  if (!href) return
  let url: URL | null = null
  try {
    url = new URL(href, window.location.href)
  } catch {
    return
  }
  if (!url || (url.protocol !== 'http:' && url.protocol !== 'https:')) {
    e.preventDefault()
    return
  }
  if (url.origin === window.location.origin) return
  e.preventDefault()
  Backend.OpenExternal(url.href)
}
document.addEventListener('click', openExternalLink)
document.addEventListener('auxclick', openExternalLink)

const app = mount(App, {
  target: document.getElementById('app')!,
})

tick().then(() => setTimeout(() => { Backend.UIReady().catch(() => {}) }, 50))

export default app
