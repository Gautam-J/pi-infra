/**
 * Reads the pieces on a board in a picture.
 *
 * The two models are those of fenshot (https://github.com/scoriiu/fenshot, MIT,
 * see README.md here): one knows the boards of the sites, the
 * other printed books. Each gets the 64 squares as 32 by 32 pixels of grey and
 * says how likely each piece is. As in fenshot, the two are averaged, and a
 * square that stays below 0.7 is one that he has to check.
 */
import { at, findBoards, mapOf, type Gray, type Quad } from './find'

const side = 256, tile = side / 8
/** The answers of the models, in their order. */
const pieces = '.KQRBNPkqrbnp'
export const sure = 0.7

/** What a model says: for each of the 64 squares, a1 first, how likely each of the 13 answers is. */
export type Model = (tiles: Float32Array) => Promise<Float32Array>
export interface Read {
  /** The pieces as the picture shows them, from the top left: as if White were at the bottom. */
  board: string
  /** How sure each square is, in the same order. */
  sure: number[]
  /** All of it together, for choosing between places. */
  mean: number
  /** Another place close by gave other pieces nearly as surely. */
  contested?: boolean
  /** Where it was read. */
  quad: Quad
}

/** The board seen from above, in the light of white paper, from 0 to 1. */
export function flatten(g: Gray, quad: Quad): Float32Array | null {
  const m = mapOf(quad)
  if (!m) return null
  // Several looks for one pixel where the board is large in the picture.
  const unit = Math.hypot(quad[1].x - quad[0].x, quad[1].y - quad[0].y) / side, n = Math.min(4, Math.max(1, Math.round(unit)))
  const v = new Float32Array(side * side)
  for (let y = 0; y < side; y++) {
    for (let x = 0; x < side; x++) {
      let sum = 0
      for (let j = 0; j < n; j++) {
        for (let i = 0; i < n; i++) {
          const p = at(m, (x + (i + 0.5) / n) / tile, (y + (j + 0.5) / n) / tile)
          const px = Math.min(g.w - 1, Math.max(0, p.x - 0.5)), py = Math.min(g.h - 1, Math.max(0, p.y - 0.5)), x0 = Math.floor(px), y0 = Math.floor(py), x1 = Math.min(g.w - 1, x0 + 1), y1 = Math.min(g.h - 1, y0 + 1), ax = px - x0, ay = py - y0
          sum += (g.data[y0 * g.w + x0] * (1 - ax) + g.data[y0 * g.w + x1] * ax) * (1 - ay) + (g.data[y1 * g.w + x0] * (1 - ax) + g.data[y1 * g.w + x1] * ax) * ay
        }
      }
      v[y * side + x] = sum / (n * n)
    }
  }
  const light = brightest(v)
  for (let i = 0; i < v.length; i++) v[i] = Math.min(1, v[i] / Math.max(8, light[i]))
  return v
}

/** The bright part around each pixel, which is what the light does: the brightest of a square and a bit, made smooth. */
function brightest(v: Float32Array): Float32Array {
  const reach = 20
  let a = mean(v, 1)
  for (const across of [true, false]) {
    const o = new Float32Array(a.length)
    for (let y = 0; y < side; y++) {
      for (let x = 0; x < side; x++) {
        let top = 0
        for (let k = Math.max(0, (across ? x : y) - reach); k <= Math.min(side - 1, (across ? x : y) + reach); k++) top = Math.max(top, across ? a[y * side + k] : a[k * side + x])
        o[y * side + x] = top
      }
    }
    a = o
  }
  return mean(mean(a, 16), 16)
}
function mean(v: Float32Array, reach: number): Float32Array {
  for (const across of [true, false]) {
    const o = new Float32Array(v.length)
    for (let l = 0; l < side; l++) {
      const get = (k: number) => { const c = Math.min(side - 1, Math.max(0, k)); return across ? v[l * side + c] : v[c * side + l] }
      let sum = 0
      for (let k = -reach; k <= reach; k++) sum += get(k)
      for (let k = 0; k < side; k++) { o[across ? l * side + k : k * side + l] = sum / (2 * reach + 1); sum += get(k + reach + 1) - get(k - reach) }
    }
    v = o
  }
  return v
}

/** The squares one after the other, a1 first, as the models want them. */
function tiles(v: Float32Array): Float32Array {
  const o = new Float32Array(side * side)
  let n = 0
  for (let rank = 7; rank >= 0; rank--) for (let file = 0; file < 8; file++) for (let y = 0; y < tile; y++) {
    const from = (rank * tile + y) * side + file * tile
    o.set(v.subarray(from, from + tile), n)
    n += tile
  }
  return o
}

