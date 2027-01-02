import { expect, it } from 'vitest'
import { parseInfo, Reports } from './engine'
import { castles, problem } from './position'
import { along, at, emptyDoc, numberOf, playAt, readLine, remove, startFen, toEnd, toMain, valid, winOf, type Doc, type Path } from './tree'

/** Plays moves from a path, as he does on the board. */
function play(doc: Doc, path: Path, ...ucis: string[]) {
  for (const u of ucis) ({ doc, path } = playAt(doc, path, u)!)
  return { doc, path }
}
const sans = (d: Doc, p: Path) => along(d, p).map((n) => n.san).join(' ')

it('keeps the line and adds variations', () => {
  const a = play(emptyDoc(), [], 'e2e4', 'e7e5', 'g1f3')
  const b = play(a.doc, [0], 'c7c5', 'g1f3')
  expect(sans(b.doc, b.path)).toBe('e4 c5 Nf3')
  expect(b.path).toEqual([0, 1, 0])
  expect(sans(b.doc, toEnd(b.doc, []))).toBe('e4 e5 Nf3')
  // A move that is there is found again, and an illegal one changes nothing.
  const c = playAt(b.doc, [0], 'e7e5')!
  expect([c.isNew, c.path, c.doc === b.doc]).toEqual([false, [0, 0], true])
  expect(playAt(b.doc, [], 'e2e5')).toBeNull()
  // The old doc is the same as before, so undo is there for free.
  expect(at(a.doc, [0]).next).toHaveLength(1)

  const main = toMain(b.doc, b.path)
  expect(sans(main.doc, toEnd(main.doc, []))).toBe('e4 c5 Nf3')
  expect(sans(main.doc, [0, 1, 0])).toBe('e4 e5 Nf3')
  const gone = remove(main.doc, [0, 0])
  expect(sans(gone.doc, toEnd(gone.doc, []))).toBe('e4 e5 Nf3')
  expect(valid(gone.doc, [0, 1, 0])).toEqual([0])
})

it('numbers moves from any position', () => {
  const d = play(emptyDoc('4k3/8/8/8/8/8/4P3/4K3 b - - 0 31'), [], 'e8e7', 'e2e4')
  expect(d.doc.flipped).toBe(true)
  expect(along(d.doc, d.path).map(numberOf)).toEqual([{ n: 31, white: false }, { n: 32, white: true }])
  expect(readLine(startFen, ['e2e4', 'e7e5', 'g1f3', 'e1e5']).map((m) => m.number + m.san)).toEqual(['1.e4', 'e5', '2.Nf3'])
})

it('reads only whole reports of the engine', () => {
  const info = (d: number, at: number, score: string, pv: string) => parseInfo(`info depth ${d} seldepth 9 multipv ${at} score ${score} nodes 9 nps 500000 pv ${pv}`)!
  const r = new Reports(2)
  expect(r.add(info(7, 1, 'cp 30', 'e2e4 e7e5'))).toBeNull()
  expect(r.add(info(7, 2, 'cp 20', 'd2d4'))?.map((l) => l.pv[0])).toEqual(['e2e4', 'd2d4'])
  // Stopped in the middle of depth 8: d2d4 would stand there twice.
  expect(r.add(info(8, 1, 'cp 35', 'd2d4'))).toBeNull()
  expect(r.add(info(7, 2, 'cp 30', 'e2e4'))).toBeNull()
  expect(r.add(info(9, 1, 'cp 35 lowerbound', 'd2d4'))).toBeNull()
  expect(r.add(info(9, 2, 'cp 30', 'e2e4'))).toBeNull()
  // A mate is more than any score, and a worse line never stands first.
  expect(r.add(info(10, 1, 'mate 3', 'd2d4'))).toBeNull()
  expect(r.add(info(10, 2, 'cp 900', 'e2e4'))).toHaveLength(2)
  expect(r.add(info(11, 1, 'mate -3', 'd2d4'))).toBeNull()
  expect(r.add(info(11, 2, 'cp -900', 'e2e4'))).toBeNull()
  expect([parseInfo('info string hello'), parseInfo('info depth 5 currmove e2e4'), parseInfo('bestmove e2e4')]).toEqual([null, null, null])
})

it('turns a score into the chance of White', () => {
  expect([winOf({ cp: 0 }), winOf({ mate: 2 }), winOf({ mate: -1 }), Math.round(winOf({ cp: 100 }))]).toEqual([50, 100, 0, 59])
})

it('knows what is wrong with a position', () => {
  expect(problem(startFen)).toBe('')
  expect(problem('8/8/8/8/8/8/8/4K3 w - - 0 1')).toBe('Black needs a king.')
  expect(problem('P3k3/8/8/8/8/8/8/4K3 w - - 0 1')).toContain('pawn')
  expect(problem('4k3/8/8/8/8/8/4R3/4K3 w - - 0 1')).toContain("Black's move")
  expect(problem('4k3/8/8/8/8/8/4R3/4K3 b - - 0 1')).toBe('')
  expect(castles('r3k3/8/8/8/8/8/8/R3K2R')).toEqual(['K', 'Q', 'q'])
})
