import type { Color } from '../api'
import { material } from '../lib'

const roles = { q: 'queen', r: 'rook', b: 'bishop', n: 'knight', p: 'pawn' }

/** What this side is ahead by: the pieces it has more of, and the points. */
export function Material({ fen, color }: { fen: string; color: Color }) {
  const { ahead, points } = material(fen, color)
  if (!ahead.length) return null
  return (
    <span className="material" aria-label={points > 0 ? `${points} points ahead in material` : 'Other pieces, not more points'}>
      {/* The pieces of the board, small. White ones show on the dark page. */}
      <span className="cg-wrap" aria-hidden="true" dangerouslySetInnerHTML={{ __html: ahead.map((r) => `<piece class="${roles[r]} white"></piece>`).join('') }} />
      {points > 0 && <small>+{points}</small>}
    </span>
  )
}
