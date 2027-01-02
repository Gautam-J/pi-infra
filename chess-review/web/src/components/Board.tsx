import { Chessground } from '@lichess-org/chessground'
import type { Api } from '@lichess-org/chessground/api'
import type { DrawShape } from '@lichess-org/chessground/draw'
import type { Key } from '@lichess-org/chessground/types'
import { Chess, SQUARES } from 'chess.js'
import { useEffect, useRef, useState } from 'react'
import type { Color, LabelName, Mark } from '../api'
import { badgeOnSquare } from '../labels'

interface Props {
  fen: string
  orientation: Color
  lastMove?: string | null
  /** A badge on the square that the last move went to. */
  badge?: LabelName | 'interesting' | null
  arrows?: { uci: string; brush: 'best' | 'played' }[]
  /** Arrows and circles of a study. */
  marks?: Mark[]
  /** Set it to let him draw arrows and circles, with the right button of a mouse or with draw. */
  onMarks?: (marks: Mark[]) => void
  /** A color lets a finger draw on the board instead of moving pieces. */
  draw?: Mark['color'] | null
  /** Set it to let him move the side to move. */
  onMove?: (uci: string) => void
  /** A new value puts the pieces back after a wrong move. */
  round?: number
  small?: boolean
}

const keys = (uci: string): [Key, Key] => [uci.slice(0, 2) as Key, uci.slice(2, 4) as Key]

function dests(chess: Chess): Map<Key, Key[]> {
  const out = new Map<Key, Key[]>()
  for (const s of SQUARES) {
    const to = chess.moves({ square: s, verbose: true }).map((m) => m.to as Key)
    if (to.length) out.set(s as Key, to)
  }
  return out
}

/** The square under a pointer, or nothing beside the board. */
export function squareAt(e: React.PointerEvent, orientation: Color): Key | null {
  const r = e.currentTarget.getBoundingClientRect()
  const x = Math.floor(((e.clientX - r.left) / r.width) * 8), y = Math.floor(((e.clientY - r.top) / r.height) * 8)
  if (x < 0 || x > 7 || y < 0 || y > 7) return null
  return ('abcdefgh'[orientation === 'white' ? x : 7 - x] + (orientation === 'white' ? 8 - y : y + 1)) as Key
}

/** Adds a mark. The same one again goes away, and a new color takes its place. */
export function withMark(marks: Mark[], m: Mark): Mark[] {
  const same = marks.find((o) => o.from === m.from && (o.to ?? '') === (m.to ?? ''))
  const rest = marks.filter((o) => o !== same)
  return same?.color === m.color ? rest : [...rest, m]
}

export function Board({ fen, orientation, lastMove, badge, arrows, marks, onMarks, draw, onMove, round, small }: Props) {
  const el = useRef<HTMLDivElement>(null)
  const ground = useRef<Api | null>(null)
  const move = useRef(onMove)
  move.current = onMove
  const mark = useRef(onMarks)
  mark.current = onMarks
  const canDraw = !!onMarks
  const [pen, setPen] = useState<{ from: Key; to: Key | null } | null>(null)

  useEffect(() => {
    ground.current = Chessground(el.current!, {
      coordinates: !small, viewOnly: small, addPieceZIndex: false,
      animation: { enabled: !window.matchMedia('(prefers-reduced-motion: reduce)').matches, duration: 180 },
      highlight: { lastMove: true, check: true },
      drawable: { enabled: canDraw, visible: true, defaultSnapToValidMove: false, eraseOnMovablePieceClick: false,
        onChange: (shapes: DrawShape[]) => mark.current?.(shapes.map((s) => ({ color: s.brush as Mark['color'], from: s.orig, ...(s.dest && { to: s.dest }) }))),
        brushes: {
        best: { key: 'best', color: '#a9b665', opacity: 0.9, lineWidth: 11 },
        played: { key: 'played', color: '#ea6962', opacity: 0.8, lineWidth: 9 },
        ...Object.fromEntries(Object.entries({ green: '#5f8a3c', red: '#c14a4a', yellow: '#d8a657', blue: '#4d7fbd' }).map(([key, color]) =>
          [key, { key, color, opacity: 0.75, lineWidth: 8 }])),
      } as never },
      movable: { free: false, showDests: true, events: { after: (a, b) => move.current?.(a + b) } },
      premovable: { enabled: false },
    })
    // The board measures itself once: tell it when the layout changes.
    const seen = new ResizeObserver(() => ground.current?.redrawAll())
    seen.observe(el.current!)
    return () => { seen.disconnect(); ground.current?.destroy() }
  }, [small, canDraw])

  const canMove = !!onMove
  useEffect(() => {
    const chess = new Chess(fen)
    const turn: Color = chess.turn() === 'w' ? 'white' : 'black'
    const shapes: DrawShape[] = (arrows ?? []).map((a) => ({ orig: keys(a.uci)[0], dest: keys(a.uci)[1], brush: a.brush }))
    const drawn: DrawShape[] = (marks ?? []).map((m) => ({ orig: m.from as Key, dest: m.to as Key | undefined, brush: m.color }))
    if (!canDraw) shapes.push(...drawn)
    if (pen && draw) shapes.push({ orig: pen.from, dest: pen.to && pen.to !== pen.from ? pen.to : undefined, brush: draw })
    if (badge && lastMove) {
      const to = keys(lastMove)[1], white = orientation === 'white'
      const html = badgeOnSquare(badge, to[0] === (white ? 'h' : 'a'), to[1] === (white ? '8' : '1'))
      shapes.push({ orig: to, customSvg: { html, center: 'orig' } })
    }
    ground.current?.set({
      fen, orientation, turnColor: turn, check: chess.inCheck(),
      lastMove: lastMove ? keys(lastMove) : undefined,
      movable: { color: canMove ? turn : undefined, dests: canMove ? dests(chess) : new Map() },
    })
    // His own marks are shapes that the mouse can change.
    if (canDraw) ground.current?.setShapes(drawn)
    ground.current?.setAutoShapes(shapes)
  }, [fen, orientation, lastMove, badge, JSON.stringify(arrows), JSON.stringify(marks), canMove, round, canDraw, pen, draw])

  return (
    <div className={small ? 'board small' : 'board'}>
      <div ref={el} className="cg-wrap" />
      {draw && onMarks && (
        <div className="board-cover"
          onPointerDown={(e) => { const k = squareAt(e, orientation); if (k) { e.currentTarget.setPointerCapture(e.pointerId); setPen({ from: k, to: k }) } }}
          onPointerMove={(e) => { if (pen) { const to = squareAt(e, orientation); if (to !== pen.to) setPen({ ...pen, to }) } }}
          onPointerUp={() => {
            if (pen?.to) onMarks(withMark(marks ?? [], { color: draw, from: pen.from, ...(pen.to !== pen.from && { to: pen.to }) }))
            setPen(null)
          }}
          onPointerCancel={() => setPen(null)} />
      )}
    </div>
  )
}
