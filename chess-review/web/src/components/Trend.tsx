import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import type { Point } from '../api'
import { dateText, mean } from '../lib'

/** Each dot is a game. The line is the mean of the last ten, or joins the dots. */
export function Trend({ points, label, unit = '', smooth }: { points: Point[]; label: string; unit?: string; smooth?: boolean }) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(340)
  const [hover, setHover] = useState<number | null>(null)
  const go = useNavigate()
  useEffect(() => {
    const seen = new ResizeObserver(([e]) => setWidth(e.contentRect.width))
    seen.observe(box.current!)
    return () => seen.disconnect()
  }, [])
  const height = 150, left = 34, bottom = 6
  const values = points.map((p) => p.value)
  const min = Math.min(...values), max = Math.max(...values)
  const grid = max - min > 400 ? 200 : max - min > 150 ? 100 : max - min > 60 ? 50 : 10
  const low = Math.floor(min / grid) * grid
  const high = Math.max(low + grid, Math.ceil(max / grid) * grid)
  const x = (i: number) => left + 6 + (points.length > 1 ? (i / (points.length - 1)) * (width - left - 14) : (width - left) / 2)
  const y = (v: number) => 8 + (1 - (v - low) / (high - low)) * (height - bottom - 16)
  const line = points.map((_, i) => `${x(i).toFixed(1)},${y(smooth ? mean(values.slice(Math.max(0, i - 9), i + 1))! : values[i]).toFixed(1)}`).join(' ')
  const near = (clientX: number) => {
    const at = clientX - box.current!.getBoundingClientRect().left
    return points.reduce((best, _, i) => (Math.abs(x(i) - at) < Math.abs(x(best) - at) ? i : best), 0)
  }
  const tip = hover !== null ? points[hover] : null
  return (
    <div className="trend" ref={box} onPointerMove={(e) => setHover(near(e.clientX))} onPointerLeave={() => setHover(null)}
      onClick={(e) => go(`/games/${points[near(e.clientX)].gameId}`)}>
      <svg width={width} height={height} role="img" aria-label={`${label}, from ${Math.round(values[0])} to ${Math.round(values.at(-1)!)}`}>
        {[high, (high + low) / 2, low].map((t) => (
          <g key={t}><line x1={left} x2={width} y1={y(t)} y2={y(t)} className="grid" /><text x={left - 6} y={y(t) + 4} textAnchor="end">{t}</text></g>
        ))}
        {(smooth || points.length < 25) && points.map((p, i) => <circle key={p.gameId} cx={x(i)} cy={y(p.value)} r={3} className="dot" />)}
        <polyline points={line} className="mean" />
        {hover !== null && <circle cx={x(hover)} cy={y(values[hover])} r={5} className="dot on" />}
      </svg>
      {tip && (
        <div className="graph-tip" style={{ left: `clamp(84px, ${x(hover!)}px, calc(100% - 84px))` }}>
          {dateText(tip.playedAt)} <b>{Math.round(tip.value)}{unit}</b> {{ win: 'won', loss: 'lost', draw: 'drew' }[tip.outcome]}
        </div>
      )}
    </div>
  )
}
