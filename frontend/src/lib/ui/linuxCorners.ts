// Заокруглені кути вікна на Linux (на Windows це робить сама система).
// Оболонка робить безрамкові вікна прозорими, а тут сторінка обрізається по радіусу.
import { Window } from '/wails/runtime.js'
import './linuxCorners.css'

export function initLinuxCorners() {
  const ua = navigator.userAgent
  if (!/Linux/.test(ua) || /Android/.test(ua)) return
  const root = document.documentElement
  root.classList.add('os-linux')
  // Розгорнуте вікно — без заокруглень, інакше в кутах екрана видно робочий стіл.
  const sync = async () => {
    try {
      root.classList.toggle('win-max', (await Window.IsMaximised()) || (await Window.IsFullscreen()))
    } catch { /* без рантайму лишаємо заокруглення */ }
  }
  window.addEventListener('resize', sync)
  void sync()
}
