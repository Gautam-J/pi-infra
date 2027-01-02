import { Chessground } from '@lichess-org/chessground'
import type { Api } from '@lichess-org/chessground/api'
import type { Key, Piece } from '@lichess-org/chessground/types'
import { createElement, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import type { Color } from '../api'
import { Back } from '../components/Back'
import { squareAt } from '../components/Board'
import { PickPicture, Shown } from '../components/Pictures'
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
  return <Editor title="Set up a position" fen={params.get('fen') || startFen} />
}

interface FromPicture {
  /** The board of the picture, from above. */
  view: HTMLCanvasElement
  /** Another reading was nearly as likely. */
  contested: boolean
  corners: () => void
  take: (f: File) => void
}

/**
 * The board with its pieces to put. A position from a picture has its board
 * beside it, and marks on the squares that were hard to read. Who moves is not
 * in the picture, so he has to say it.
 */
export function Editor({ title, fen: from, turned = false, doubts = [], picture }: { title: string; fen: string; turned?: boolean; doubts?: Key[]; picture?: FromPicture }) {
  const [fen, setFen] = useState(() => { const [b, t, r, ...rest] = from.split(' '); return picture ? compose(b, t, castles(b)) : [b, t, r, ...rest].join(' ') })
  const [told, setTold] = useState(!picture)
  const [marks, setMarks] = useState(doubts)
  const [large, setLarge] = useState(false)
  const [typed, setTyped] = useState<string | null>(null)
  const [flipped, setFlipped] = useState(turned)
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
    const was = squares(board), now = squares(b)
    setMarks((m) => m.filter((k) => was[spot(k)] === now[spot(k)]))
    setFen((old) => {
      const [, t, r] = old.split(' ')
      return compose(b, t, castles(b).filter((k) => r.includes(k)))
    })
  }
  /** A square that he taps is one that he looked at. */
  const right = (k: Key) => setMarks((m) => (m.includes(k) ? m.filter((o) => o !== k) : m))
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
  useEffect(() => ground.current?.set({ highlight: { custom: new Map(marks.map((k) => [k, 'doubt'])) } }), [marks])

  const paint = (e: React.PointerEvent) => {
    const k = squareAt(e, orientation)
    if (!k || tool === 'move') return
    ground.current!.setPieces(new Map([[k, tool === 'erase' ? undefined : tool]]))
    right(k)
    put.current(ground.current!.getFen())
  }
  /** The same picture with the other side at the bottom: each piece stays where it is, and the squares get their other names. */
  const turnOver = () => {
    const b = board.split('').reverse().join('')
    setTyped(null)
    setFlipped(!flipped)
    setMarks((m) => m.map((k) => ('hgfedcba'['abcdefgh'.indexOf(k[0])] + (9 - Number(k[1]))) as Key))
    setFen(compose(b, turn, castles(b)))
  }
  const possible = castles(board)
  const other = compose(board, turn === 'w' ? 'b' : 'w', rights.split(''))
  const wrong = told ? problem(fen) : problem(fen) && problem(other)
  const shownFen = typed ?? fen
  const pieces = (color: Color) => (
    <div className="palette cg-wrap">{roles.map((role) => (
      <button key={role} aria-pressed={same(tool, { color, role })} aria-label={`${color} ${role}`} onClick={() => setTool({ color, role })}>{createElement('piece', { class: `${color} ${role}` })}</button>
    ))}</div>
  )
  const who = (
    <div className="sides-pick" role="group" aria-label="Who moves next">
      {(['w', 'b'] as const).map((t) => <button key={t} aria-pressed={told && turn === t} onClick={() => { setTyped(null); setTold(true); setFen(compose(board, t, rights.split(''))) }}>{t === 'w' ? 'White to move' : 'Black to move'}</button>)}
    </div>
  )
  const go = ask ?? (
    <button className="primary" disabled={!!wrong || !told} onClick={() => start({ name: '', doc: emptyDoc(fen) })}>{told ? 'Analyze it' : 'Say who moves, then analyze it'}</button>
  )
  return (
    <div className={picture ? 'review analysis setup from-picture' : 'review analysis setup'}>
      <div className="bar"><Back to="/analysis" /><div className="bar-title"><b>{title}</b></div>
        <Share get={() => ({ fen, why: 'A position has no moves yet, so there is no PGN.', name: 'position' })} /></div>
      <div className="stage">
        <div className="board" onPointerDownCapture={(e) => { const k = squareAt(e, orientation); if (k) right(k) }}><div ref={el} className="cg-wrap" />
          {tool !== 'move' && <div className="board-cover" onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); paint(e) }} onPointerMove={(e) => { if (e.buttons) paint(e) }} />}
        </div>
      </div>
      <div className="panel">
        {picture && (
          <div className={large ? 'beside large' : 'beside'}>
            <button className="view" aria-label={large ? 'Make the picture small' : 'Make the picture large'} aria-pressed={large} onClick={() => setLarge(!large)}><Shown canvas={picture.view} /></button>
            <div>
              <p>{marks.length > 4 ? `${marks.length} marked squares were hard to read. If the board looks crooked in the picture here, move its corners.`
                : marks.length > 0 ? `${marks.length === 1 ? 'The marked square was' : `The ${marks.length} marked squares were`} hard to read. Put the right piece there, or tap what is right.`
                : picture.contested ? 'This picture can be read in two ways. Compare each square.' : 'Compare it with your picture.'}</p>
              <div className="row"><button className="link" onClick={picture.corners}>Move the corners</button><PickPicture take={picture.take}>Another picture</PickPicture></div>
            </div>
          </div>
        )}
        {picture && <>{who}{wrong && <p className="warn">{wrong}</p>}{go}</>}
        {pieces('white')}{pieces('black')}
        <div className="chips first">
          <button aria-pressed={tool === 'move'} onClick={() => setTool('move')}>Move pieces</button>
          <button aria-pressed={tool === 'erase'} onClick={() => setTool('erase')}>Erase</button>
          <button onClick={() => put.current('8/8/8/8/8/8/8/8')}>Clear the board</button>
          <button onClick={() => { setTyped(null); setMarks([]); setFen(startFen) }}>Start position</button>
          {!picture && <button onClick={() => setFlipped(!flipped)}>Turn the board</button>}
        </div>
        {picture && (
          <div className="sides-pick" role="group" aria-label="Who is at the bottom of the picture">
            {[false, true].map((black) => <button key={String(black)} aria-pressed={flipped === black} onClick={() => { if (flipped !== black) turnOver() }}>{black ? 'Black at the bottom' : 'White at the bottom'}</button>)}
          </div>
        )}
        {!picture && who}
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
                if (f[1]) setTold(true)
                setMarks([])
                setFen([f[0], ...['w', '-', '-', '0', '1'].map((x, i) => f[i + 1] ?? x)].slice(0, 6).join(' '))
              }
            }} />
        </label>
        {wrong && !picture && <p className="warn">{wrong}</p>}
        {!picture && go}
      </div>
    </div>
  )
}

const compose = (board: string, turn: string, rights: string[]) => `${board} ${turn} ${rights.filter((r) => r !== '-').join('') || '-'} - 0 1`

const squares = (board: string) => board.replace(/\//g, '').replace(/\d/g, (d) => '.'.repeat(Number(d)))
const spot = (k: Key) => (8 - Number(k[1])) * 8 + 'abcdefgh'.indexOf(k[0])
