// Експорт логу консолі у .txt і вивантаження на mclo.gs — спільні для консолей збірки та сервера.
import { App } from '../wails'
import { toast, dismissToast, confirmDialog } from '../ui/toast.svelte'
import { t } from '../i18n.svelte'

const errText = (e: unknown) => (e instanceof Error ? e.message : String(e))

export async function saveLogText(getText: () => string | Promise<string>) {
  try {
    const path = await App.SaveConsoleLog(await getText())
    if (!path) return
    // У тості лише назва файлу: теку відкриває кнопка.
    const name = path.split(/[\\/]/).pop() || path
    toast(
      t('console.savedTo', { path: name }),
      'success',
      5000,
      { label: t('console.openFolder'), onClick: () => App.RevealPath(path).catch(() => {}) },
    )
  } catch (e) {
    toast(t('error.withMessage', { message: errText(e) }), 'error')
  }
}

// Перед вивантаженням гравець завжди підтверджує дію.
export async function shareLogText(getText: () => string | Promise<string>) {
  const ok = await confirmDialog(
    t('console.shareWarningTitle'),
    t('console.shareWarningText', { service: 'mclo.gs' }),
    { confirmLabel: t('console.shareYes'), cancelLabel: t('cancel'), danger: true },
  )
  if (!ok) return
  const progress = toast(t('console.shareUploading'), 'info', 0)
  try {
    const url = await App.UploadConsoleLog(await getText())
    toast(t('console.shareDone'), 'success')
    App.OpenExternal(url)
  } catch (e) {
    toast(t('console.shareError', { message: errText(e) }), 'error')
  } finally {
    dismissToast(progress)
  }
}
