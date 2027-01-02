import { expect, it } from 'vitest'
import { linePGN, writePGN } from './pgn'
import { edit, emptyDoc, playAt, type Doc, type Path } from './tree'

const play = (doc: Doc, path: Path, ...ucis: string[]) => {
  for (const u of ucis) { const r = playAt(doc, path, u)!; doc = r.doc; path = r.path }
  return { doc, path }
}

it('writes an analysis as a PGN', () => {
  let { doc } = play(emptyDoc(), [], 'e2e4', 'e7e5', 'g1f3', 'b8c6')
  doc = play(doc, [0], 'c7c5', 'g1f3').doc // 1... c5 2. Nf3
  doc = play(doc, [], 'd2d4').doc
  doc = edit(doc, [0], (n) => ({ ...n, glyph: '!', note: 'The {best}\n\nmove [%x]', marks: [{ color: 'green', from: 'e4' }, { color: 'red', from: 'd1', to: 'h5' }] }))
  doc = edit(doc, [0, 1], (n) => ({ ...n, glyph: '!?' }))
  doc.note = 'Start'
  doc.tags = { White: 'A "x" \\ B', Result: '1-0', Link: 'https://x.y', FEN: 'old' }
  expect(writePGN(doc)).toBe(`[Event "?"]
[Site "?"]
[Date "????.??.??"]
[Round "?"]
[White "A \\"x\\" \\\\ B"]
[Black "?"]
[Result "1-0"]
[Link "https://x.y"]

{ Start } 1. e4 $1 { [%csl Ge4][%cal Rd1h5] The (best) move [ %x] } (1. d4)
1... e5 (1... c5 $5 2. Nf3) 2. Nf3 Nc6 1-0
`)
})

it('writes a position and a line from it', () => {
  const fen = '6k1/5ppp/8/8/8/8/5PPP/3R2K1 b - - 0 30'
  expect(writePGN(emptyDoc(fen))).toContain(`[SetUp "1"]\n[FEN "${fen}"]\n\n*\n`)
  expect(linePGN({ Event: 'x' }, [{ move: 'h7h6' }, { move: 'Rd8+', note: 'so' }, { move: 'g8h7' }], fen)).toMatch(/\n\n30\.\.\. h6 31\. Rd8\+ \{ so \} 31\.\.\. Kh7 \*\n$/)
  expect(linePGN({}, [{ move: 'a7a8q' }], '8/P6k/8/8/8/8/8/K7 w - - 0 1')).toContain('1. a8=Q *')
})
