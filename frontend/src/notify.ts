import { mount } from 'svelte'
import './style.css'
import NotifyPopup from './lib/layout/NotifyPopup.svelte'

document.documentElement.style.background = 'transparent'
document.body.style.background = 'transparent'
document.body.style.margin = '0'
document.body.style.overflow = 'hidden'
document.body.style.width = 'fit-content'

const app = mount(NotifyPopup, {
  target: document.getElementById('app')!,
})

export default app
