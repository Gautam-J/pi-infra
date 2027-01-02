import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, type Color, type Insights, type Slip } from '../api'
import { RateRows, ScoreRows } from '../components/Rows'
import { Trend } from '../components/Trend'
import { Badge, labelOrder, labels } from '../labels'
import { dateText, mean, sourceName, spent } from '../lib'
import { useStatus } from './Games'

const views = { results: 'Results', moves: 'Mistakes', time: 'Clock', openings: 'Openings' }
type View = keyof typeof views

export function InsightsScreen() {
  const [params, setParams] = useSearchParams()
  const get = (k: string) => params.get(k) ?? ''
  const set = (k: string, v: string) => setParams((p) => { if (v) p.set(k, v); else p.delete(k); return p }, { replace: true })
  const view = (get('view') in views ? get('view') : 'results') as View
  const [color, source, last] = [get('color'), get('source'), get('last')]
  const status = useStatus()
  const q = useQuery({
    queryKey: ['insights', color, source, last],
    queryFn: () => api<Insights>(`/api/insights?${new URLSearchParams({ color, source, last })}`),
    placeholderData: keepPreviousData,
    refetchInterval: status.data?.queued ? 30000 : false,
  })
  const d = q.data
  const show = (v: string) => { set('view', v); document.getElementById('views')?.scrollIntoView({ behavior: 'smooth' }) }
  return (
    <div className="page">
      <header className="top"><h1>Insights</h1></header>
      {d && d.now.length > 0 && <Ratings now={d.now} />}
      <div className="selects">
        <select aria-label="Which games" value={last} onChange={(e) => set('last', e.target.value)}>
          <option value="">All games</option><option value="20">Last 20</option><option value="50">Last 50</option>
        </select>
        <select aria-label="Color" value={color} onChange={(e) => set('color', e.target.value)}>
          <option value="">Any color</option><option value="white">As white</option><option value="black">As black</option>
        </select>
        <select aria-label="Site" value={source} onChange={(e) => set('source', e.target.value)}>
          <option value="">All sites</option><option value="chesscom">Chess.com</option><option value="lichess">Lichess</option><option value="pgn">Pasted</option>
        </select>
      </div>
      {q.error && <p className="empty">{q.error.message}</p>}
      {d && !d.games && <p className="empty">No game fits this choice.</p>}
      {d && d.games > 0 && (
        <>
          <p className="basis">Results count {d.games === 1 ? '1 game' : `all ${d.games} games`}. Everything about moves comes from the {d.reviewed} reviewed so far.</p>
          <Findings d={d} show={show} />
          <div className="tiles">
            <div><strong>{Math.round((100 * (d.total.wins + d.total.draws / 2)) / d.games)}%</strong><small>of the points</small></div>
            <div><strong>{d.accuracy?.toFixed(0) ?? '-'}</strong><small>accuracy</small></div>
            <div><strong>{d.bigPerGame?.toFixed(1) ?? '-'}</strong><small>big mistakes a game</small></div>
            <div><strong>{d.advantage.won ? `${Math.round((100 * d.advantage.converted) / d.advantage.won)}%` : '-'}</strong><small>winning positions won</small></div>
          </div>
          <div className="switch four" role="tablist" id="views">
            {Object.entries(views).map(([k, name]) => <button key={k} role="tab" aria-selected={k === view} onClick={() => set('view', k)}>{name}</button>)}
          </div>
          {view === 'results' && <Results d={d} />}
          {view !== 'results' && !d.reviewed && view !== 'openings' && <p className="empty">These come with the first reviews.</p>}
          {view === 'moves' && d.reviewed > 0 && <Mistakes d={d} />}
          {view === 'time' && d.reviewed > 0 && <ClockView d={d} />}
          {view === 'openings' && <Openings d={d} color={color} />}
        </>
      )}
    </div>
  )
}

/** What the sites say today. The choices below do not change it. */
function Ratings({ now }: { now: Insights['now'] }) {
  const day = 86_400_000
  return (
    <div className="tiles ratings" role="group" aria-label="Your ratings now">
      {now.map((r) => (
        <div key={r.source + r.speed}>
          <strong>{r.value}</strong><small>{sourceName[r.source]} {r.speed}</small>
          {r.provisional && <small className="aside">still settling, {r.games === 1 ? '1 rated game' : `${r.games} rated games`}</small>}
          {Date.now() - Date.parse(r.asOf) > 1.5 * day && <small className="aside">from {dateText(r.asOf)}</small>}
        </div>
      ))}
    </div>
  )
}

function Findings({ d, show }: { d: Insights; show: (view: string) => void }) {
  if (!d.findings.length) {
    return <p className="lead">{d.reviewed < 8 ? 'The first findings come after about 8 reviewed games.' : 'Nothing stands out clearly in these games.'}</p>
  }
  return (
    <section className="findings">
      <h2>What the numbers say</h2>
      <ol>
        {d.findings.map((f) => (
          <li key={f.key} className={f.good ? 'good' : undefined}>
            <b>{f.title}</b>
            <p>{f.text}</p>
            <div className="row">
              <small>From {f.rests}.</small>
              <button className="link" onClick={() => show(f.view)}>See the figures</button>
              {f.theme && <Link className="link" to={`/practice?theme=${f.theme}`}>Practise this</Link>}
            </div>
          </li>
        ))}
      </ol>
    </section>
  )
}

