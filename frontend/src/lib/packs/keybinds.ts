// Клавіші Minecraft: з події клавіатури в назву ключа гри і назад у підпис.
import { t } from '../i18n.svelte'

export function keyEventToMc(e: KeyboardEvent): string | null {
  const code = e.code
  if (/^Key[A-Z]$/.test(code)) return 'key.keyboard.' + code.slice(3).toLowerCase()
  if (/^Digit[0-9]$/.test(code)) return 'key.keyboard.' + code.slice(5)
  if (/^F([1-9]|1[0-2])$/.test(code)) return 'key.keyboard.' + code.toLowerCase()
  const map: Record<string, string> = {
    Space: 'key.keyboard.space', Tab: 'key.keyboard.tab', Enter: 'key.keyboard.enter',
    Backspace: 'key.keyboard.backspace', Delete: 'key.keyboard.delete',
    Insert: 'key.keyboard.insert', Home: 'key.keyboard.home', End: 'key.keyboard.end',
    PageUp: 'key.keyboard.page.up', PageDown: 'key.keyboard.page.down',
    ArrowUp: 'key.keyboard.up', ArrowDown: 'key.keyboard.down',
    ArrowLeft: 'key.keyboard.left', ArrowRight: 'key.keyboard.right',
    ShiftLeft: 'key.keyboard.left.shift', ShiftRight: 'key.keyboard.right.shift',
    ControlLeft: 'key.keyboard.left.control', ControlRight: 'key.keyboard.right.control',
    AltLeft: 'key.keyboard.left.alt', AltRight: 'key.keyboard.right.alt',
    Backquote: 'key.keyboard.grave.accent',
    Minus: 'key.keyboard.minus', Equal: 'key.keyboard.equal',
    BracketLeft: 'key.keyboard.left.bracket', BracketRight: 'key.keyboard.right.bracket',
    Semicolon: 'key.keyboard.semicolon', Quote: 'key.keyboard.apostrophe',
    Comma: 'key.keyboard.comma', Period: 'key.keyboard.period', Slash: 'key.keyboard.slash',
    Backslash: 'key.keyboard.backslash',
    CapsLock: 'key.keyboard.caps.lock',
    NumpadAdd: 'key.keyboard.keypad.add', NumpadSubtract: 'key.keyboard.keypad.subtract',
    NumpadMultiply: 'key.keyboard.keypad.multiply', NumpadDivide: 'key.keyboard.keypad.divide',
    NumpadDecimal: 'key.keyboard.keypad.decimal', NumpadEnter: 'key.keyboard.keypad.enter',
    Numpad0: 'key.keyboard.keypad.0', Numpad1: 'key.keyboard.keypad.1', Numpad2: 'key.keyboard.keypad.2',
    Numpad3: 'key.keyboard.keypad.3', Numpad4: 'key.keyboard.keypad.4', Numpad5: 'key.keyboard.keypad.5',
    Numpad6: 'key.keyboard.keypad.6', Numpad7: 'key.keyboard.keypad.7', Numpad8: 'key.keyboard.keypad.8',
    Numpad9: 'key.keyboard.keypad.9',
  }
  return map[code] ?? null
}

export function formatKeyName(mcKey?: string): string {
  if (!mcKey || mcKey === 'key.keyboard.unknown') return t('defaults.key.none')
  if (mcKey.startsWith('key.mouse.')) {
    const m: Record<string, string> = { 'key.mouse.left': 'LMB', 'key.mouse.right': 'RMB', 'key.mouse.middle': 'MMB' }
    return m[mcKey] ?? mcKey
  }
  const symbolNames: Record<string, string> = {
    'key.keyboard.grave.accent': '`', 'key.keyboard.minus': '-', 'key.keyboard.equal': '=',
    'key.keyboard.left.bracket': '[', 'key.keyboard.right.bracket': ']',
    'key.keyboard.semicolon': ';', 'key.keyboard.apostrophe': "'",
    'key.keyboard.comma': ',', 'key.keyboard.period': '.', 'key.keyboard.slash': '/',
    'key.keyboard.backslash': '\\',
    'key.keyboard.keypad.add': 'Num +', 'key.keyboard.keypad.subtract': 'Num -',
    'key.keyboard.keypad.multiply': 'Num *', 'key.keyboard.keypad.divide': 'Num /',
    'key.keyboard.keypad.decimal': 'Num .', 'key.keyboard.keypad.enter': 'Num Enter',
  }
  if (symbolNames[mcKey]) return symbolNames[mcKey]
  return mcKey.replace('key.keyboard.', '').split('.').map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join(' ')
}
