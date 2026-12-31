import type { Find } from './errand'
import { bondBy, suggest, sulking, type Memory, type Scene, type Thought, type Deed } from './mind'

/** Відповідь на слова гравця: думка і справа, яку треба виконати одразу. unknown — готової відповіді немає. */
export interface Answer { thought: Thought; deed?: Deed; unknown?: boolean }

const clean = (s: string) => s.toLowerCase().replace(/[’'`ʼ]/g, '').replace(/[^\p{L}\p{N}]+/gu, ' ').trim()

const PAGES: [string, string[]][] = [
  ['browser', ['браузер', 'browser', 'каталог', 'мод', 'шейдер', 'ресурспак', 'catalog', 'mod', 'shader', 'browse']],
  ['wardrobe', ['гардероб', 'скін', 'скин', 'плащ', 'wardrobe', 'skin', 'cape']],
  ['servers', ['сервер', 'server']],
  ['friends', ['друз', 'друг', 'чат', 'friend', 'chat']],
  ['analytics', ['статистик', 'stat', 'analytic']],
  ['settings', ['налаштув', 'настройк', 'setting', 'option']],
  ['instances', ['збірк', 'сборк', 'головн', 'pack', 'instance', 'home']],
]

/** Збірка, названа в тексті: спершу повна назва, далі — найдовший збіг слів. */
export function findPack(text: string, s: Scene) {
  const said = ` ${clean(text)} `
  const names = s.packs.map((p) => ({ p, name: clean(p.name) })).filter((x) => x.name)
  const whole = names.filter((x) => said.includes(` ${x.name} `)).sort((a, b) => b.name.length - a.name.length)[0]
  if (whole) return whole.p
  const words = said.trim().split(' ').filter((w) => w.length > 3)
  const score = (name: string) => name.split(' ').filter((w) => w.length > 3 && words.some((x) => x.startsWith(w.slice(0, 5)))).length
  const best = names.map((x) => ({ ...x, n: score(x.name) })).filter((x) => x.n).sort((a, b) => b.n - a.n)
  return best.length && best[0].n > (best[1]?.n ?? 0) ? best[0].p : undefined
}

const SECTIONS: [string, string[]][] = [
  ['content', ['мод', 'контент', 'шейдер', 'ресурспак', 'content', 'mod', 'shader', 'resourcepack']],
  ['worlds', ['світ', 'мир', 'world']],
  ['files', ['файл', 'теки', 'папк', 'file']],
  ['gallery', ['галере', 'скрін', 'скрин', 'знімк', 'gallery', 'screenshot']],
  ['console', ['консол', 'лог', 'console', 'log']],
  ['perf', ['пам', 'озп', 'оператив', 'продуктивн', 'производит', 'java', 'memory', 'ram', 'performance']],
  ['variants', ['варіант', 'вариант', 'variant']],
  ['servers', ['сервер', 'server']],
  ['basic', ['загальн', 'основн', 'общ', 'general', 'overview']],
  ['game', ['ігров', 'игров', 'game']],
]
const KINDS: [Find, RegExp][] = [
  ['modpack', /^(?:модпак|збірк|сборк|modpack)/iu], ['mod', /^(?:мод\p{L}{0,2}|mods?)$/iu], ['shader', /^(?:шейдер|shader)/iu],
  ['resourcepack', /^(?:ресурс|текстур|resource|texture)/iu], ['datapack', /^(?:датапак|datapack)/iu],
]

const ONE = '(?:мод|mod|шейдер\\p{L}*|shader|ресурспак|текстурпак|resource\\s?pack|датапак|datapack|модпак|modpack)\\s+\\S'

/** Що просять знайти в каталозі: «знайди мод Sodium для Моєї збірки». null — це не про каталог. */
const PUT = '(?:встанов\\p{L}*|постав\\p{L}*|установ\\p{L}*|закинь|додай|добавь|install|add|put)'
const WHO = '(?:(?:мені|мне|нам|me|його|її|его|её|it|будь ласка|пожалуйста|please|the)\\s+)?'
export function wanted(text: string, s: Scene): { name: string; type: Find; pack: string; install: boolean } | null {
  let ask = text.replace(/(?:^|\s)(?:у|в|на|in|on)\s+(?:the\s+)?(?:браузер\p{L}*|каталоз\p{L}*|каталог\p{L}*|modrinth|curseforge|browser|catalog)(?=\s|$|[.,!?])/giu, ' ')
  const online = ask !== text // названо каталог: «відкрий у браузері Sodium»
  const take = (verbs: string, what = '') => ask.match(new RegExp(`(?:${verbs})\\s+${WHO}((?:${what})\\s*.+)`, 'iu'))?.[1]
  // «Знайди Sodium і встанови на Create»: що знайти — до сполучника, куди поставити — після.
  let where = ''
  const both = ask.match(new RegExp(`^(.*?)(?:\\s*,)?\\s+(?:(?:і|та|й|и|and|then|потім|потом)\\s+)?${PUT}(?=\\s|$|[.,!?])(.*)$`, 'iu'))
  const FIND = 'знайди|знайти|найди|найти|пошукай|шукай|поищи|find|search(?:\\s+for)?|look\\s+for'
  let name = take(FIND)
  let install = false
  if (name && both) {
    ask = both[1]; where = both[2]; install = true
    name = take(FIND)
  }
  let loose = false // «постав Sodium на Create»: без слова «мод» розуміє, лише коли названо збірку
  if (!name && (name = take(PUT))) { install = true; loose = !online }
  // «Відкрий мод Sodium» — теж про каталог. А «відкрий моди» чи «відкрий збірку Create» — про своє.
  name ??= take('відкрий|покажи|скачай|завантаж|открой|open|show|download|get', online ? '' : ONE)
  if (!name) return null
  let type: Find = 'mod', named = false
  const first = name.trim().split(/\s+/)
  const kind = KINDS.find(([, re]) => re.test(first[0]))
  if (kind) { type = kind[0]; named = true; first.shift(); if (/^(?:пак|pack)$/iu.test(first[0] ?? '')) first.shift() }
  name = first.join(' ')
  let pack = type === 'modpack' ? '' : s.pack, target = where && type !== 'modpack' ? findPack(where, s) : undefined
  // «для …», «у …», «на …» наприкінці — збірка, якщо така є; інакше це частина назви.
  const tail = target ? null : name.match(/^(.+?)\s+(?:для|до|у|в|на|for|to|into|on)\s+(.+)$/iu)
  if (tail && type !== 'modpack' && (target = findPack(tail[2], s))) name = tail[1]
  if (target) pack = target.id
  if (loose && !named && !target) return null
  name = name.replace(/^[«"“”'\s]+|[»"“”'\s.!?,]+$/gu, '').slice(0, 80)
  if (!name || (!named && /^(?:друг|друз|friend)/iu.test(name))) return null
  return { name, type, pack, install }
}

export function answer(text: string, s: Scene, m: Memory, online: string[], now: number, rnd: () => number = Math.random): Answer {
  const said = clean(text), words = said.split(' ')
  // Слово впізнається за початком: закінчення в українській міняються.
  const any = (...stems: string[]) => stems.some((x) => (x.includes(' ') ? ` ${said} `.includes(` ${x}`) : words.some((w) => w.startsWith(x))))
  const say = (topic: string, vars?: Thought['vars'], motion?: string, deed?: Deed): Answer => ({ thought: { topic: 'r.' + topic, vars, motion }, deed })

  if (any('вибач', 'пробач', 'извини', 'прости', 'sorry')) {
    const was = sulking(m, now)
    m.sulkUntil = 0
    bondBy(m, was ? 2 : 0)
    return say(was ? 'forgive' : 'noOffence', undefined, 'wave')
  }
  if (any('мовчи', 'помовч', 'замовкни', 'тихо', 'молчи', 'quiet', 'shut up', 'silence')) return say('quiet', undefined, undefined, { kind: 'quiet' })
  if (sulking(m, now)) return say('sulk', undefined, 'crossed')
  bondBy(m, 0.5)

  const nick = text.match(/(?:мене звати|мене звуть|меня зовут|call me|my name is)\s+([\p{L}\p{N}_-]{2,24})/iu)?.[1]
  if (nick) { m.nick = nick; return say('nick', { nick }, 'wave') }

  if (any('хрестик', 'крестик', 'нолик', 'нулик', 'tictactoe') || any('tic tac')) return say('play', undefined, 'cheer', { kind: 'play' })
  const find = wanted(text, s)
  if (find) return say(find.install ? 'install' : 'find', { name: find.name }, undefined, { kind: 'find', ...find })
  if (any('екскурс', 'экскурс', 'проведи', 'покажи збірк', 'покажи сборк', 'покажи розділ', 'покажи раздел', 'пройдись', 'tour', 'show me around')) {
    const p = findPack(text, s)
    const pack = p?.id || s.pack
    return pack ? say('tour', undefined, undefined, { kind: 'section', pack, section: '' }) : say('tourWhere', undefined, 'think')
  }

  if (any('запусти', 'запускай', 'стартуй', 'увімкни', 'включи', 'launch', 'start ', 'run ')) {
    const p = findPack(text, s)
    if (p?.ready) return say('launch', { pack: p.name }, 'cheer', { kind: 'launch', pack: p.id })
    if (p && s.playing.includes(p.id)) return say('running', { pack: p.name }, 'look')
    if (p) return say('notReady', { pack: p.name }, 'think', { kind: 'open', pack: p.id })
    const idea = suggest(s, m, now, rnd)
    return idea ? { thought: idea } : say('noPack', undefined, 'think')
  }
  if (any('поклич', 'клич', 'запроси', 'позови', 'пригласи', 'invite') || (any('call') && any('friend'))) return say('come', undefined, 'wave', { kind: 'friend' })
  if (any('покатай', 'прокати', 'катай', 'катаєм', 'чіпляйся', 'вчепись', 'цепляйся', 'хапайся', 'hang on', 'grab my', 'ride')) return say('ride', undefined, undefined, { kind: 'ride' })
  if (any('велет', 'гігант', 'гигант', 'величез', 'giant', 'huge', 'стань велик', 'стань больш')) return say('giant', undefined, undefined, { kind: 'giant' })
  if (any('вкради', 'укради', 'поцуп', 'steal')) return say('steal', undefined, undefined, { kind: 'steal' })
  if (any('покрутись', 'крутнись', 'покружи', 'spin')) return say('dance', undefined, 'spin')
  if (any('присід', 'зарядк', 'приседа', 'squat', 'workout')) return say('sport', undefined, 'squat')
  if (any('засмій', 'посмій', 'смейся', 'laugh')) return say('laugh', undefined, 'laugh')
  if (any('поплещ', 'похлопай', 'clap')) return say('clap', undefined, 'clap')
  if (any('станц', 'танц', 'dance')) return say('dance', undefined, 'dance')
  if (any('сядь', 'посид', 'сиди', 'sit ')) return say('sit', undefined, 'sit')
  if (any('стрибн', 'стриба', 'прыг', 'jump')) return say('dance', undefined, 'cheer')
  if (any('поспи', 'лягай', 'спати', 'спать', 'sleep')) return say('sleep', undefined, 'sleep')

  if (any('відкрий', 'открой', 'покажи', 'перейди', 'open', 'show', 'go to')) {
    const p = findPack(text, s)
    // Розділ шукаємо поза назвою збірки: у ній самій може бути слово «світ» чи «сервер».
    const rest = (p ? said.replace(clean(p.name), ' ') : said).split(' ')
    const section = p || s.pack ? SECTIONS.find(([, stems]) => stems.some((x) => rest.some((w) => w.startsWith(x))))?.[0] : undefined
    if (section) return say('section', undefined, undefined, { kind: 'section', pack: p?.id ?? s.pack, section })
    if (p) return say('open', undefined, 'look', { kind: 'open', pack: p.id })
    const page = PAGES.find(([, stems]) => any(...stems))?.[0]
    if (page) return say('open', undefined, 'look', { kind: 'page', page })
  }
  if (any('у що', 'в що', 'во что', 'що пограти', 'що порадиш', 'порад', 'посовет', 'пограти', 'пограємо', 'зіграємо', 'поиграть', 'поиграем', 'what to play', 'suggest', 'recommend', 'lets play', 'нудно', 'скучно', 'bored')) {
    const idea = suggest(s, m, now, rnd)
    return idea ? { thought: idea } : say('noPack', undefined, 'think')
  }
  if (any('скільки', 'сколько', 'how much', 'how long', 'how many') && any('награ', 'грав', 'грал', 'годин', 'час', 'play', 'hour')) {
    const p = findPack(text, s), total = p ? p.seconds : s.packs.reduce((a, x) => a + x.seconds, 0)
    const top = [...s.packs].sort((a, b) => b.seconds - a.seconds)[0]
    if (total < 3600) return say('noTime', undefined, 'think')
    return p ? say('timePack', { pack: p.name, hours: Math.round(total / 3600) }, 'think') : say('time', { hours: Math.round(total / 3600), pack: top.name }, 'think')
  }
  if (any('хто', 'кто', 'who') && any('онлайн', 'мережі', 'сети', 'online')) return online.length ? say('friends', { names: online.slice(0, 5).join(', ') }, 'wave') : say('noFriends', undefined, 'think')
  if (any('котра година', 'который час', 'what time')) return say('clock', { time: new Date(now).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) }, 'look')
  if (any('вилет', 'вилітає', 'краш', 'вылет', 'crash', 'не запуска')) return say('crash', undefined, 'think')
  if (any('що ти вмієш', 'що вмієш', 'що ти можеш', 'что ты умеешь', 'что умеешь', 'допомож', 'помоги', 'help', 'what can you')) return say('help', undefined, 'wave')
  if (any('жарт', 'анекдот', 'пошути', 'шутк', 'joke')) return say('joke', undefined, 'cheer')
  if (any('як справи', 'як ти', 'як тебе справ', 'как дела', 'как ты', 'how are you', 'whats up')) return say(m.bond >= 40 ? 'howFriend' : 'how', undefined, 'wave')
  if (any('хто ти', 'як тебе звати', 'кто ты', 'как тебя зовут', 'who are you', 'your name')) return say('who', undefined, 'wave')
  if (any('дяку', 'спасиб', 'thank')) return say('thanks', undefined, 'cheer')
  if (any('люблю тебе', 'обожню', 'молодець', 'ти крут', 'ти класн', 'ти гарн', 'люблю тебя', 'молодец', 'love you', 'you are cool', 'awesome')) { bondBy(m, 1); return say('love', undefined, 'cheer') }
  if (any('дурень', 'дурна', 'дурак', 'ти дурн', 'ти туп', 'ти поган', 'ты туп', 'ты плох', 'stupid', 'dumb', 'idiot')) { bondBy(m, -2); return say('insult', undefined, 'sorry') }
  if (any('бувай', 'па па', 'до побачення', 'надобраніч', 'пока ', 'bye', 'good night')) return say('bye', undefined, 'wave')
  if (any('привіт', 'вітаю', 'хай ', 'здоров', 'привет', 'hello', 'hi ', 'hey ') && words.length < 6) return say('hello', undefined, 'wave')
  return { thought: { topic: 'r.what', motion: 'think' }, unknown: true }
}
