// 2D-голова скіна: обидва слої (8,8)+(40,8) — той самий рендер, що у модалці «Скопіювати скін» (без верхнього шару деталі губляться).
export async function skinHeadDataUrl(skinDataUrl: string): Promise<string> {
  return new Promise((resolve) => {
    const img = new Image()
    img.onload = () => {
      try {
        const c = document.createElement('canvas')
        c.width = 52; c.height = 52
        const ctx = c.getContext('2d')
        if (!ctx) { resolve(''); return }
        ctx.imageSmoothingEnabled = false
        ctx.drawImage(img, 8, 8, 8, 8, 0, 0, 52, 52)
        ctx.drawImage(img, 40, 8, 8, 8, 0, 0, 52, 52)
        resolve(c.toDataURL('image/png'))
      } catch { resolve('') }
    }
    img.onerror = () => resolve('')
    img.src = skinDataUrl
  })
}

// Прямокутна «картка плаща»: передня панель (1,2,10,15) — та сама обрізка, що у списку плащів гардероба.
export async function capeFrontDataUrl(capeDataUrl: string): Promise<string> {
  return new Promise((resolve) => {
    const img = new Image()
    img.onload = () => {
      try {
        const c = document.createElement('canvas')
        c.width = 50; c.height = 60
        const ctx = c.getContext('2d')
        if (!ctx) { resolve(''); return }
        ctx.imageSmoothingEnabled = false
        ctx.drawImage(img, 1, 2, 10, 15, 0, 0, c.width, c.height)
        resolve(c.toDataURL('image/png'))
      } catch { resolve('') }
    }
    img.onerror = () => resolve('')
    img.src = capeDataUrl
  })
}
