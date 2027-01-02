import { Chess, validateFen } from 'chess.js'

/** What is wrong with a position in one sentence, or nothing. */
export function problem(fen: string): string {
  const [board, turn, ...rest] = fen.split(' ')
  for (const [k, name] of [['K', 'White'], ['k', 'Black']]) {
    const n = board.split(k).length - 1
    if (n !== 1) return n ? `${name} has ${n} kings. One is right.` : `${name} needs a king.`
  }
  const rows = board.split('/')
  if (/p/i.test(rows[0] + rows[7])) return 'A pawn cannot stand on the first or last row.'
  for (const [set, name] of [[/[A-Z]/g, 'White'], [/[a-z]/g, 'Black']] as const) {
    const all = board.match(set) ?? []
    if (all.length > 16) return `${name} has more than 16 pieces.`
    if (all.filter((p) => p.toLowerCase() === 'p').length > 8) return `${name} has more than 8 pawns.`
  }
  const ok = validateFen(fen)
  if (!ok.ok) return 'This FEN is not complete.'
  // The side that just moved cannot have left its king in check.
  if (new Chess([board, turn === 'w' ? 'b' : 'w', rest[0], '-', '0', '1'].join(' ')).inCheck()) {
    return `${turn === 'w' ? 'Black' : 'White'} is in check, so it has to be ${turn === 'w' ? "Black's" : "White's"} move.`
  }
  return ''
}

/** The castling rights that the kings and rooks still allow. */
export function castles(board: string): string[] {
  const at = (row: number, file: number) => board.split('/')[row]?.replace(/\d/g, (d) => '.'.repeat(Number(d)))[file]
  return [['K', 7, 7], ['Q', 7, 0], ['k', 0, 7], ['q', 0, 0]].filter(([k, row, file]) => {
    const white = k === 'K' || k === 'Q'
    return at(row as number, 4) === (white ? 'K' : 'k') && at(row as number, file as number) === (white ? 'R' : 'r')
  }).map(([k]) => k as string)
}
