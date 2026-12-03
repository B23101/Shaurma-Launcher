// sanitizeHtml — білий список для стороннього HTML/Markdown, який лаунчер вставляє через {@html}: описи CurseForge/Modrinth, вікі.
export interface SanitizeOptions {
	baseUrl?: string
	videoPosters?: boolean
	videoLabel?: string
}

// normalizeYouTubeEmbed — будь-яке посилання YouTube.
export function normalizeYouTubeEmbed(u: string): string {
	const m = /(?:youtube\.com\/(?:watch\?(?:[^#]*&)?v=|embed\/|shorts\/|live\/)|youtu\.be\/)([A-Za-z0-9_-]{6,})/i.exec(u)
	if (m) return `https://www.youtube-nocookie.com/embed/${m[1]}`
	const host = /^https?:\/\/([^/?#]+)/i.exec(u)?.[1]?.toLowerCase() ?? ''
	if (host === 'youtube.com' || host === 'www.youtube.com' || host.endsWith('.youtube.com')) {
		const qv = /[?&]v=([A-Za-z0-9_-]{6,})/i.exec(u)
		if (qv) return `https://www.youtube-nocookie.com/embed/${qv[1]}`
	}
	return ''
}

export function sanitizeHtml(html: string, opts: SanitizeOptions = {}): string {
	const videoPosters = opts.videoPosters ?? false
	const videoLabel = opts.videoLabel ?? 'Video'
	const allowedTags = new Set([
		'p', 'div', 'span', 'br', 'hr',
		'h1', 'h2', 'h3', 'h4', 'h5', 'h6',
		'ul', 'ol', 'li', 'blockquote', 'pre', 'code',
		'input',
		'table', 'thead', 'tbody', 'tr', 'th', 'td',
		'img', 'a', 'b', 'strong', 'i', 'em', 'u', 's', 'del', 'sub', 'sup', 'small',
		'iframe',
	])
	const safeUrl = (v: string) => /^(https?:|mailto:|tel:|#|\/|data:image\/(png|jpe?g|gif|webp);)/i.test(v.trim())
	const iframeSrcAllowed = (v: string) => {
		const m = /^https?:\/\/([^/]+)/i.exec(v.trim())
		if (!m) return false
		const host = m[1].toLowerCase()
		return host === 'www.youtube.com' || host === 'youtube.com' ||
			host === 'www.youtube-nocookie.com' || host === 'youtube-nocookie.com' ||
			host === 'youtu.be' || host === 'player.vimeo.com' || host === 'vimeo.com'
	}
	try {
		const doc = new DOMParser().parseFromString(html, 'text/html')
		const root = doc.body
		const headings = new Set<string>()
		const walk = (el: Element) => {
			for (const child of Array.from(el.children)) {
				const tag = child.tagName.toLowerCase()
				if (!allowedTags.has(tag)) {
					child.remove()
					continue
				}
				if (tag === 'iframe') {
					const src = child.getAttribute('src') ?? ''
					if (!iframeSrcAllowed(src)) {
						child.remove()
						continue
					}
					for (const attr of Array.from(child.attributes)) {
						if (attr.name.toLowerCase() !== 'src') child.removeAttribute(attr.name)
					}
					const norm = normalizeYouTubeEmbed(src)
					if (norm) child.setAttribute('src', norm)
					child.setAttribute('loading', 'lazy')
					child.setAttribute('allowfullscreen', '')
					child.setAttribute('title', 'Video')
					child.setAttribute('referrerpolicy', 'no-referrer')
					walk(child)
					continue
				}
				if (tag === 'input') {
					const type = (child.getAttribute('type') ?? '').toLowerCase()
					if (type !== 'checkbox') {
						child.remove()
						continue
					}
					for (const attr of Array.from(child.attributes)) {
						const name = attr.name.toLowerCase()
						if (name !== 'type' && name !== 'checked' && name !== 'disabled') {
							child.removeAttribute(attr.name)
						}
					}
					child.setAttribute('disabled', '')
					continue
				}
				if (tag === 'a') {
					const href = child.getAttribute('href') ?? ''
					const embed = videoPosters ? normalizeYouTubeEmbed(href) : ''
					if (embed) {
						const id = /embed\/([A-Za-z0-9_-]{6,})/.exec(embed)?.[1] ?? ''
						const textLen = (child.textContent ?? '').trim().length
						if (id && textLen <= 60) {
							const poster = doc.createElement('div')
							poster.className = 'mp-body-video'
							poster.setAttribute('data-yt', id)
							poster.setAttribute('role', 'button')
							poster.setAttribute('tabindex', '0')
							const img = doc.createElement('img')
							img.src = `https://i.ytimg.com/vi/${id}/hqdefault.jpg`
							img.setAttribute('alt', '')
							img.setAttribute('loading', 'lazy')
							const play = doc.createElement('span')
							play.className = 'mp-body-video-play'
							const ic = doc.createElement('i')
							ic.className = 'ti ti-player-play-filled'
							play.appendChild(ic)
							poster.appendChild(img)
							poster.appendChild(play)
							child.replaceWith(poster)
							continue
						}
					}
				}
				for (const attr of Array.from(child.attributes)) {
					const name = attr.name.toLowerCase()
					if (name.startsWith('on') || name === 'style' || name === 'srcdoc' ||
						name === 'formaction' || name === 'xlink:href' || name === 'xmlns' ||
						name === 'autoplay' || name.startsWith('data-')) {
						child.removeAttribute(attr.name)
						continue
					}
					if (name === 'href' || name === 'src' || name === 'action') {
						let value = attr.value.trim()
						if (opts.baseUrl && value && !value.startsWith('#')) {
							try { value = new URL(value, opts.baseUrl).href } catch { value = '' }
						}
						const v = value.toLowerCase()
						if (!safeUrl(value)) {
							child.removeAttribute(attr.name)
							continue
						}
						let dec = ''
						try { dec = decodeURIComponent(value) } catch { dec = value }
						if (/^\s*(javascript|vbscript|data:text\/html|data:application\/x)/i.test(dec) ||
							/^(java\s*script|vb\s*script|data\s*:\s*text\s*\/\s*html)/i.test(v)) {
							child.removeAttribute(attr.name)
							continue
						}
						child.setAttribute(name, value)
					}
					if (name === 'target' && attr.value.toLowerCase() !== '_blank') {
						child.removeAttribute(attr.name)
					}
				}
				if (tag === 'a') {
					child.setAttribute('target', '_blank')
					child.setAttribute('rel', 'noreferrer noopener')
				}
				if (tag === 'img') {
					child.setAttribute('loading', 'lazy')
					child.setAttribute('decoding', 'async')
				}
				if (opts.baseUrl && /^h[1-6]$/.test(tag)) {
					const base = child.id || (child.textContent ?? '').trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').replace(/\s+/g, '-')
					if (base) {
						let id = base
						for (let i = 1; headings.has(id); i++) id = base + '-' + i
						headings.add(id)
						child.id = id
					}
				}
				walk(child)
			}
		}
		walk(root)
		let out = root.innerHTML
		if (videoPosters) {
			out = out.replace(
				/<iframe[^>]*src="https:\/\/www\.youtube-nocookie\.com\/embed\/([A-Za-z0-9_-]{6,})"[^>]*><\/iframe>/gi,
				(_m, id: string) =>
					`<div class="mp-body-video" data-yt="${id}" role="button" tabindex="0" aria-label="${videoLabel}">` +
					`<img src="https://i.ytimg.com/vi/${id}/hqdefault.jpg" alt="" loading="lazy" />` +
					`<span class="mp-body-video-play"><i class="ti ti-player-play-filled"></i></span></div>`,
			)
		}
		return out
	} catch {
		return ''
	}
}

const SVG_TAGS = new Set(['svg', 'g', 'path', 'circle', 'ellipse', 'rect', 'line', 'polyline', 'polygon', 'defs', 'lineargradient', 'radialgradient', 'stop', 'clippath', 'mask', 'title', 'desc', 'symbol'])
const SVG_ATTRS = /^(xmlns|version|viewbox|width|height|fill|fill-rule|fill-opacity|stroke|stroke-width|stroke-linecap|stroke-linejoin|stroke-miterlimit|stroke-dasharray|stroke-dashoffset|stroke-opacity|opacity|d|cx|cy|r|rx|ry|x|y|x1|y1|x2|y2|points|transform|class|id|offset|stop-color|stop-opacity|clip-path|clip-rule|mask|gradientunits|gradienttransform|preserveaspectratio|aria-hidden|role)$/

// sanitizeSvg пропускає лише прості фігури SVG: без скриптів, зовнішніх посилань і обробників подій.
export function sanitizeSvg(svg: string): string {
	try {
		const doc = new DOMParser().parseFromString(svg, 'image/svg+xml')
		const root = doc.documentElement
		if (root.nodeName.toLowerCase() !== 'svg' || doc.getElementsByTagName('parsererror').length) return ''
		const cleanAttrs = (el: Element) => {
			for (const attr of Array.from(el.attributes)) {
				const value = attr.value.toLowerCase()
				if (!SVG_ATTRS.test(attr.name.toLowerCase()) || /url\(\s*['"]?\s*[^#'"\s]/.test(value) || value.includes('javascript:')) {
					el.removeAttribute(attr.name)
				}
			}
		}
		const walk = (el: Element) => {
			for (const child of Array.from(el.children)) {
				if (!SVG_TAGS.has(child.tagName.toLowerCase())) {
					child.remove()
					continue
				}
				cleanAttrs(child)
				walk(child)
			}
		}
		cleanAttrs(root)
		walk(root)
		return new XMLSerializer().serializeToString(root)
	} catch {
		return ''
	}
}
