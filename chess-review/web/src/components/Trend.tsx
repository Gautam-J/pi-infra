import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import type { Overview } from '../api'
import { dateText, mean } from '../lib'

/** Each dot is a game, the line is the mean of the last ten. */
export function Trend({ games }: { games: Overview['trend'] }) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(340)
  const [hover, setHover] = useState<number | null>(null)
  const go = useNavigate()
  useEffect(() => {
    const seen = new ResizeObserver(([e]) => setWidth(e.contentRect.width))
    seen.observe(box.current!)
    return () => seen.disconnect()
  }, [])
  const list = games.filter((g) => g.accuracy !== null)
  const height = 150, left = 30, bottom = 6
  const low = Math.max(0, Math.floor((Math.min(...list.map((g) => g.accuracy!)) - 3) / 10) * 10)
  const x = (i: number) => left + 6 + (list.length > 1 ? (i / (list.length - 1)) * (width - left - 14) : 0)
  const y = (a: number) => 8 + (1 - (a - low) / (100 - low)) * (height - bottom - 8)
  const line = list.map((_, i) => `${x(i).toFixed(1)},${y(mean(list.slice(Math.max(0, i - 9), i + 1).map((g) => g.accuracy))!).toFixed(1)}`).join(' ')
  const ticks = [100, (100 + low) / 2, low]
  const near = (clientX: number) => {
    const at = clientX - box.current!.getBoundingClientRect().left
    return list.reduce((best, _, i) => (Math.abs(x(i) - at) < Math.abs(x(best) - at) ? i : best), 0)
  }
  const tip = hover !== null ? list[hover] : null
  return (
    <div className="trend" ref={box} onPointerMove={(e) => setHover(near(e.clientX))} onPointerLeave={() => setHover(null)}
      onClick={(e) => { const g = list[near(e.clientX)]; if (g) go(`/games/${g.id}`) }}>
      <svg width={width} height={height} role="img" aria-label={`Accuracy of your last ${list.length} games`}>
        {ticks.map((t) => <g key={t}><line x1={left} x2={width} y1={y(t)} y2={y(t)} className="grid" /><text x={left - 6} y={y(t) + 4} textAnchor="end">{t}</text></g>)}
        {list.map((g, i) => <circle key={g.id} cx={x(i)} cy={y(g.accuracy!)} r={hover === i ? 5 : 3} className="dot" />)}
        <polyline points={line} className="mean" />
      </svg>
      {tip && <div className="graph-tip" style={{ left: `clamp(80px, ${x(hover!)}px, calc(100% - 80px))` }}>
        {dateText(tip.playedAt)} <b>{tip.accuracy!.toFixed(0)}%</b> {{ win: 'won', loss: 'lost', draw: 'drew' }[tip.outcome]}
      </div>}
    </div>
  )
}
