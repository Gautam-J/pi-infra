/** Finds and reads boards beside the page, so that the page stays quick. */
import screens from './chess-tiles-v2.onnx?url'
import books from './chess-tiles-print-v1.onnx?url'
import { findBoards, type Found, type Gray, type Quad } from './find'
import { model } from './model'
import { readAt, readFound, type Model, type Read } from './read'

export type Ask = { id: number; picture: Gray } | { id: number; quads: Quad[] } | { id: number; corners: Quad }
export type Answer = { id: number; found?: Found[]; read?: Read | null; error?: string }

let picture: Gray | null = null
let models: Promise<Model[]> | null = null
const load = () => (models ??= Promise.all([screens, books].map(async (url) => {
  const r = await fetch(url)
  if (!r.ok) throw new Error(`status ${r.status}`)
  return model(new Uint8Array(await r.arrayBuffer()))
})).catch((e) => { models = null; throw e }))

self.onmessage = async ({ data }: MessageEvent<Ask>) => {
  const answer = (a: Omit<Answer, 'id'>) => self.postMessage({ id: data.id, ...a } satisfies Answer)
  try {
    if ('picture' in data) {
      picture = data.picture
      load().catch(() => {}) // it comes in while the board is searched
      answer({ found: findBoards(picture) })
    } else {
      answer({ read: 'quads' in data ? await readFound(picture!, data.quads, await load()) : await readAt(picture!, data.corners, await load()) })
    }
  } catch (e) { answer({ error: String(e) }) }
}
