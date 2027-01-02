import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Chess } from 'chess.js'
import { useEffect, useMemo, useRef, useState, type RefObject } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, type Drill } from '../api'
import { Back } from '../components/Back'
import { Board } from '../components/Board'
import { Share, type Shared } from '../components/Share'
import { SoundSwitch } from '../components/SoundSwitch'
import { Badge } from '../labels'
import { numbered } from '../lib'
import { linePGN } from '../pgn'
import { play, playMove } from '../sound'

export function DrillScreen() {
  const [params] = useSearchParams()
  const side = params.get('side') ?? ''
  const client = useQueryClient()
  const [set, setSet] = useState(0)
  const q = useQuery({
    queryKey: ['drill', side, set], queryFn: () => api<{ lines: Drill[] }>(`/api/repertoire/drill?side=${side}`),
    staleTime: Infinity, gcTime: 0, refetchOnWindowFocus: false,
  })
  const [at, setAt] = useState(0)
  // A line with a miss comes once more at the end, from the first miss on.
  const [again, setAgain] = useState<Drill[]>([])
  // The first answer in each position counts: position, known.
  const answers = useRef(new Map<string, boolean>())
  const [, count] = useState(0)
  const lines = q.data ? [...q.data.lines, ...again] : undefined
  const line = lines?.[at]
  const board = useRef<Shared | null>(null)
  const known = [...answers.current.values()].filter(Boolean).length, asked = answers.current.size

  const answer = (d: Drill, position: string, ok: boolean) => {
    const id = `${d.side} ${position}`
    if (answers.current.has(id)) return
    answers.current.set(id, ok)
    count((n) => n + 1)
    api('/api/repertoire/attempts', { side: d.side, position, solved: ok }).catch(() => { /* the drill goes on without a connection */ })
  }
  const next = (d: Drill, missed: string | null) => {
    if (missed && at < q.data!.lines.length) {
      const from = d.moves.findIndex((m) => m.position === missed)
      setAgain((a) => [...a, { ...d, moves: d.moves.map((m, i) => ({ ...m, ask: m.mine && i >= from })) }])
    }
    setAt(at + 1)
  }
  const more = () => { answers.current.clear(); setAgain([]); setAt(0); setSet(set + 1) }
  const over = lines && lines.length > 0 && !line
  useEffect(() => { if (over) client.invalidateQueries({ queryKey: ['repertoire'] }) }, [over, client])

  return (
    <div className="review practice">
      <div className="bar">
        <Back to="/repertoire" />
        <div className="bar-title"><b>{line ? `Line ${at + 1} of ${lines!.length}` : 'Drill'}</b>
          {line && <small>{line.name}</small>}</div>
        {line && <Share get={() => board.current!} />}
        <SoundSwitch />
      </div>
      {q.isPending && <p className="empty">Picking your lines.</p>}
      {q.error && <p className="empty">{q.error.message}</p>}
      {lines && !lines.length && <p className="empty">There is no line to drill yet. Write one in a public study on Lichess.</p>}
      {line && <PlayLine key={`${set}-${at}`} d={line} board={board} repeat={at >= q.data!.lines.length} last={at === lines!.length - 1}
        onAnswer={(p, ok) => answer(line, p, ok)} onNext={(missed) => next(line, missed)} />}
      {over && (
        <div className="done">
          <Badge label={known === asked ? 'brilliant' : 'best'} size={64} />
          <h1>{known} of {asked} moves known</h1>
          <p>{known === asked ? 'All of them, from memory.' : `The ${asked - known === 1 ? 'one' : asked - known} you missed ${asked - known === 1 ? 'comes' : 'come'} back tomorrow. The others come back later.`}</p>
          <div className="row"><button className="primary" onClick={more}>Drill more</button><Link className="quiet button" to="/repertoire">Back to the repertoire</Link></div>
        </div>
      )}
    </div>
  )
}

