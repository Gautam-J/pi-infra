import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useDeferredValue, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { api, type Status, type Summary } from '../api'
import { Badge } from '../labels'
import { dateText, outcome, sourceName, speedText } from '../lib'

export const useStatus = () => useQuery({
  queryKey: ['status'], queryFn: () => api<Status>('/api/status'),
  refetchInterval: (q) => (q.state.data?.running || q.state.data?.queued ? 4000 : 30000),
})

function SyncCard({ status }: { status: Status }) {
  const client = useQueryClient()
  const sync = useMutation({
    mutationFn: () => api('/api/sync', {}),
    onSuccess: () => setTimeout(() => client.invalidateQueries(), 4000),
  })
  const left = status.queued + (status.running ? 1 : 0)
  const failed = status.sync.filter((s) => s.lastError)
  return (
    <section className="sync">
      <div>
        <strong>{status.done} of {status.total} games reviewed</strong>
        <p>{status.sync.map((s) => `${sourceName[s.source]} ${s.games}`).join(', ')}
          {left > 0 && `. ${left} to go, newest first.`}</p>
        {failed.map((s) => <p key={s.source} className="warn">{sourceName[s.source]} did not answer. The app tries again by itself.</p>)}
      </div>
      <button className="quiet" onClick={() => sync.mutate()} disabled={sync.isPending}>{sync.isPending ? 'Looking' : 'Check for new'}</button>
      <div className="meter" aria-hidden="true"><i style={{ width: `${status.total ? (100 * status.done) / status.total : 0}%` }} /></div>
    </section>
  )
}

export function GameRow({ g }: { g: Summary }) {
  const o = outcome(g)
  const mine = g.myColor
  const name = mine ? (mine === 'white' ? g.black : g.white) : `${g.white} - ${g.black}`
  const rating = mine === 'white' ? g.blackRating : mine === 'black' ? g.whiteRating : null
  const accuracy = mine === 'white' ? g.whiteAccuracy : mine === 'black' ? g.blackAccuracy : null
  const counts = (mine && g.counts[mine]) || {}
  const word = { win: 'Won', loss: 'Lost', draw: 'Drew', none: g.result }[o]
  return (
    <Link to={`/games/${g.id}`} className="game">
      <span className={`result ${o}`}>{word}</span>
      <span className="who">
        {mine && <i className={`side ${mine}`} title={`You had ${mine}`} />}
        <b>{name}</b>{rating && <small>{rating}</small>}
      </span>
      <span className="what">{g.opening?.split(':')[0] ?? 'Unusual opening'}</span>
      <span className="when">{[dateText(g.playedAt), sourceName[g.source], speedText(g)].filter(Boolean).join(', ')}</span>
      <span className="score">
        {g.status === 'done' || accuracy !== null
          ? <b>{accuracy?.toFixed(0) ?? ''}<small>{accuracy !== null && '%'}</small></b>
          : <small>{{ running: `${g.progress}%`, queued: 'Waiting', failed: 'Failed', none: g.plyCount ? '' : 'No moves', done: '' }[g.status]}</small>}
        <span className="marks">
          {(['brilliant', 'great', 'blunder'] as const).map((l) => counts[l]
            ? <span key={l}><Badge label={l} size={15} />{counts[l]}</span> : null)}
        </span>
      </span>
    </Link>
  )
}

const chips = [
  { text: 'All', source: '', outcome: '' }, { text: 'Won', source: '', outcome: 'win' }, { text: 'Lost', source: '', outcome: 'loss' },
  { text: 'Drew', source: '', outcome: 'draw' }, { text: 'Lichess', source: 'lichess', outcome: '' }, { text: 'Chess.com', source: 'chesscom', outcome: '' },
  { text: 'Pasted', source: 'pgn', outcome: '' },
]

export function Games() {
  const status = useStatus()
  const [chip, setChip] = useState(0)
  const [text, setText] = useState('')
  const q = useDeferredValue(text)
  const { source, outcome } = chips[chip]
  const busy = !!(status.data?.running || status.data?.queued)
  const games = useInfiniteQuery({
    queryKey: ['games', source, outcome, q],
    queryFn: ({ pageParam }) => api<{ games: Summary[]; total: number }>(`/api/games?${new URLSearchParams({ source, outcome, q, offset: String(pageParam) })}`),
    initialPageParam: 0,
    getNextPageParam: (last, all) => {
      const have = all.reduce((n, p) => n + p.games.length, 0)
      return last.games.length && have < last.total ? have : undefined
    },
    placeholderData: keepPreviousData,
    refetchInterval: busy ? 8000 : false,
  })
  const end = useRef<HTMLDivElement>(null)
  const { hasNextPage, fetchNextPage } = games
  useEffect(() => {
    const seen = new IntersectionObserver(([e]) => { if (e.isIntersecting && hasNextPage) fetchNextPage() }, { rootMargin: '600px' })
    if (end.current) seen.observe(end.current)
    return () => seen.disconnect()
  }, [hasNextPage, fetchNextPage, games.data])
  const list = games.data?.pages.flatMap((p) => p.games) ?? []
  return (
    <div className="page">
      <header className="top"><h1>Your games</h1></header>
      {status.data && <SyncCard status={status.data} />}
      <div className="filters">
        <input type="search" placeholder="Player or opening" aria-label="Search by player or opening" value={text} onChange={(e) => setText(e.target.value)} />
        <div className="chips">
          {chips.map((c, i) => <button key={c.text} aria-pressed={i === chip} onClick={() => setChip(i)}>{c.text}</button>)}
        </div>
      </div>
      {games.error && <p className="empty">{games.error.message}</p>}
      {games.data && !list.length && <p className="empty">{status.data?.total ? 'No game fits this filter.' : 'Your games are on their way from Lichess and Chess.com.'}</p>}
      <div className="games">{list.map((g) => <GameRow key={g.id} g={g} />)}</div>
      <div ref={end} />
    </div>
  )
}
