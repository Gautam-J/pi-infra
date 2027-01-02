import { Chessground } from '@lichess-org/chessground'
import type { Api } from '@lichess-org/chessground/api'
import type { Piece } from '@lichess-org/chessground/types'
import { createElement, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import type { Color } from '../api'
import { Back } from '../components/Back'
import { squareAt } from '../components/Board'
import { Share } from '../components/Share'
import { castles, problem } from '../position'
import { emptyDoc, startFen } from '../tree'
import { useOpenNew } from './Analyses'

type Tool = 'move' | 'erase' | Piece
const roles = ['king', 'queen', 'rook', 'bishop', 'knight', 'pawn'] as const
const same = (a: Tool, b: Tool) => a === b || (typeof a === 'object' && typeof b === 'object' && a.color === b.color && a.role === b.role)
const castleName: Record<string, string> = { K: 'White short', Q: 'White long', k: 'Black short', q: 'Black long' }

/** A board to put any position on. */
export function SetUp() {
  const [params] = useSearchParams()
  const [fen, setFen] = useState(params.get('fen') || startFen)
  const [typed, setTyped] = useState<string | null>(null)
  const [flipped, setFlipped] = useState(false)
  const [tool, setTool] = useState<Tool>('move')
  const { ask, start } = useOpenNew()
  const el = useRef<HTMLDivElement>(null)
  const ground = useRef<Api | null>(null)
  const orientation: Color = flipped ? 'black' : 'white'
  const [board, turn, rights] = fen.split(' ')

  /** A new board keeps the rights that are still possible. */
  const put = useRef((_: string) => {})
  put.current = (b) => {
    setTyped(null)
    setFen((old) => {
      const [, t, r] = old.split(' ')
      return compose(b, t, castles(b).filter((k) => r.includes(k)))
    })
  }
  useEffect(() => {
    ground.current = Chessground(el.current!, {
      fen: board, addPieceZIndex: false, animation: { enabled: false }, highlight: { lastMove: false },
      movable: { free: true, color: 'both', showDests: false }, premovable: { enabled: false },
      draggable: { deleteOnDropOff: true }, drawable: { enabled: false },
      events: { change: () => put.current(ground.current!.getFen()) },
    })
    const seen = new ResizeObserver(() => ground.current?.redrawAll())
    seen.observe(el.current!)
    return () => { seen.disconnect(); ground.current?.destroy() }
  }, [])
  useEffect(() => { if (ground.current?.getFen() !== board) ground.current?.set({ fen: board }); ground.current?.set({ orientation }) }, [board, orientation])

  const paint = (e: React.PointerEvent) => {
    const k = squareAt(e, orientation)
    if (!k || tool === 'move') return
    ground.current!.setPieces(new Map([[k, tool === 'erase' ? undefined : tool]]))
    put.current(ground.current!.getFen())
  }
  const possible = castles(board)
  const wrong = problem(fen)
  const shownFen = typed ?? fen
  const pieces = (color: Color) => (
    <div className="palette cg-wrap">{roles.map((role) => (
      <button key={role} aria-pressed={same(tool, { color, role })} aria-label={`${color} ${role}`} onClick={() => setTool({ color, role })}>{createElement('piece', { class: `${color} ${role}` })}</button>
    ))}</div>
  )
  return (
    <div className="review analysis setup">
      <div className="bar"><Back to="/analysis" /><div className="bar-title"><b>Set up a position</b></div>
        <Share get={() => ({ fen, why: 'A position has no moves yet, so there is no PGN.', name: 'position' })} /></div>
      <div className="stage">
        <div className="board"><div ref={el} className="cg-wrap" />
          {tool !== 'move' && <div className="board-cover" onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); paint(e) }} onPointerMove={(e) => { if (e.buttons) paint(e) }} />}
        </div>
      </div>
      <div className="panel">
        {pieces('white')}{pieces('black')}
        <div className="chips first">
          <button aria-pressed={tool === 'move'} onClick={() => setTool('move')}>Move pieces</button>
          <button aria-pressed={tool === 'erase'} onClick={() => setTool('erase')}>Erase</button>
          <button onClick={() => put.current('8/8/8/8/8/8/8/8')}>Clear the board</button>
          <button onClick={() => { setTyped(null); setFen(startFen) }}>Start position</button>
          <button onClick={() => setFlipped(!flipped)}>Turn the board</button>
        </div>
        <div className="sides-pick" role="group" aria-label="Who moves next">
          {(['w', 'b'] as const).map((t) => <button key={t} aria-pressed={turn === t} onClick={() => { setTyped(null); setFen(compose(board, t, rights.split(''))) }}>{t === 'w' ? 'White to move' : 'Black to move'}</button>)}
        </div>
        {possible.length > 0 && (
          <fieldset className="castling"><legend>Castling still allowed</legend>{possible.map((k) => (
            <label key={k}><input type="checkbox" checked={rights.includes(k)} onChange={(e) => { setTyped(null); setFen(compose(board, turn, possible.filter((o) => (o === k ? e.target.checked : rights.includes(o))))) }} />{castleName[k]}</label>
          ))}</fieldset>
        )}
        <label className="fen">FEN
          <input value={shownFen} spellCheck={false} autoCapitalize="off" autoCorrect="off" autoComplete="off"
            onChange={(e) => {
              const t = e.target.value
              setTyped(t)
              const f = t.trim().split(/\s+/)
              if (f[0].split('/').length === 8 && /^[1-8prnbqk/]+$/i.test(f[0]) && f[0].split('/').every((r) => r.replace(/\d/g, (d) => '.'.repeat(Number(d))).length === 8)) {
                setFen([f[0], ...['w', '-', '-', '0', '1'].map((x, i) => f[i + 1] ?? x)].slice(0, 6).join(' '))
              }
            }} />
        </label>
        {wrong && <p className="warn">{wrong}</p>}
        {ask ?? <button className="primary" disabled={!!wrong} onClick={() => start({ name: '', doc: emptyDoc(fen) })}>Analyze it</button>}
      </div>
    </div>
  )
}

const compose = (board: string, turn: string, rights: string[]) => `${board} ${turn} ${rights.filter((r) => r !== '-').join('') || '-'} - 0 1`
