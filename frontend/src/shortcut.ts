import { mount } from 'svelte'
import './style.css'
import ShortcutLaunchWindow from './lib/launch/ShortcutLaunchWindow.svelte'
import { initWindowCorners } from './lib/ui/windowCorners'

initWindowCorners()

document.body.style.margin = '0'
document.body.style.overflow = 'hidden'

const app = mount(ShortcutLaunchWindow, {
  target: document.getElementById('app')!,
})

export default app