const endingNames: Record<string, string> = {
  mate: 'Checkmate', resign: 'Resignation', time: 'Time', abandoned: 'Left the game', stalemate: 'Stalemate', draw: 'Agreed, repeated or no material', other: 'Other',
}

function Results({ d }: { d: Insights }) {
  const lines = d.ratings.filter((l) => l.points.length > 1)
  return (
    <>
      {lines.map((l) => (
        <section key={l.key + l.speed}>
          <h2>Rating on {sourceName[l.key]}{l.speed && `, ${l.speed}`}</h2>
          <Trend points={l.points} label={`Rating on ${sourceName[l.key]}${l.speed && `, ${l.speed}`}`} />
        </section>
      ))}
      {d.trend.length > 1 && (
        <section>
          <h2>Accuracy</h2>
          <p className="lead">Each dot is a reviewed game, the line is the mean of ten.</p>
          <Trend points={d.trend} label="Accuracy" unit="%" smooth />
        </section>
      )}
      <section>
        <h2>By color</h2>
        <ScoreRows rows={d.colors} names={{ white: 'White', black: 'Black' }} />
      </section>
      <section>
        <h2>By opponent</h2>
        <ScoreRows rows={d.rivals} names={{ stronger: 'Rated 50 or more above you', even: 'About your rating', weaker: 'Rated 50 or more below you' }} />
      </section>
      <section>
        <h2>How your games end</h2>
        <table className="openings">
          <thead><tr><th>Ending</th><th>Won</th><th>Drawn</th><th>Lost</th></tr></thead>
          <tbody>{d.endings.map((e) => <tr key={e.key}><td>{endingNames[e.key] ?? e.key}</td><td>{e.wins}</td><td>{e.draws}</td><td>{e.losses}</td></tr>)}</tbody>
        </table>
      </section>
      {d.reviewed > 0 && (
        <section>
          <h2>Castling</h2>
          <p className="lead">From the {d.reviewed} reviewed games.</p>
          <ScoreRows rows={d.castled} names={{ early: 'By move 10', late: 'Later', never: 'Not at all' }} />
        </section>
      )}
    </>
  )
}

function Slips({ list, saved }: { list: Slip[]; saved?: boolean }) {
  const [all, setAll] = useState(false)
  const end: Record<string, string> = { stalemate: 'by stalemate', time: 'on time', mate: 'by checkmate', resign: 'by resignation' }
  return (
    <>
      <ul className="slips">
        {list.slice(0, all ? undefined : 5).map((s) => (
          <li key={s.gameId}>
            <Link to={`/games/${s.gameId}${s.ply ? `?ply=${s.ply}` : ''}`}>
              <b>{s.opponent}</b> <small>{dateText(s.playedAt)}</small>
              <span>{saved ? 'Down to' : 'Up to'} {s.peak.toFixed(0)}%, then {{ win: 'won', draw: 'drew', loss: 'lost' }[s.outcome]} {end[s.endedBy] ?? ''}{s.san && `. ${saved ? 'Their' : 'Your'} slip: ${s.san}`}</span>
            </Link>
          </li>
        ))}
      </ul>
      {list.length > 5 && <button className="link" onClick={() => setAll(!all)}>{all ? 'Show less' : `Show ${list.length - 5} more`}</button>}
    </>
  )
}

function Mistakes({ d }: { d: Insights }) {
  const a = d.advantage
  const total = Object.values(d.labels).reduce((x, y) => x + y, 0)
  return (
    <>
      <section>
        <h2>Won positions</h2>
        {a.won ? <p>You stood at 80% or better in {a.won} games and won {a.converted} of them.</p> : <p>No position at 80% or better yet.</p>}
        {a.slips.length > 0 && <Slips list={a.slips} />}
      </section>
      <section>
        <h2>Lost positions</h2>
        {a.lost ? <p>You stood at 20% or worse in {a.lost} games and still got something from {a.saved} of them.</p> : <p>No position at 20% or worse yet.</p>}
        {a.saves.length > 0 && <Slips list={a.saves} saved />}
      </section>
      <section>
        <h2>Big mistakes in 100 moves</h2>
        <p className="lead">A mistake, a miss or a blunder. Book moves, forced moves and lost positions do not count.</p>
        <h3>By phase</h3>
        <RateRows rows={d.phases} />
        <p className="fine">Accuracy: {d.phases.filter((p) => p.accuracy !== null).map((p) => `${p.key} ${p.accuracy!.toFixed(0)}`).join(', ')}.</p>
        <h3>By move number</h3>
        <RateRows rows={d.numbers} names={Object.fromEntries(d.numbers.map((n) => [n.key, `Moves ${n.key}`]))} />
        <h3>By the piece you move</h3>
        <RateRows rows={d.pieces} />
        <h3>After a mistake</h3>
        <RateRows rows={[d.after, d.others]} names={{ after: 'The move right after one', others: 'All other moves' }} />
      </section>
      <section>
        <h2>Their mistakes</h2>
        <p>{d.gifts.tries
          ? `Your opponents made a big mistake ${d.gifts.tries} times, and you punished ${d.gifts.hits} of them (${Math.round((100 * d.gifts.hits) / d.gifts.tries)}%).`
          : 'No big mistake of an opponent yet.'}</p>
      </section>
      <section>
        <h2>All your moves</h2>
        <ul className="label-list">
          {labelOrder.filter((l) => d.labels[l]).map((l) => (
            <li key={l}><Badge label={l} /> {labels[l].name}<b>{d.labels[l]}</b><small>{((100 * d.labels[l]!) / total).toFixed(1)}%</small></li>
          ))}
        </ul>
      </section>
    </>
  )
}

