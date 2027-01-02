import type { Gray, Found, Quad } from './find'
import type { Read } from './read'
import type { Answer, Ask } from './worker'

/** The reader in its worker. It answers one question after the other. */
export function startReader() {
  const w = new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' })
  const open = new Map<number, (a: Answer) => void>()
  let last = 0
  w.onmessage = ({ data }: MessageEvent<Answer>) => { open.get(data.id)?.(data); open.delete(data.id) }
  w.onerror = (e) => { e.preventDefault(); for (const [id, done] of open) done({ id, error: e.message || 'the reader stopped' }); open.clear() }
  const ask = (a: Omit<Extract<Ask, { picture: Gray }>, 'id'> | Omit<Extract<Ask, { quads: Quad[] }>, 'id'> | Omit<Extract<Ask, { corners: Quad }>, 'id'>, move: Transferable[] = []) => new Promise<Answer>((done, fail) => {
    const id = ++last
    open.set(id, (r) => (r.error ? fail(new Error(r.error)) : done(r)))
    w.postMessage({ ...a, id } as Ask, move)
  })
  return {
    find: async (picture: Gray): Promise<Found[]> => (await ask({ picture }, [picture.data.buffer as ArrayBuffer])).found!,
    read: async (quads: Quad[]): Promise<Read | null> => (await ask({ quads })).read!,
    readAt: async (corners: Quad): Promise<Read | null> => (await ask({ corners })).read!,
    stop: () => w.terminate(),
  }
}
export type Reader = ReturnType<typeof startReader>
