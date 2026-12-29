import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, type Color, type Focus, type Overview } from '../api'
import { Board } from '../components/Board'
import { Trend } from '../components/Trend'
import { Badge } from '../labels'
import { mean, moveNumber, spent } from '../lib'
import { useStatus } from './Games'

export function CoachScreen() {
  const status = useStatus()
  const q = useQuery({ queryKey: ['coach'], queryFn: () => api<Overview>('/api/coach'), refetchInterval: status.data?.queued ? 20000 : false })
  const o = q.data
  if (q.error) return <div className="page"><p className="empty">{q.error.message}</p></div>
  if (!o) return <div className="page"><header className="top"><h1>Coach</h1></header></div>
  if (!o.trend.length) return (
    <div className="page"><header className="top"><h1>Coach</h1></header>
      <p className="empty">The coach starts once your first games are reviewed.</p></div>
  )
  const p = o.practice
  return (
    <div className="page">
      <header className="top"><h1>Coach</h1></header>
      <section className="hero">
        <div>
          <h2>{p.due ? `${p.due} of your own positions to solve` : 'Nothing due today'}</h2>
          <p>{p.triedToday ? `Today you solved ${p.solvedToday} of ${p.triedToday}.` : 'Ten at a time: your own mistakes, mixed with puzzles on the same ideas.'}
            {p.tried7 > 0 && ` This week: ${p.solved7} of ${p.tried7}.`}</p>
        </div>
        <Link className="primary button" to="/practice">Practise</Link>
      </section>

      <section>
        <h2>What costs you most</h2>
        <p className="lead">From your last {o.trend.length} reviewed games.</p>
        <FocusList focus={o.focus} />
      </section>

      <section>
        <h2>Your accuracy</h2>
        <p className="lead">Each dot is a game, the line is the mean of ten.</p>
        <Trend games={o.trend} />
        <Phases trend={o.trend} />
      </section>

      <Pace pace={o.pace} />
      {!!o.habits?.length && <Habits habits={o.habits} />}
      {!!o.openings?.length && <Openings openings={o.openings} />}
    </div>
  )
}

function FocusList({ focus }: { focus: Focus[] }) {
  const [all, setAll] = useState(false)
  const [open, setOpen] = useState<string | null>(focus[0]?.theme ?? null)
  const most = focus[0]?.cost ?? 1
  if (!focus.length) return <p>No mistakes found yet. Enjoy it.</p>
  return (
    <>
      <ol className="focus">
        {focus.slice(0, all ? undefined : 5).map((f) => (
          <li key={f.theme}>
            <button className="focus-head" aria-expanded={open === f.theme} onClick={() => setOpen(open === f.theme ? null : f.theme)}>
              <b>{f.name}</b>
              <span>{f.count} times in {f.games} {f.games === 1 ? 'game' : 'games'}</span>
              <span className="meter"><i style={{ width: `${(100 * f.cost) / most}%` }} /></span>
            </button>
            {open === f.theme && (
              <div className="focus-body">
                <p>{f.tip}{f.allowed > 0 && f.missed > 0 && ` You missed ${f.missed} and let your opponent have ${f.allowed}.`}</p>
                <ul>
                  {f.examples.slice(0, 3).map((e) => {
                    const num = moveNumber(e.ply - 1, false)
                    return (
                      <li key={`${e.gameId}-${e.ply}`}><Link to={`/games/${e.gameId}?ply=${e.ply}`}>
                        <Badge label={e.label} size={18} /> {num.n}{num.white ? '.' : '...'} {e.san}, better {e.bestSan} <small>against {e.opponent}</small>
                      </Link></li>
                    )
                  })}
                </ul>
                <div className="row">
                  <Link className="quiet button" to={`/practice?theme=${f.theme}`}>Practise {f.name.toLowerCase()}</Link>
                  {f.tried > 0 && <small>{f.solved} of {f.tried} solved</small>}
                </div>
              </div>
            )}
          </li>
        ))}
      </ol>
      {focus.length > 5 && <button className="link" onClick={() => setAll(!all)}>{all ? 'Show less' : `Show ${focus.length - 5} more`}</button>}
    </>
  )
}

function Phases({ trend }: { trend: Overview['trend'] }) {
  const rows = (['opening', 'middlegame', 'endgame'] as const).map((name) => ({
    name, value: mean(trend.map((g) => g.phases.find((p) => p.name === name)?.accuracy[g.color === 'white' ? 0 : 1])),
  }))
  return (
    <div className="phase-tiles">
      {rows.map((r) => <div key={r.name}><strong>{r.value?.toFixed(0) ?? '-'}</strong><small>{r.name}</small></div>)}
    </div>
  )
}

function Pace({ pace }: { pace: Overview['pace'] }) {
  if (!pace.mistakes || pace.avgMs === null || pace.mistakeMs === null) return null
  const share = Math.round((100 * pace.fastMistakes) / pace.mistakes)
  return (
    <section>
      <h2>Your clock</h2>
      <p>{share >= 20
        ? `${share}% of your big mistakes came in under 5 seconds, with more than 2 minutes left. Slow down there first.`
        : `Only ${share}% of your big mistakes were rushed. Time is not the problem.`}</p>
      <p className="lead">A usual move takes you {spent(pace.avgMs)}, a mistake {spent(pace.mistakeMs)}.</p>
    </section>
  )
}

function Habits({ habits }: { habits: NonNullable<Overview['habits']> }) {
  return (
    <section>
      <h2>Fix your repertoire</h2>
      <p className="lead">Early moves that you play again and again, and that cost you each time.</p>
      <div className="habits">
        {habits.map((h) => {
          const num = moveNumber(h.ply - 1, false)
          return (
            <Link key={h.fen + h.san} to={`/games/${h.gameId}?ply=${h.ply}`} className="habit">
              <Board small fen={h.fen} orientation={h.color} arrows={[{ uci: h.uci, brush: 'played' }, { uci: h.bestUci, brush: 'best' }]} />
              <span>
                <b>{num.n}{num.white ? '.' : '...'} {h.san}, {h.times} times</b>
                <span>Play {h.bestSan} instead.</span>
                <small>{h.opening.split(':')[0]}, costs {h.loss.toFixed(0)}% each time</small>
              </span>
            </Link>
          )
        })}
      </div>
    </section>
  )
}

function Openings({ openings }: { openings: NonNullable<Overview['openings']> }) {
  const [color, setColor] = useState<Color>('white')
  const [all, setAll] = useState(false)
  const list = openings.filter((o) => o.color === color)
  return (
    <section>
      <h2>Your openings</h2>
      <div className="chips">
        {(['white', 'black'] as const).map((c) => <button key={c} aria-pressed={c === color} onClick={() => setColor(c)}>As {c}</button>)}
      </div>
      <table className="openings">
        <thead><tr><th>Opening</th><th>Games</th><th>Won</th><th>Accuracy</th></tr></thead>
        <tbody>
          {list.slice(0, all ? undefined : 6).map((o) => (
            <tr key={o.name}><td>{o.name}</td><td>{o.games}</td><td>{Math.round((100 * (o.wins + o.draws / 2)) / o.games)}%</td><td>{o.accuracy?.toFixed(0) ?? '-'}</td></tr>
          ))}
        </tbody>
      </table>
      {list.length > 6 && <button className="link" onClick={() => setAll(!all)}>{all ? 'Show less' : `Show ${list.length - 6} more`}</button>}
      <p className="fine">Won counts a draw as half. Accuracy is of the opening phase.</p>
    </section>
  )
}
