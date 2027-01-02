/** Opens a picture, and shows the board in it from above. */
import { useEffect, useRef } from 'react'
import { at, mapOf, type Gray, type Quad } from './find'

/** The picture that he picked on the page before this one. */
let waiting: File | null = null
export const give = (f: File) => { waiting = f }
export const taken = () => { const f = waiting; waiting = null; return f }

const isPicture = (f: File) => f.type.startsWith('image/') || /\.(hei[cf]|jpe?g|png|webp|gif|avif|bmp)$/i.test(f.name)

/** Calls back with a picture that is pasted or dropped anywhere on the page. */
export function usePicture(got: (f: File) => void) {
  const to = useRef(got)
  to.current = got
  useEffect(() => {
    const pick = (d: DataTransfer | null) => [...(d?.files ?? [])].find(isPicture)
    const paste = (e: ClipboardEvent) => {
      const f = pick(e.clipboardData)
      // Text that was copied with a picture of itself is text.
      if (!f || e.clipboardData?.getData('text/plain').trim()) return
      e.preventDefault()
      to.current(f)
    }
    const over = (e: DragEvent) => { if (e.dataTransfer?.types.includes('Files')) e.preventDefault() }
    const drop = (e: DragEvent) => {
      const f = pick(e.dataTransfer)
      if (!f) return
      e.preventDefault()
      to.current(f)
    }
    document.addEventListener('paste', paste)
    document.addEventListener('dragover', over)
    document.addEventListener('drop', drop)
    return () => { document.removeEventListener('paste', paste); document.removeEventListener('dragover', over); document.removeEventListener('drop', drop) }
  }, [])
}

/** The picture the right way up and no larger than the search needs: a photo of a phone would fill its memory. */
const most = 2000

export async function open(file: Blob): Promise<HTMLCanvasElement> {
  const url = URL.createObjectURL(file), img = new Image()
  try {
    img.src = url
    await img.decode()
    // A drawing without a size of its own has none here.
    const w = img.naturalWidth || 1000, h = img.naturalHeight || 1000, by = Math.min(1, most / Math.max(w, h))
    const c = document.createElement('canvas')
    c.width = Math.max(1, Math.round(w * by)); c.height = Math.max(1, Math.round(h * by))
    const x = c.getContext('2d', { willReadFrequently: true })!
    x.fillStyle = '#fff' // behind a picture that is see-through
    x.fillRect(0, 0, c.width, c.height)
    x.imageSmoothingQuality = 'high'
    x.drawImage(img, 0, 0, c.width, c.height)
    return c
  } finally { URL.revokeObjectURL(url); img.src = '' }
}

export function grayOf(c: HTMLCanvasElement): Gray {
  const d = c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data, data = new Float32Array(c.width * c.height)
  for (let i = 0, k = 0; i < data.length; i++, k += 4) data[i] = 0.299 * d[k] + 0.587 * d[k + 1] + 0.114 * d[k + 2]
  return { data, w: c.width, h: c.height }
}

/** The board of the picture alone, straight and square. */
export function straight(c: HTMLCanvasElement, quad: Quad, size = 480): HTMLCanvasElement {
  const m = mapOf(quad), from = c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data
  const out = document.createElement('canvas')
  out.width = out.height = size
  const x = out.getContext('2d')!, to = x.createImageData(size, size)
  for (let j = 0, k = 0; j < size; j++) for (let i = 0; i < size; i++, k += 4) {
    const p = m ? at(m, ((i + 0.5) / size) * 8, ((j + 0.5) / size) * 8) : { x: 0, y: 0 }
    const px = Math.min(c.width - 1.001, Math.max(0, p.x - 0.5)), py = Math.min(c.height - 1.001, Math.max(0, p.y - 0.5))
    const x0 = Math.floor(px), y0 = Math.floor(py), ax = px - x0, ay = py - y0, a = (y0 * c.width + x0) * 4, b = a + (c.width > 1 ? 4 : 0), d = a + (c.height > 1 ? c.width * 4 : 0), e = d + (b - a)
    for (let n = 0; n < 3; n++) to.data[k + n] = (from[a + n] * (1 - ax) + from[b + n] * ax) * (1 - ay) + (from[d + n] * (1 - ax) + from[e + n] * ax) * ay
    to.data[k + 3] = 255
  }
  x.putImageData(to, 0, 0)
  return out
}
