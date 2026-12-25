import { mount } from 'svelte'
import './style.css'
import GameConsole from './lib/launch/GameConsole.svelte'
import ServerConsoleWindow from './lib/servers/ServerConsoleWindow.svelte'
import { initWindowActive } from './lib/ui/windowActive.svelte'
import { initWindowCorners } from './lib/ui/windowCorners'

initWindowCorners()

const params = new URLSearchParams(window.location.search)
const buildID = params.get('build') || ''
const serverID = params.get('server') || ''

const winParam = params.get('win') || ''
initWindowActive(winParam ? 'window:active:' + winParam : '')

const app = serverID
  ? mount(ServerConsoleWindow, {
      target: document.getElementById('app')!,
      props: { serverID },
    })
  : mount(GameConsole, {
      target: document.getElementById('app')!,
      props: { standalone: true, packID: buildID },
    })

export default app
