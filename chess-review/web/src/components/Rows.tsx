import type { Rate, Score } from '../api'

const points = (s: Score) => Math.round((100 * (s.wins + s.draws / 2)) / s.games)

/** Results as a bar of won, drawn and lost, with the share of the points. */
export function ScoreRows({ rows, names }: { rows: Score[]; names?: Record<string, string> }) {
  const shown = rows.filter((r) => r.games > 0)
  return (
    <ul className="rows">
      {shown.map((r) => (
        <li key={r.key}>
          <span>{names?.[r.key] ?? r.key}</span>
          <b>{points(r)}%</b>
          <span className="wdl" aria-hidden="true">
            {r.wins > 0 && <i className="w" style={{ flexGrow: r.wins }} />}
            {r.draws > 0 && <i className="d" style={{ flexGrow: r.draws }} />}
            {r.losses > 0 && <i className="l" style={{ flexGrow: r.losses }} />}
          </span>
          <small>{r.wins} won, {r.draws} drawn, {r.losses} lost</small>
        </li>
      ))}
    </ul>
  )
}

/** Fewer moves than this say little. */
const enough = 25

/** Big mistakes in 100 moves, one bar for each group. */
export function RateRows({ rows, names }: { rows: Rate[]; names?: Record<string, string> }) {
  const per = (r: Rate) => (100 * r.big) / r.moves
  const shown = rows.filter((r) => r.moves > 0)
  const most = Math.max(...shown.filter((r) => r.moves >= enough).map(per), 1)
  return (
    <ul className="rows">
      {shown.map((r) => (
        <li key={r.key} className={r.moves < enough ? 'thin' : undefined}>
          <span>{names?.[r.key] ?? r.key[0].toUpperCase() + r.key.slice(1)}</span>
          <b>{r.moves < enough ? '-' : per(r).toFixed(0)}</b>
          <span className="meter"><i style={{ width: r.moves < enough ? 0 : `${(100 * per(r)) / most}%` }} /></span>
          <small>{r.moves < enough ? `only ${r.moves} moves so far` : `${r.big} in ${r.moves} moves`}</small>
        </li>
      ))}
    </ul>
  )
}