const best = (p: Float32Array, square: number) => { let b = 0; for (let k = 1; k < 13; k++) if (p[square * 13 + k] > p[square * 13 + b]) b = k; return b }

/** Two queens of one colour and none of the other: mostly one of them is read in the wrong colour. */
function queens(found: number[], p: Float32Array, conf: number[]) {
  for (const [mine, other] of [[2, 8], [8, 2]]) {
    const on = found.flatMap((k, i) => (k === mine ? [i] : []))
    if (on.length !== 2 || found.includes(other)) continue
    const [turn, stay] = [...on].sort((a, b) => p[b * 13 + other] - p[a * 13 + other]), v = p[turn * 13 + other]
    if (v >= 0.1 || (v >= 0.03 && v >= 3 * p[stay * 13 + other])) { found[turn] = other; conf[turn] = Math.min(conf[turn], sure - 0.01) }
  }
}

async function once(g: Gray, quad: Quad, models: Model[]): Promise<Read | null> {
  const flat = flatten(g, quad)
  if (!flat) return null
  const t = tiles(flat), seen: Float32Array[] = []
  for (const m of models) seen.push(await m(t))
  const p = new Float32Array(64 * 13)
  for (const s of seen) for (let i = 0; i < p.length; i++) p[i] += s[i] / seen.length
  const squares = Array.from({ length: 64 }, (_, i) => i), found = squares.map((i) => best(p, i))
  const conf = squares.map((i) => p[i * 13 + found[i]])
  // Where the first model is sure of the whole board and the other agrees, its word is enough.
  if (squares.every((i) => seen[0][i * 13 + found[i]] >= sure && seen.every((s) => best(s, i) === found[i]))) squares.forEach((i) => { conf[i] = Math.max(conf[i], seen[0][i * 13 + found[i]]) })
  const mean = conf.reduce((a, b) => a + b, 0) / 64
  queens(found, p, conf)
  const order = squares.map((i) => (7 - (i >> 3)) * 8 + (i & 7)) // from the top left
  return { board: order.map((i) => pieces[found[i]]).join(''), sure: order.map((i) => conf[i]), mean, quad }
}

/** Reads the board at the likeliest of the places. */
export async function readBoard(g: Gray, quads: Quad[], models: Model[]): Promise<Read | null> {
  let top: Read | null = null
  const all: Read[] = []
  for (const q of quads) {
    const r = await once(g, q, models)
    if (!r) continue
    all.push(r)
    if (!top || r.mean > top.mean) top = r
    if (kings(r) && Math.min(...r.sure) >= 0.9) break
  }
  if (top && all.some((r) => r.board !== top.board && r.mean > top.mean - 0.03)) return { ...top, contested: true }
  return top
}
/** Reads the board at corners that are about right. */
export const readAt = (g: Gray, corners: Quad, models: Model[]) => readBoard(g, findBoards(g, corners)[0].quads, models)

/** Reads a board that was found. Squares that are hard to read often mean that the corners are a bit off, so they get a second try. */
export async function readFound(g: Gray, quads: Quad[], models: Model[]): Promise<Read | null> {
  const r = await readBoard(g, quads, models)
  if (!r || Math.min(...r.sure) >= sure) return r
  const again = await readAt(g, r.quad, models)
  return again && again.mean > r.mean ? again : r
}
const kings = (r: Read) => r.board.split('K').length === 2 && r.board.split('k').length === 2

/** A board of 64 signs as the first part of a FEN. */
export const placement = (b: string) => (b.match(/.{8}/g) ?? []).map((r) => r.replace(/\.+/g, (e) => String(e.length))).join('/')

/**
 * Whether White stands at the bottom. Its pawns start low on its own side, and
 * its king mostly stays there. Where that says little, as in an endgame, it is
 * White, since puzzles are mostly printed so.
 */
export function whiteBelow(b: string): boolean {
  const rows = (p: string) => [...b].flatMap((c, i) => (c === p ? [i >> 3] : []))
  const mean = (a: number[]) => a.reduce((x, y) => x + y, 0) / a.length
  const w = rows('P'), k = rows('p'), [wk = 4] = rows('K'), [bk = 4] = rows('k')
  return (w.length && k.length ? (mean(w) - mean(k)) * Math.min(3, w.length, k.length) : 0) + (wk - bk) / 2 >= -1
}

/** The same pieces seen from the other side. */
export const turned = (b: string) => [...b].reverse().join('')
