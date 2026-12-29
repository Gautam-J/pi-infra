import { useEffect, useRef, useState } from 'react'
import type { Color, Ply } from '../api'
import { labels } from '../labels'
import { moveNumber, spent } from '../lib'

/** The time of each move: his bars go up, the other side's go down. Big mistakes have the color of their label. */
export function TimeGraph({ plies, ply, mine, blackFirst, onPick }: { plies: Ply[]; ply: number; mine: Color; blackFirst: boolean; onPick: (p: number) => void }) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(360)
  const [hover, setHover] = useState<number | null>(null)
  useEffect(() => {
    const seen = new ResizeObserver(([e]) => setWidth(e.contentRect.width))
    seen.observe(box.current!)
    return () => seen.disconnect()
  }, [])
  const height = 110, mid = height / 2
  const most = Math.max(...plies.map((p) => p.spentMs ?? 0), 1000)
  const step = width / plies.length
  // The root keeps short moves visible beside one long think.
  const h = (ms: number) => Math.max(1.5, Math.sqrt(ms / most) * (mid - 3))
  const at = (x: number) => {
    const r = box.current!.getBoundingClientRect()
    return Math.max(1, Math.min(plies.length, Math.floor(((x - r.left) / r.width) * plies.length) + 1))
  }
  const tip = hover ? plies[hover - 1] : null
  const num = tip && moveNumber(tip.ply - 1, blackFirst)
  return (
    <div className="graph time" ref={box} style={{ height }} role="img" aria-label="Time for each move"
      onPointerMove={(e) => setHover(at(e.clientX))} onPointerLeave={() => setHover(null)} onClick={(e) => onPick(at(e.clientX))}>
      <svg width={width} height={height}>
        <rect width={width} height={height} className="graph-black" />
        {plies.map((p, i) => {
          if (p.spentMs === null) return null
          const up = p.color === mine, size = h(p.spentMs)
          const big = p.label === 'mistake' || p.label === 'miss' || p.label === 'blunder'
          return <rect key={p.ply} x={i * step + step * 0.1} width={Math.max(1, step * 0.8)} y={up ? mid - size : mid + 1} height={size - 1}
            rx={Math.min(1.5, step * 0.3)} className={up ? 'bar-mine' : 'bar-theirs'} style={big ? { fill: labels[p.label!].color } : undefined} />
        })}
        {ply > 0 && <line x1={(ply - 0.5) * step} x2={(ply - 0.5) * step} y1={0} y2={height} className="graph-now" />}
      </svg>
      {tip && num && tip.spentMs !== null && (
        <div className="graph-tip" style={{ left: `clamp(60px, ${(tip.ply - 0.5) * step}px, calc(100% - 60px))` }}>
          {num.n}{num.white ? '.' : '...'} {tip.san} <b>{spent(tip.spentMs)}</b>
        </div>
      )}
    </div>
  )
}