function ClockView({ d }: { d: Insights }) {
  const games = `From ${d.games === 1 ? '1 game' : `all ${d.games} games`}.`
  return (
    <>
      {d.timed > 0 ? (
        <>
          <section>
            <h2>Time for a move</h2>
            <div className="tiles">{d.clock.map((c) => <div key={c.key}><strong>{spent(c.value * 1000)}</strong><small>{c.key}</small></div>)}</div>
          </section>
          <section>
            <h2>Big mistakes by thinking time</h2>
            <p className="lead">In 100 moves. Long thinks come in hard positions, so more mistakes there are normal.</p>
            <RateRows rows={d.spent} names={{ 'under 5s': 'Under 5 seconds', '5-15s': '5 to 15 seconds', '15-30s': '15 to 30 seconds', '30-60s': '30 to 60 seconds', 'over 1m': 'Over a minute' }} />
          </section>
          <section>
            <h2>When the clock runs down</h2>
            <p className="lead">Big mistakes in 100 moves.</p>
            <RateRows rows={[d.trouble, d.calm]} names={{ trouble: 'Less than a minute left', calm: 'More than that' }} />
          </section>
        </>
      ) : <p className="empty">These games have no clock times.</p>}
      <section>
        <h2>In one sitting</h2>
        <p className="lead">Games within 90 minutes of each other. {games}</p>
        <ScoreRows rows={d.session} names={{ 1: 'First game', 2: 'Second', 3: 'Third', '4+': 'Fourth and later' }} />
        {d.rebound.games > 0 && <><h3>Right after a loss</h3><ScoreRows rows={[d.rebound]} names={{ rebound: 'The next game' }} /></>}
      </section>
      <section>
        <h2>By time of day</h2>
        <p className="lead">{games}</p>
        <ScoreRows rows={d.hours} names={{ morning: 'Morning, 5 to 12', afternoon: 'Afternoon, 12 to 5', evening: 'Evening, 5 to midnight', night: 'Night, midnight to 5' }} />
      </section>
    </>
  )
}

function Openings({ d, color }: { d: Insights; color: string }) {
  const [side, setSide] = useState<Color>('white')
  const [all, setAll] = useState(false)
  const pick = (color || side) as Color
  const list = d.openings.filter((o) => o.color === pick)
  const often = list.filter((o) => o.games >= 4)
  const share = (o: { wins: number; draws: number; games: number }) => (o.wins + o.draws / 2) / o.games
  const best = often.length > 1 ? often.reduce((a, b) => (share(b) > share(a) ? b : a)) : null
  const worst = often.length > 1 ? often.reduce((a, b) => (share(b) < share(a) ? b : a)) : null
  const accuracy = mean(list.map((o) => o.accuracy))
  return (
    <section>
      {!color && (
        <div className="chips first">
          {(['white', 'black'] as const).map((c) => <button key={c} aria-pressed={c === pick} onClick={() => setSide(c)}>As {c}</button>)}
        </div>
      )}
      {best && worst && best !== worst && (
        <p>Of those you had 4 times or more, the {best.key} brings the most points ({Math.round(100 * share(best))}%) and the {worst.key} the fewest ({Math.round(100 * share(worst))}%).</p>
      )}
      <table className="openings">
        <thead><tr><th>Opening</th><th>Games</th><th>Points</th><th>Accuracy</th></tr></thead>
        <tbody>
          {list.slice(0, all ? undefined : 8).map((o) => (
            <tr key={o.key}><td>{o.key}</td><td>{o.games}</td><td>{Math.round(100 * share(o))}%</td><td>{o.accuracy?.toFixed(0) ?? '-'}</td></tr>
          ))}
        </tbody>
      </table>
      {list.length > 8 && <button className="link" onClick={() => setAll(!all)}>{all ? 'Show less' : `Show ${list.length - 8} more`}</button>}
      <p className="fine">Accuracy is of the opening phase in the reviewed games{accuracy !== null && `, ${accuracy.toFixed(0)} on the whole`}. Weak moves that you repeat are on the <Link className="link" to="/coach">Coach</Link> page.</p>
    </section>
  )
}
