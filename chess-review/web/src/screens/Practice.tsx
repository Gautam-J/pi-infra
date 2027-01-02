import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Chess } from 'chess.js'
import { useEffect, useMemo, useRef, useState, type RefObject } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, type Color, type Item } from '../api'
import { Back } from '../components/Back'
import { Board } from '../components/Board'
import { Share, type Shared } from '../components/Share'
import { SoundSwitch } from '../components/SoundSwitch'
import { Badge } from '../labels'
import { linePGN } from '../pgn'
import { play, playMove } from '../sound'

export function Practice() {
  const [params] = useSearchParams()
  const theme = params.get('theme') ?? ''
  const [set, setSet] = useState(0)
  const client = useQueryClient()
  const q = useQuery({
    queryKey: ['practice', theme, set], queryFn: () => api<{ items: Item[] }>(`/api/practice?theme=${encodeURIComponent(theme)}`),
    staleTime: Infinity, gcTime: 0, refetchOnWindowFocus: false,
  })
  const [at, setAt] = useState(0)
  const [results, setResults] = useState<boolean[]>([])
  const items = q.data?.items
  const again = () => { setAt(0); setResults([]); setSet(set + 1); client.invalidateQueries({ queryKey: ['coach'] }) }
  const item = items?.[at]
  const board = useRef<Shared | null>(null)
  const solved = results.filter(Boolean).length
  return (
    <div className="review practice">
      <div className="bar">
        <Back to="/coach" />
        <div className="bar-title"><b>{item ? `${at + 1} of ${items!.length}` : 'Practice'}</b></div>
        <div className="ticks" aria-label={`${solved} solved so far`}>
          {items?.map((_, i) => <i key={i} className={i < results.length ? (results[i] ? 'hit' : 'slip') : i === at ? 'now' : ''} />)}
        </div>
        {item && <Share get={() => board.current!} />}
        <SoundSwitch />
      </div>
      {q.isPending && <p className="empty">Picking your positions.</p>}
      {q.error && <p className="empty">{q.error.message}</p>}
      {items && !items.length && <p className="empty">Nothing to practise yet. Puzzles need a connection to Lichess, and your own positions come with the reviews.</p>}
      {item && <Solve key={`${set}-${at}`} item={item} board={board} last={at === items!.length - 1}
        onDone={(ok) => setResults((r) => (r.length > at ? r : [...r, ok]))} onNext={() => setAt(at + 1)} />}
      {items && items.length > 0 && !item && (
        <div className="done">
          <Badge label={solved >= items.length * 0.8 ? 'brilliant' : 'best'} size={64} />
          <h1>{solved} of {items.length} solved</h1>
          <p>{solved === items.length ? 'A clean sheet.' : 'Positions from your own games that you missed come back tomorrow.'}</p>
          <div className="row"><button className="primary" onClick={again}>Ten more</button><Link className="quiet button" to="/coach">Back to the coach</Link></div>
        </div>
      )}
    </div>
  )
}

