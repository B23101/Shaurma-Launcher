const windowVisibility = $state({ visible: true })

export { windowVisibility }

// Функція-читач булевого стану (для нових компонентів).
export function isWindowVisible(): boolean {
  return windowVisibility.visible
}

if (typeof document !== 'undefined') {
  windowVisibility.visible = !document.hidden
  document.addEventListener('visibilitychange', () => {
    windowVisibility.visible = !document.hidden
  })
}
