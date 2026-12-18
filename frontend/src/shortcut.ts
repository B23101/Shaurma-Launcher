import { mount } from 'svelte'
import './style.css'
import ShortcutLaunchWindow from './lib/launch/ShortcutLaunchWindow.svelte'
import { initLinuxCorners } from './lib/ui/linuxCorners'

initLinuxCorners()

document.body.style.margin = '0'
document.body.style.overflow = 'hidden'

const app = mount(ShortcutLaunchWindow, {
  target: document.getElementById('app')!,
})

export default app
