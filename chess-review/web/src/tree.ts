import { Chess } from 'chess.js'
import type { Mark } from './api'
import type { Tags } from './tags'

/** A move with what he wrote on it. The first of next goes on with the line, the others are variations. */
export interface Node { san: string; uci: string; fen: string; glyph?: string; note?: string; marks?: Mark[]; next: Node[] }

export interface Doc {
  fen: string
  tags?: Tags
  note?: string
  marks?: Mark[]
  next: Node[]
  flipped?: boolean
  at?: number[]
}

/** The index in next at each step from the start; empty is the start. */
export type Path = number[]

export const startFen = new Chess().fen()
export const emptyDoc = (fen = startFen): Doc => ({ fen, next: [], ...(fen.split(' ')[1] === 'b' && { flipped: true }) })

/** The moves from the start to a path. */
export function along(doc: Doc, path: Path): Node[] {
  const out: Node[] = []
  let list = doc.next
  for (const i of path) {
    if (!list[i]) break
    out.push(list[i])
    list = list[i].next
  }
  return out
}

/** The move at a path, or the doc itself at the start. */
export const at = (doc: Doc, path: Path): Doc | Node => along(doc, path).at(-1) ?? doc

/** A path that is there: a doc from storage can name a move that is not. */
export const valid = (doc: Doc, path: Path | undefined): Path => (path ?? []).slice(0, along(doc, path ?? []).length)

/** The end of the line that goes on from a path. */
export function toEnd(doc: Doc, path: Path): Path {
  const out = [...path]
  for (let n = at(doc, path); n.next.length; n = n.next[0]) out.push(0)
  return out
}

/** A copy of the doc with a change at a path. */
export function edit(doc: Doc, path: Path, change: (n: Doc | Node) => Doc | Node): Doc {
  const go = (n: Doc | Node, depth: number): Doc | Node => {
    if (depth === path.length) return change(n)
    const next = [...n.next]
    next[path[depth]] = go(next[path[depth]], depth + 1) as Node
    return { ...n, next }
  }
  return go(doc, 0) as Doc
}

/** Plays a move at a path. A move that is there already is no second one. */
export function playAt(doc: Doc, path: Path, uci: string): { doc: Doc; path: Path; san: string; isNew: boolean } | null {
  const here = at(doc, path)
  const known = here.next.findIndex((n) => n.uci === uci)
  if (known >= 0) return { doc, path: [...path, known], san: here.next[known].san, isNew: false }
  const chess = new Chess(here.fen)
  let san: string
  try {
    san = chess.move({ from: uci.slice(0, 2), to: uci.slice(2, 4), promotion: uci[4] }).san
  } catch { return null }
  const node: Node = { san, uci, fen: chess.fen(), next: [] }
  return { doc: edit(doc, path, (n) => ({ ...n, next: [...n.next, node] })), path: [...path, here.next.length], san, isNew: true }
}

/** Takes out a move with everything after it. */
export function remove(doc: Doc, path: Path): { doc: Doc; path: Path } {
  const up = path.slice(0, -1), i = path.at(-1)!
  return { doc: edit(doc, up, (n) => ({ ...n, next: n.next.filter((_, k) => k !== i) })), path: up }
}

/** Makes the line to a path the main one. */
export function toMain(doc: Doc, path: Path): { doc: Doc; path: Path } {
  path.forEach((i, depth) => {
    if (i) doc = edit(doc, path.slice(0, depth).map(() => 0), (n) => ({ ...n, next: [n.next[i], ...n.next.filter((_, k) => k !== i)] }))
  })
  return { doc, path: path.map(() => 0) }
}

/** The number of a move, by the position after it: 12. or 12... */
export function numberOf(n: Node): { n: number; white: boolean } {
  const f = n.fen.split(' ')
  const white = f[1] === 'b'
  return { n: Number(f[5]) - (white ? 0 : 1), white }
}

/** A line of the engine in notation, with the number before each move that needs one. */
export function readLine(fen: string, pv: string[], most = 16): { uci: string; san: string; number: string }[] {
  const chess = new Chess(fen)
  const out = []
  for (const uci of pv.slice(0, most)) {
    const f = chess.fen().split(' ')
    try {
      const san = chess.move({ from: uci.slice(0, 2), to: uci.slice(2, 4), promotion: uci[4] }).san
      out.push({ uci, san, number: f[1] === 'w' ? `${f[5]}.` : out.length ? '' : `${f[5]}...` })
    } catch { break }
  }
  return out
}

/** How a game ends in a position, or nothing when it goes on. */
export function ending(chess: Chess): string {
  const other = chess.turn() === 'w' ? 'Black' : 'White'
  if (chess.isCheckmate()) return `Checkmate. ${other} wins.`
  if (chess.isStalemate()) return 'Stalemate. The game is a draw.'
  if (chess.isInsufficientMaterial()) return 'Neither side can give mate. The game is a draw.'
  return ''
}

/** The chance of White to win in percent, by the formula of Lichess. */
export function winOf(l: { cp?: number; mate?: number }): number {
  if (l.mate !== undefined) return l.mate > 0 ? 100 : 0
  const cp = Math.max(-1000, Math.min(1000, l.cp ?? 0))
  return 50 + 50 * (2 / (1 + Math.exp(-0.00368208 * cp)) - 1)
}
