// Заокруглені кути вікна там, де система їх не робить: Linux і Windows 10. У Windows 11 це робить сама система.
// Оболонка робить безрамкові вікна прозорими, а тут сторінка обрізається по радіусу.
import { Window } from '/wails/runtime.js'
import './windowCorners.css'

/** Перша версія платформи, з якою браузерний рушій представляє Windows 11. */
const WINDOWS_11 = 13

async function needed(): Promise<'linux' | 'windows' | ''> {
  const ua = navigator.userAgent
  if (/Linux/.test(ua) && !/Android/.test(ua)) return 'linux'
  const data = (navigator as { userAgentData?: { platform: string; getHighEntropyValues(k: string[]): Promise<{ platformVersion?: string }> } }).userAgentData
  if (data?.platform !== 'Windows') return ''
  const v = parseInt((await data.getHighEntropyValues(['platformVersion'])).platformVersion ?? '')
  return v > 0 && v < WINDOWS_11 ? 'windows' : ''
}

export async function initWindowCorners() {
  const os = await needed().catch(() => '')
  if (!os) return
  const root = document.documentElement
  root.classList.add('round-window', 'round-' + os)
  // Розгорнуте вікно — без заокруглень, інакше в кутах екрана видно робочий стіл.
  const sync = async () => {
    try {
      root.classList.toggle('win-max', (await Window.IsMaximised()) || (await Window.IsFullscreen()))
    } catch { /* без рантайму лишаємо заокруглення */ }
  }
  window.addEventListener('resize', sync)
  void sync()
}
