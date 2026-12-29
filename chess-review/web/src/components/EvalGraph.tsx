import { useEffect, useRef, useState } from 'react'
import type { Color, Ply } from '../api'
import { labels } from '../labels'
import { evalText, moveNumber } from '../lib'

/** White's chance to win over the game. A tap or a drag goes to the move. */
export function EvalGraph({ plies, ply, marks, turning, mine, blackFirst, onPick }: {
  plies: Ply[]; ply: number; marks: number[]; turning: number | null; mine: Color | null; blackFirst: boolean; onPick: (ply: number) => void
}) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(360)
  const [hover, setHover] = useState<number | null>(null)
  useEffect(() => {
    const seen = new ResizeObserver(([e]) => setWidth(e.contentRect.width))
    seen.observe(box.current!)
    return () => seen.disconnect()
  }, [])
  const height = 96
  const n = plies.length
  const x = (i: number) => (n ? (i / n) * width : 0)
  const y = (win: number) => 6 + (1 - win / 100) * (height - 12)
  const win = (i: number) => (i === 0 ? 52 : plies[i - 1].win ?? 50)
  const points = Array.from({ length: n + 1 }, (_, i) => `${x(i).toFixed(1)},${y(win(i)).toFixed(1)}`)
  const at = (clientX: number) => {
    const r = box.current!.getBoundingClientRect()
    return Math.max(0, Math.min(n, Math.round(((clientX - r.left) / r.width) * n)))
  }
  const shown = hover ?? ply
  const tip = shown > 0 ? plies[shown - 1] : null
  const num = tip ? moveNumber(shown - 1, blackFirst) : null
  return (
    <div className="graph" ref={box} role="slider" tabIndex={0} aria-label="Evaluation over the game" aria-valuemin={0} aria-valuemax={n} aria-valuenow={ply}
      aria-valuetext={tip ? `${tip.san}, ${evalText(tip.eval, tip.win)}` : 'Start'}
      onPointerMove={(e) => { setHover(at(e.clientX)); if (e.buttons) onPick(at(e.clientX)) }}
      onPointerLeave={() => setHover(null)}
      onPointerDown={(e) => onPick(at(e.clientX))}>
      <svg width={width} height={height}>
        <rect width={width} height={height} className="graph-black" />
        <polygon className="graph-white" points={`0,${height} ${points.join(' ')} ${width},${height}`} />
        <line x1={0} x2={width} y1={y(50)} y2={y(50)} className="graph-mid" />
        <polyline points={points.join(' ')} className="graph-line" />
        {turning && <line x1={x(turning)} x2={x(turning)} y1={0} y2={height} className="graph-turn" />}
        <line x1={x(ply)} x2={x(ply)} y1={0} y2={height} className="graph-now" />
        {hover !== null && hover !== ply && <line x1={x(hover)} x2={x(hover)} y1={0} y2={height} className="graph-hover" />}
        {marks.map((m) => {
          const p = plies[m - 1]
          return p?.label && <circle key={m} cx={x(m)} cy={y(win(m))} r={mine && p.color !== mine ? 4 : 5} fill={labels[p.label].color} className="graph-dot" />
        })}
      </svg>
      {tip && num && hover !== null && (
        <div className="graph-tip" style={{ left: `clamp(56px, ${x(shown)}px, calc(100% - 56px))` }}>
          {num.n}{num.white ? '.' : '...'} {tip.san} <b>{evalText(tip.eval, tip.win)}</b>
        </div>
      )}
    </div>
  )
}
