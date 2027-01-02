import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { gunzipSync } from 'node:zlib'
import { describe, expect, test } from 'vitest'
import { castles } from '../position'
import { findBoards, type Gray, type Quad } from './find'
import { model } from './model'
import { placement, readBoard, sure, turned, whiteBelow } from './read'

const file = (n: string) => readFileSync(new URL(n, import.meta.url))
const gray = (n: string, w: number): Gray => { const b = gunzipSync(file(n)); return { data: Float32Array.from(b), w, h: b.length / w } }
const names = ['chess-tiles-v2.onnx', 'chess-tiles-print-v1.onnx']
const models = names.map((n) => model(new Uint8Array(file(n))))

test('the models are the ones of the README', () => {
  const readme = String(file('README.md'))
  for (const n of names) expect(readme).toContain(`${createHash('sha256').update(file(n)).digest('hex')}  ${n}`)
})

describe('a position from a picture', () => {
  test('a tilted photo of a book', async () => {
    const g = gray('test-photo.gz', 397), [board, ...more] = findBoards(g)
    expect(more).toEqual([])
    const r = (await readBoard(g, board.quads, models))!
    expect(placement(r.board)).toBe('1rbqkrn1/p1ppB1b1/5p1p/6p1/2pPPP2/5N2/P1N3PP/R1Q1KB1R')
    expect(Math.min(...r.sure)).toBeGreaterThan(sure)
    expect(whiteBelow(r.board)).toBe(true)
    expect(castles(placement(r.board))).toEqual(['K', 'Q'])
  }, 30_000)
  test('a screenshot', async () => {
    const g = gray('test-screen.gz', 229)
    const r = (await readBoard(g, findBoards(g)[0].quads, models))!
    expect(placement(r.board)).toBe('r1bq1b2/p3k1p1/8/8/1Pp5/P1P2P2/3P1PP1/RNBQKB2')
  }, 30_000)
  test('corners that he sets by hand, each a third of a square off', async () => {
    const g = gray('test-photo.gz', 397), his: Quad = [{ x: 91, y: 78 }, { x: 303, y: 84 }, { x: 313, y: 283 }, { x: 92, y: 313 }]
    const r = (await readBoard(g, findBoards(g, his)[0].quads, models))!
    expect(placement(r.board)).toBe('1rbqkrn1/p1ppB1b1/5p1p/6p1/2pPPP2/5N2/P1N3PP/R1Q1KB1R')
  }, 30_000)
  test('a picture without a board', () => {
    expect(findBoards({ data: new Float32Array(300 * 200).map((_, i) => (i * 7919) % 251), w: 300, h: 200 })).toEqual([])
    expect(findBoards({ data: new Float32Array(300 * 200).fill(255), w: 300, h: 200 })).toEqual([])
    expect(findBoards({ data: new Float32Array(4).fill(9), w: 2, h: 2 })).toEqual([])
  })
})

test('the side at the bottom', () => {
  const start = 'rnbqkbnrpppppppp' + '.'.repeat(32) + 'PPPPPPPPRNBQKBNR'
  expect(whiteBelow(start)).toBe(true)
  expect(whiteBelow(turned(start))).toBe(false)
  // Pawns that passed each other do not turn the board.
  expect(whiteBelow(['........', '........', '.P......', '..p..k..', '........', '.....K..', '........', '........'].join(''))).toBe(true)
  expect(placement(turned(turned(start)))).toBe('rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR')
})
