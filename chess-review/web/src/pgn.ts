import { Chess } from 'chess.js'
import type { Mark } from './api'
import { roster, type Tags } from './tags'
import { emptyDoc, numberOf, startFen, type Doc, type Node } from './tree'

const nag: Record<string, string> = { '!': '$1', '?': '$2', '!!': '$3', '??': '$4', '!?': '$5', '?!': '$6' }
const unknown: Record<string, string> = { Date: '????.??.??', Result: '*' }

/** A comment with its arrows and circles. A PGN has no way to write a } in one. */
function comment(note: string | undefined, marks: Mark[] | undefined): string {
  const draw = (name: string, list: Mark[]) => (list.length ? `[%${name} ${list.map((m) => m.color[0].toUpperCase() + m.from + (m.to ?? '')).join(',')}]` : '')
  const text = (note ?? '').replace(/\s+/g, ' ').trim().replaceAll('{', '(').replaceAll('}', ')').replaceAll('[%', '[ %')
  const all = [draw('csl', marks?.filter((m) => !m.to) ?? []) + draw('cal', marks?.filter((m) => m.to) ?? []), text].filter(Boolean).join(' ')
  return all && `{ ${all} }`
}

/** The moves of a list as text: the first goes on, and the others stand in brackets after it. */
function movetext(list: Node[], out: string[]) {
  let number = true // the next move needs its number, also for Black
  for (; list.length; list = list[0].next) {
    const write = (n: Node) => {
      const at = numberOf(n)
      out.push(at.white || number ? `${at.n}${at.white ? '.' : '...'} ${n.san}` : n.san)
      if (n.glyph && nag[n.glyph]) out.push(nag[n.glyph])
      const c = comment(n.note, n.marks)
      if (c) out.push(c)
      return !!c
    }
    const [main, ...others] = list
    number = write(main) || others.length > 0
    for (const o of others) {
      // A variation is a line of its own, which starts with this one move.
      const inner: string[] = []
      movetext([{ ...o }], inner)
      inner[0] = `(${inner[0]}`
      inner[inner.length - 1] += ')'
      out.push(...inner)
    }
  }
}

/** An analysis as a PGN: its headers, moves, variations, comments and marks. */
export function writePGN(doc: Doc): string {
  const tags: Tags = { ...doc.tags }
  delete tags.SetUp
  delete tags.FEN
  const known = Object.fromEntries(roster.map((k) => [k, tags[k] || unknown[k] || '?']))
  const head = Object.entries({ ...known, ...tags, ...known, ...(doc.fen !== startFen && { SetUp: '1', FEN: doc.fen }) })
    .map(([k, v]) => `[${k} "${v.replace(/\s+/g, ' ').replaceAll('\\', '\\\\').replaceAll('"', '\\"')}"]`)
  const words: string[] = []
  const first = comment(doc.note, doc.marks)
  if (first) words.push(first)
  movetext(doc.next, words)
  words.push(known.Result)
  const lines = ['']
  for (const w of words) {
    const last = lines[lines.length - 1]
    if (last && last.length + 1 + w.length > 80) lines.push(w)
    else lines[lines.length - 1] = last ? `${last} ${w}` : w
  }
  return `${head.join('\n')}\n\n${lines.join('\n')}\n`
}

/** A PGN of one line, in SAN or UCI: of a study, or the answer of a puzzle. */
export function linePGN(tags: Tags, moves: { move: string; note?: string; marks?: Mark[] }[], fen = startFen): string {
  const doc = { ...emptyDoc(fen), tags }, chess = new Chess(fen)
  let list = doc.next
  for (const { move, note, marks } of moves) {
    const uci = move.match(/^([a-h][1-8])([a-h][1-8])([qrbn])?$/)
    const m = chess.move(uci ? { from: uci[1], to: uci[2], promotion: uci[3] } : move)
    const n: Node = { san: m.san, uci: m.lan, fen: chess.fen(), note, marks, next: [] }
    list.push(n)
    list = n.next
  }
  return writePGN(doc)
}