/** One position. The first wrong move or a look at the answer counts as a miss. */
function Solve({ item, board, last, onDone, onNext }: { item: Item; board: RefObject<Shared | null>; last: boolean; onDone: (ok: boolean) => void; onNext: () => void }) {
  const start = useRef(Date.now())
  const [played, setPlayed] = useState<string[]>([])
  const [state, setState] = useState<'play' | 'wrong' | 'solved' | 'shown'>('play')
  const [round, setRound] = useState(0)
  const [clean, setClean] = useState(true)
  const sent = useRef(false)
  const me: Color = item.fen.split(' ')[1] === 'w' ? 'white' : 'black'

  const chess = useMemo(() => {
    const c = new Chess(item.fen)
    played.forEach((u) => c.move({ from: u.slice(0, 2), to: u.slice(2, 4), promotion: u[4] }))
    return c
  }, [item, played])
  const answer = useMemo(() => {
    const c = new Chess(item.fen)
    return item.moves.map((u) => c.move({ from: u.slice(0, 2), to: u.slice(2, 4), promotion: u[4] }).san)
  }, [item])

  const report = (ok: boolean) => {
    if (sent.current) return
    sent.current = true
    onDone(ok)
    api('/api/practice/attempts', {
      puzzle: item.puzzle, theme: item.theme, gameId: item.gameId, ply: item.ply, solved: ok, spentMs: Date.now() - start.current,
    }).catch(() => { /* the practice goes on without a connection */ })
  }

  const finished = state === 'solved' || state === 'shown'
  const myTurn = played.length % 2 === 0
  // What he shares is for others too, so it does not say "your". The PGN has
  // the answer in it, so it comes only when this one is over.
  useEffect(() => {
    const event = item.kind === 'puzzle' ? `Lichess puzzle ${item.puzzle}` : item.title.replace(/^Your game/, 'Game')
    board.current = {
      fen: chess.fen(), name: event,
      ...(finished ? {
        pgn: linePGN(item.kind === 'puzzle' ? { Event: event, Site: `https://lichess.org/training/${item.puzzle}` } : { Event: event },
          item.moves.map((move) => ({ move })), item.fen),
      } : { why: 'The PGN has the answer in it, so it comes when you have solved this one.' }),
    }
  }, [board, chess, finished, item])
  // The reply of the other side comes by itself.
  useEffect(() => {
    if (finished || myTurn || played.length >= item.moves.length) return
    const t = setTimeout(() => { playMove(answer[played.length]); setPlayed([...played, item.moves[played.length]]) }, 450)
    return () => clearTimeout(t)
  }, [played, finished, myTurn, item, answer])

  const onMove = (uci: string) => {
    const want = item.moves[played.length]
    const c = new Chess(chess.fen())
    let mates = false, san = ''
    try { san = c.move({ from: uci.slice(0, 2), to: uci.slice(2, 4), promotion: want[4] ?? 'q' }).san; mates = c.isCheckmate() } catch { /* not legal */ }
    // Any mate is right, as on Lichess.
    if (uci.slice(0, 4) !== want.slice(0, 4) && !mates) {
      play('wrong'); setState('wrong'); setClean(false); setRound(round + 1); report(false)
      return
    }
    const next = [...played, mates && uci.slice(0, 4) !== want.slice(0, 4) ? uci + (want[4] ? 'q' : '') : want]
    setPlayed(next)
    playMove(san)
    if (mates || next.length >= item.moves.length) { play('solved', mates ? 0.5 : 0.15); setState('solved'); report(clean) } else setState('play')
  }
  const show = () => { playMove(answer.at(-1)!); setPlayed(item.moves); setState('shown'); setClean(false); report(false) }

  return (
    <>
      <div className="stage">
        <div className="board-row">
          <Board fen={chess.fen()} orientation={me} lastMove={played.at(-1) ?? item.last ?? null} round={round}
            badge={state === 'solved' && myTurn === false ? 'best' : null} onMove={!finished && myTurn ? onMove : undefined} />
        </div>
      </div>
      <div className="panel">
        <div className="bubble" aria-live="polite">
          <Badge label={{ play: 'great', wrong: 'miss', solved: 'best', shown: 'book' }[state] as 'great'} size={30} />
          <div>
            <b>{{ play: played.length ? 'Yes. What next?' : `Find the best move for ${me}`, wrong: 'Not that one. Try again', solved: clean ? 'Solved' : 'That is it', shown: 'The answer' }[state]}</b>
            {!finished && <p>{item.title}{item.rating ? `, rated ${item.rating}` : ''}.</p>}
            {finished && <p className="answer">{answer.join(' ')}</p>}
            {finished && item.kind === 'own' && <p>You played {item.played}. {item.comment}</p>}
            {finished && <p className="theme"><b>{item.name}.</b> {item.tip}</p>}
          </div>
        </div>
        <div className="row spread">
          {finished
            ? <><button className="primary" onClick={onNext} autoFocus>{last ? 'Finish' : 'Next'}</button>
              {item.kind === 'own' && <Link className="quiet button" to={`/games/${item.gameId}?ply=${item.ply}`}>See the game</Link>}</>
            : <button className="quiet" onClick={show}>Show the answer</button>}
        </div>
      </div>
    </>
  )
}
