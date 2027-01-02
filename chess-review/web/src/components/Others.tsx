import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, type Other } from '../api'
import { match, wordsOf } from '../search'
import { shownTag, type Header } from '../tags'
import { Marked } from './Marked'
import { Remove } from './Remove'

const atOnce = 50

/** The reviewed games between others. They stay out of everything else. */
export function Others() {
  const [find, setFind] = useState('')
  const [all, setAll] = useState(false)
  const q = useQuery({
    queryKey: ['others'], queryFn: () => api<{ games: Other[] }>('/api/games/others'),
    refetchInterval: (x) => (x.state.data?.games.some((g) => g.status === 'queued' || g.status === 'running') ? 4000 : false),
  })
  const games = q.data?.games ?? []
  const words = wordsOf(find)
  const shown = games.flatMap((g) => {
    const because = match([g.white, g.black, g.opening].join(' '), g.tags, words)
    return because ? [{ g, because }] : []
  })
  return (
    <>
      {q.error && <p className="warn">{q.error.message}</p>}
      {q.data && !games.length && <p className="lead">Nothing yet. Paste the game of anyone above, and tap Review the game. It gets the same review as yours, and stays out of your games, insights and coach.</p>}
      {games.length > 0 && <div className="filters"><input type="search" value={find} onChange={(e) => setFind(e.target.value)} placeholder="Player, opening, event, year" aria-label="Search the reviewed games" /></div>}
      {games.length > 0 && !shown.length && <p className="lead">No player, opening or details have “{find.trim()}”.</p>}
      <ul className="saved others">{(all ? shown : shown.slice(0, atOnce)).map(({ g, because }) => <Row key={g.id} g={g} words={words} because={because} />)}</ul>
      {!all && shown.length > atOnce && <button className="quiet" onClick={() => setAll(true)}>Show all {shown.length}</button>}
    </>
  )
}

function Row({ g, words, because }: { g: Other; words: string[]; because: Header[] }) {
  const client = useQueryClient()
  const state = { running: `Reviewing, ${g.progress}%`, queued: 'Waits for its review', failed: 'The review failed', none: 'No moves', done: '' }[g.status]
  const side = (color: 'white' | 'black') => {
    const rating = color === 'white' ? g.whiteRating : g.blackRating, accuracy = color === 'white' ? g.whiteAccuracy : g.blackAccuracy
    return (
      <span className="one"><i className={`side ${color}`} /><b><Marked text={g[color]} words={words} /></b>{rating && <small>{rating}</small>}
        {accuracy !== null && <em>{accuracy.toFixed(0)}%</em>}</span>
    )
  }
  const more = because.filter((k) => k !== 'Date' && k !== 'Result')
  return (
    <li>
      <Link to={`/games/${g.id}`}>
        <span className="result">{shownTag({ Result: g.result }, 'Result') || '*'}</span>
        <span className="about-game">
          {side('white')}{side('black')}
          <small><Marked text={[g.opening?.split(':')[0], shownTag(g.tags, 'Date')].filter(Boolean).join(', ')} words={words} /></small>
          {more.map((k) => <small key={k} className="because">{k}: <Marked text={shownTag(g.tags, k)} words={words} /></small>)}
          {state && <small className="state">{state}</small>}
        </span>
      </Link>
      <Remove path={`/api/games/${g.id}`} name={`${g.white} - ${g.black}`} onDone={() => client.invalidateQueries({ queryKey: ['others'] })} />
    </li>
  )
}
