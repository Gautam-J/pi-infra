import { Chessground } from '@lichess-org/chessground'
import type { Api } from '@lichess-org/chessground/api'
import type { DrawShape } from '@lichess-org/chessground/draw'
import type { Key } from '@lichess-org/chessground/types'
import { Chess, SQUARES } from 'chess.js'
import { useEffect, useRef } from 'react'
import type { Color, LabelName, Mark } from '../api'
import { badgeOnSquare } from '../labels'

interface Props {
  fen: string
  orientation: Color
  lastMove?: string | null
  /** A badge on the square that the last move went to. */
  badge?: LabelName | null
  arrows?: { uci: string; brush: 'best' | 'played' }[]
  /** Arrows and circles of a study. */
  marks?: Mark[]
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

export function Board({ fen, orientation, lastMove, badge, arrows, marks, onMove, round, small }: Props) {
  const el = useRef<HTMLDivElement>(null)
  const ground = useRef<Api | null>(null)
  const move = useRef(onMove)
  move.current = onMove

  useEffect(() => {
    ground.current = Chessground(el.current!, {
      coordinates: !small, viewOnly: small, addPieceZIndex: false,
      animation: { enabled: !window.matchMedia('(prefers-reduced-motion: reduce)').matches, duration: 180 },
      highlight: { lastMove: true, check: true },
      drawable: { enabled: false, visible: true, brushes: {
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
  }, [small])

  const canMove = !!onMove
  useEffect(() => {
    const chess = new Chess(fen)
    const turn: Color = chess.turn() === 'w' ? 'white' : 'black'
    const shapes: DrawShape[] = (arrows ?? []).map((a) => ({ orig: keys(a.uci)[0], dest: keys(a.uci)[1], brush: a.brush }))
    for (const m of marks ?? []) shapes.push({ orig: m.from as Key, dest: m.to as Key | undefined, brush: m.color })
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
    ground.current?.setAutoShapes(shapes)
  }, [fen, orientation, lastMove, badge, JSON.stringify(arrows), JSON.stringify(marks), canMove, round])

  return <div className={small ? 'board small' : 'board'}><div ref={el} className="cg-wrap" /></div>
}
