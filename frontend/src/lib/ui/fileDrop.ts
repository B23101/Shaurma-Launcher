import { on } from '../wails'

export interface FileDropOptions {
  onfiles: (paths: string[]) => void
  disabled?: boolean
}

let next = 0

/**
 * Приймає файли й теки, перетягнуті з провідника. Сторінка не бачить їхніх шляхів, тож вікно надсилає їх подією з
 * позначкою місця, на яке їх кинули. Підсвічування під час перетягування — клас file-drop-target-active.
 */
export function fileDrop(node: HTMLElement, options: FileDropOptions) {
  let opts = options
  const id = `d${++next}`
  const mark = () => {
    if (opts.disabled) node.removeAttribute('data-file-drop-target')
    else node.setAttribute('data-file-drop-target', id)
  }
  mark()
  const off = on('files:dropped', (e: { target?: string; paths?: string[] }) => {
    if (e?.target === id && !opts.disabled && e.paths?.length) opts.onfiles(e.paths)
  })
  return {
    update(o: FileDropOptions) { opts = o; mark() },
    destroy() { off(); node.removeAttribute('data-file-drop-target') },
  }
}