function PlayLine({ d, board, repeat, last, onAnswer, onNext }: {
  d: Drill; board: RefObject<Shared | null>; repeat: boolean; last: boolean; onAnswer: (position: string, ok: boolean) => void; onNext: (missed: string | null) => void
}) {
  const [at, setAt] = useState(0)
  const [state, setState] = useState<'play' | 'wrong' | 'shown' | 'also'>('play')
  const [tried, setTried] = useState('')
  const [round, setRound] = useState(0)
  const [missed, setMissed] = useState<string | null>(null)
  const fens = useMemo(() => {
    const c = new Chess()
    return [c.fen(), ...d.moves.map((m) => { c.move(m.san); return c.fen() })]
  }, [d])
  const step = d.moves[at], before = d.moves[at - 1]
  const over = at >= d.moves.length
  const first = d.moves.findIndex((m) => m.ask)

  // Up to the end, the PGN stops at the board: the next move is the question.
  useEffect(() => {
    board.current = {
      fen: fens[at], name: d.name,
      ...(at ? { pgn: linePGN({ Event: d.name, Site: d.url }, d.moves.slice(0, at).map((m) => ({ move: m.san, ...(over && { note: m.note, marks: m.marks }) }))) }
        : { why: 'The PGN comes with the first move.' }),
    }
  }, [board, fens, at, d, over])

  // The other side answers by itself, and so do the moves that he knows.
  useEffect(() => {
    if (!step || step.ask) return
    const t = setTimeout(() => { playMove(step.san); setAt(at + 1); setState('play') }, at < first ? 350 : before?.marks?.length ? 1400 : 600)
    return () => clearTimeout(t)
  }, [step, at, first, before])

  const onMove = (uci: string) => {
    if (uci.slice(0, 4) === step.uci.slice(0, 4)) {
      playMove(step.san)
      if (state === 'play') onAnswer(step.position!, true)
      setAt(at + 1)
      setState('play')
      if (at + 1 === d.moves.length) play('solved', 0.15)
      return
    }
    setRound(round + 1)
    if (step.also?.some((u) => u.slice(0, 4) === uci.slice(0, 4))) { setState('also'); return }
    play('wrong')
    miss()
    try { setTried(new Chess(fens[at]).move({ from: uci.slice(0, 2), to: uci.slice(2, 4), promotion: 'q' }).san) } catch { setTried('') }
    setState(state === 'play' || state === 'also' ? 'wrong' : 'shown')
  }
  const miss = () => {
    onAnswer(step.position!, false)
    if (!missed) setMissed(step.position!)
  }
  const show = () => { miss(); setState('shown') }

  const num = step && numbered(step.san, at)
  // His last move and its note stay on the card while the reply comes.
  const mineAt = d.moves.slice(0, at).findLastIndex((m) => m.mine)
  const mine = mineAt >= Math.max(0, first) ? d.moves[mineAt] : null
  const pointer = step && (state === 'shown' || state === 'also') ? [{ uci: step.uci, brush: 'best' as const }] : []
  return (
    <>
      <div className="stage">
        <div className="board-row">
          <Board fen={fens[at]} orientation={d.side} lastMove={before?.uci ?? null} round={round} arrows={pointer}
            marks={state === 'play' && before?.mine ? before.marks : undefined}
            badge={before?.mine && before.ask && state === 'play' ? 'book' : null} onMove={step?.ask ? onMove : undefined} />
        </div>
      </div>
      <div className="panel">
        <div className="bubble" aria-live="polite">
          <Badge label={over ? 'best' : state === 'wrong' ? 'miss' : 'book'} size={30} />
          <div>
            {over
              ? <><b>{missed ? 'That is the whole line' : 'You know this line'}</b><p>{missed ? 'It comes once more in this drill.' : `${d.name}, to the end of your study.`}</p></>
              : state === 'wrong' ? <><b>{tried ? `${tried} is not in your study` : 'Not that one'}</b><p>Have another go.</p></>
              : state === 'shown' ? <><b>Your study plays {num}</b><p>{step.note || 'Play it on the board to go on.'}</p></>
              : state === 'also' ? <><b>That is in your studies too</b><p>This line goes on with {num}.</p></>
              : step.ask ? <><b>{at < 2 ? `Your first move as ${d.side}?` : 'Your move'}</b><p>{at > 0 && before && !before.mine ? `They played ${numbered(before.san, at - 1)}.` : 'Play the move of your study.'}</p></>
              : <><b>{at < first ? 'Up to your next move' : 'Yes'}</b><p>{at < first ? 'You know the way here.' : 'They are about to answer.'}</p></>}
            {mine?.note && state === 'play' && <p className="note">{numbered(mine.san, mineAt)}: {mine.note}</p>}
            {repeat && at === 0 && <p className="fine">Once more, from the move that you missed.</p>}
          </div>
        </div>
        <div className="row spread">
          {over
            ? <><button className="primary" autoFocus onClick={() => onNext(missed && !repeat ? missed : null)}>{last && !(missed && !repeat) ? 'Finish' : 'Next line'}</button>
              <a className="quiet button" href={d.url} target="_blank" rel="noreferrer">Open the study</a></>
            : step.ask && state !== 'shown' && state !== 'also' && <button className="quiet" onClick={show}>Show me</button>}
        </div>
      </div>
    </>
  )
}
