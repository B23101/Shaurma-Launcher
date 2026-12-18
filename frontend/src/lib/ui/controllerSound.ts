// Звуки інтерфейсу для геймпада (синтез WebAudio, без файлів): тік руху, підтвердження, назад, вкладки, запуск.
let ctx: AudioContext | null = null
const KEY = 'shaurma.padSound'

export function padSoundOn(): boolean {
  try { return localStorage.getItem(KEY) !== 'off' } catch { return true }
}
export function setPadSound(on: boolean) {
  try { localStorage.setItem(KEY, on ? 'on' : 'off') } catch { }
}

export type PadSound = 'move' | 'select' | 'back' | 'tab' | 'section' | 'open' | 'mode' | 'launch' | 'error'

function audio(): AudioContext | null {
  try {
    if (!ctx) {
      const AC = window.AudioContext ?? (window as any).webkitAudioContext
      if (!AC) return null
      ctx = new AC()
    }
    if (ctx.state === 'suspended') void ctx.resume()
    return ctx
  } catch { return null }
}

function tone(c: AudioContext, f: number, dur: number, o: { type?: OscillatorType; gain?: number; to?: number; at?: number } = {}) {
  const t0 = c.currentTime + (o.at ?? 0)
  const osc = c.createOscillator()
  const g = c.createGain()
  osc.type = o.type ?? 'sine'
  osc.frequency.setValueAtTime(f, t0)
  if (o.to) osc.frequency.exponentialRampToValueAtTime(o.to, t0 + dur)
  const peak = o.gain ?? 0.05
  g.gain.setValueAtTime(0.0001, t0)
  g.gain.exponentialRampToValueAtTime(peak, t0 + 0.008)
  g.gain.exponentialRampToValueAtTime(0.0001, t0 + dur)
  osc.connect(g).connect(c.destination)
  osc.start(t0)
  osc.stop(t0 + dur + 0.02)
}

let lastMove = 0

export function playPadSound(kind: PadSound) {
  if (!padSoundOn()) return
  const c = audio()
  if (!c) return
  switch (kind) {
    case 'move': {
      const n = performance.now()
      if (n - lastMove < 45) return
      lastMove = n
      tone(c, 1180, 0.035, { type: 'triangle', gain: 0.03, to: 980 })
      break
    }
    case 'select': tone(c, 660, 0.07, { type: 'triangle', gain: 0.05 }); tone(c, 990, 0.11, { type: 'triangle', gain: 0.05, at: 0.05 }); break
    case 'back': tone(c, 560, 0.09, { type: 'triangle', gain: 0.045, to: 360 }); break
    case 'tab': tone(c, 780, 0.05, { type: 'sine', gain: 0.045 }); tone(c, 1040, 0.07, { type: 'sine', gain: 0.04, at: 0.04 }); break
    case 'section': tone(c, 520, 0.06, { type: 'sine', gain: 0.05 }); tone(c, 780, 0.06, { type: 'sine', gain: 0.045, at: 0.05 }); tone(c, 1170, 0.09, { type: 'sine', gain: 0.04, at: 0.1 }); break
    case 'open': tone(c, 440, 0.08, { type: 'triangle', gain: 0.05 }); tone(c, 660, 0.08, { type: 'triangle', gain: 0.05, at: 0.06 }); tone(c, 880, 0.14, { type: 'triangle', gain: 0.045, at: 0.12 }); break
    case 'mode':
      tone(c, 160, 0.7, { type: 'sawtooth', gain: 0.025, to: 900 })
      tone(c, 523, 0.5, { type: 'sine', gain: 0.05, at: 0.45 }); tone(c, 784, 0.5, { type: 'sine', gain: 0.045, at: 0.5 }); tone(c, 1046, 0.7, { type: 'sine', gain: 0.04, at: 0.55 })
      break
    case 'launch':
      tone(c, 120, 0.9, { type: 'sawtooth', gain: 0.03, to: 1100 })
      tone(c, 659, 0.6, { type: 'triangle', gain: 0.05, at: 0.55 }); tone(c, 988, 0.8, { type: 'triangle', gain: 0.045, at: 0.6 })
      break
    case 'error': tone(c, 200, 0.16, { type: 'square', gain: 0.03 }); break
  }
}
