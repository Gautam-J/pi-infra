import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Chess } from 'chess.js'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useParams, useSearchParams } from 'react-router'
import { api, type Color, type Detail, type LabelName, type Ply } from '../api'
import { Back } from '../components/Back'
import { Board } from '../components/Board'
import { EvalGraph } from '../components/EvalGraph'
import { Badge, labelOrder, labels } from '../labels'
import { bad, clock, dateText, evalText, keyMoves, moveNumber, resultText, sourceName, speedText, spent } from '../lib'

interface Side { kind: 'line'; ply: number; fens: string[]; sans: string[]; ucis: string[]; at: number }
interface Retry { kind: 'retry'; ply: number; state: 'try' | 'wrong' | 'right'; round: number; played?: string }

function playLine(fen: string, sans: string[]): Pick<Side, 'fens' | 'sans' | 'ucis'> {
  const chess = new Chess(fen)
  const out = { fens: [fen], sans: [] as string[], ucis: [] as string[] }
  for (const san of sans) {
    try {
      const m = chess.move(san)
      out.fens.push(chess.fen())
      out.sans.push(m.san)
      out.ucis.push(m.from + m.to + (m.promotion ?? ''))
    } catch { break }
  }
  return out
}

export function Review() {
  const { id } = useParams()
  const client = useQueryClient()
  const game = useQuery({
    queryKey: ['game', id], queryFn: () => api<Detail>(`/api/games/${id}`),
    refetchInterval: (q) => (['queued', 'running'].includes(q.state.data?.status ?? '') ? 1500 : false),
  })
  const again = useMutation({
    mutationFn: () => api(`/api/games/${id}/review`, {}),
    onSuccess: () => client.invalidateQueries({ queryKey: ['game', id] }),
  })
  if (game.error) return <div className="page"><Back /><p className="empty">{game.error.message}</p></div>
  if (!game.data) return <div className="page"><Back /></div>
  return <Loaded key={game.data.id} g={game.data} onReview={() => again.mutate()} asked={again.isPending} />
}

function Loaded({ g, onReview, asked }: { g: Detail; onReview: () => void; asked: boolean }) {
  const [params, setParams] = useSearchParams()
  const n = g.plies.length
  const ply = Math.max(0, Math.min(n, Number(params.get('ply')) || 0))
  const [side, setSide] = useState<Side | Retry | null>(null)
  const [flip, setFlip] = useState(false)
  const [tab, setTab] = useState<'report' | 'moves'>(ply ? 'moves' : 'report')
  const mine = g.myColor
  const orientation: Color = (mine === 'black') !== flip ? 'black' : 'white'
  const reviewed = g.plies.some((p) => p.label)
  const blackFirst = g.plies[0]?.color === 'black'
  const cur: Ply | undefined = g.plies[ply - 1]
  const marks = useMemo(() => keyMoves(g.plies, mine, g.turningPly), [g, mine])
  const fenAt = (p: number) => (p > 0 ? g.plies[p - 1].fen : g.startFen)

  const goTo = useCallback((p: number) => {
    setSide(null)
    const to = Math.max(0, Math.min(n, p))
    if (to > 0) setTab('moves')
    setParams(to ? { ply: String(to) } : {}, { replace: true })
  }, [n, setParams])

  const step = useCallback((d: number) => {
    if (side?.kind === 'line') {
      const at = side.at + d
      if (at < 0) goTo(side.ply)
      else setSide({ ...side, at: Math.min(at, side.sans.length) })
      return
    }
    goTo(ply + d)
  }, [side, ply, goTo])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).closest('input, textarea')) return
      const act = { ArrowLeft: () => step(-1), ArrowRight: () => step(1), Home: () => goTo(0), End: () => goTo(n), f: () => setFlip((v) => !v) }[e.key]
      if (act) { e.preventDefault(); act() }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [step, goTo, n])

  const showLine = () => cur && setSide({ kind: 'line', ply, at: 1, ...playLine(fenAt(ply - 1), cur.line) })
  const retry = () => setSide({ kind: 'retry', ply, state: 'try', round: 0 })
  const tryMove = (uci: string) => {
    if (side?.kind !== 'retry' || !cur) return
    const right = uci.slice(0, 4) === cur.bestUci?.slice(0, 4)
      || (uci.slice(0, 4) === cur.secondUci?.slice(0, 4) && (cur.secondLoss ?? 99) < 2)
    setSide({ ...side, state: right ? 'right' : 'wrong', round: side.round + 1, played: uci })
  }

  // What the board shows: the game, a line of the engine, or a second try.
  let fen = fenAt(ply), last: string | null = cur?.uci ?? null, badge: LabelName | null = cur?.label ?? null
  let arrows: { uci: string; brush: 'best' | 'played' }[] = []
  if (side?.kind === 'line') {
    fen = side.fens[side.at]
    last = side.at ? side.ucis[side.at - 1] : null
    badge = side.at === 1 ? 'best' : null
  } else if (side?.kind === 'retry') {
    fen = fenAt(ply - 1)
    last = null
    badge = null
    if (side.state === 'right') arrows = [{ uci: side.played!, brush: 'best' }]
  } else if (cur?.label && cur.bestUci && cur.bestUci !== cur.uci && [...bad, 'good'].includes(cur.label)) {
    arrows = [{ uci: cur.bestUci, brush: 'best' }]
  }

  const shownWin = side ? null : ply === 0 ? 52 : cur?.win ?? null
  const top: Color = orientation === 'white' ? 'black' : 'white'
  const nextMark = marks.find((m) => m > ply)

  return (
    <div className="review">
      <div className="bar">
        <Back />
        <div className="bar-title">
          <b>{resultText(g)}</b>
          <small>{[dateText(g.playedAt), speedText(g)].filter(Boolean).join(', ')}</small>
        </div>
        {g.url && <a className="quiet button" href={g.url} target="_blank" rel="noreferrer">{sourceName[g.source]}</a>}
      </div>

      <div className="stage">
        <Player g={g} color={top} ply={ply} />
        <div className="board-row">
          <div className={`evalbar ${orientation}`} aria-hidden="true">
            <i style={{ height: `${shownWin ?? 50}%` }} />
            {cur && !side && <span className={(cur.win ?? 50) >= 50 === (orientation === 'white') ? 'low' : 'high'}>{evalText(cur.eval, cur.win)}</span>}
          </div>
          <Board fen={fen} orientation={orientation} lastMove={last} badge={badge} arrows={arrows}
            onMove={side?.kind === 'retry' && side.state !== 'right' ? tryMove : undefined}
            round={side?.kind === 'retry' ? side.round : 0} />
        </div>
        <Player g={g} color={orientation} ply={ply} />
      </div>

      <div className="panel">
        <div className="controls">
          <button aria-label="First position" onClick={() => goTo(0)} disabled={!ply && !side}>«</button>
          <button aria-label="Move back" onClick={() => step(-1)} disabled={!ply && !side}>‹</button>
          <button aria-label="Move forward" className="next" onClick={() => step(1)} disabled={side?.kind === 'line' ? side.at >= side.sans.length : ply >= n}>›</button>
          <button aria-label="Last position" onClick={() => goTo(n)} disabled={ply >= n && !side}>»</button>
          <button aria-label="Next key move" className="key" onClick={() => nextMark && goTo(nextMark)} disabled={!nextMark}>Key move</button>
          <button aria-label="Turn the board" onClick={() => setFlip(!flip)}>⇅</button>
        </div>

        {reviewed && <EvalGraph plies={g.plies} ply={ply} marks={marks} turning={g.turningPly} mine={mine} blackFirst={blackFirst} onPick={goTo} />}

        {side?.kind === 'line' && (
          <div className="bubble">
            <Badge label="best" size={30} />
            <div>
              <b>The engine's line</b>
              <p className="line">{side.sans.map((s, i) => (
                <button key={i} aria-pressed={i + 1 === side.at} onClick={() => setSide({ ...side, at: i + 1 })}>{s}</button>
              ))}</p>
              <button className="quiet" onClick={() => setSide(null)}>Back to the game</button>
            </div>
          </div>
        )}
        {side?.kind === 'retry' && (
          <div className="bubble" aria-live="polite">
            <Badge label={side.state === 'right' ? 'best' : side.state === 'wrong' ? 'miss' : 'great'} size={30} />
            <div>
              <b>{{ try: `Find a better move for ${cur?.color}`, wrong: 'Not that one', right: 'That is it' }[side.state]}</b>
              <p>{{ try: `You played ${cur?.san} here.`, wrong: 'Have another go.', right: `In the game, ${cur?.san}: ${cur?.comment}` }[side.state]}</p>
              <div className="row">
                {side.state !== 'right' && <button className="quiet" onClick={showLine}>Show me</button>}
                <button className="quiet" onClick={() => setSide(null)}>Back to the game</button>
              </div>
            </div>
          </div>
        )}
        {!side && cur?.label && <MoveCard g={g} cur={cur} blackFirst={blackFirst} onLine={showLine} onRetry={retry} />}

        {!reviewed && <Waiting g={g} onReview={onReview} asked={asked} />}

        <div className="switch" role="tablist">
          <button role="tab" aria-selected={tab === 'report'} onClick={() => setTab('report')}>Report</button>
          <button role="tab" aria-selected={tab === 'moves'} onClick={() => setTab('moves')}>Moves</button>
        </div>
        {tab === 'report'
          ? <Report g={g} goTo={goTo} blackFirst={blackFirst} onReview={onReview} asked={asked} />
          : <Moves g={g} ply={ply} goTo={goTo} blackFirst={blackFirst} />}
      </div>
    </div>
  )
}

function Player({ g, color, ply }: { g: Detail; color: Color; ply: number }) {
  // The clock after the newest move of this side.
  let time: number | null = null
  for (let i = ply - 1; i >= 0; i--) if (g.plies[i].color === color) { time = g.plies[i].clockMs; break }
  const accuracy = color === 'white' ? g.whiteAccuracy : g.blackAccuracy
  const rating = color === 'white' ? g.whiteRating : g.blackRating
  return (
    <div className="player">
      <i className={`side ${color}`} />
      <b>{g[color]}</b>{rating && <small>{rating}</small>}
      {accuracy !== null && <span className="acc">{accuracy.toFixed(1)}%</span>}
      {time !== null && <time>{clock(time)}</time>}
    </div>
  )
}

function Waiting({ g, onReview, asked }: { g: Detail; onReview: () => void; asked: boolean }) {
  if (!g.plies.length) return <p className="empty">This game ended before the first move.</p>
  if (g.status === 'running') return (
    <div className="waiting"><p>Stockfish is reading this game: {g.progress}%</p><div className="meter"><i style={{ width: `${g.progress}%` }} /></div></div>
  )
  return (
    <div className="waiting">
      <p>{g.status === 'failed' ? `The review failed: ${g.error}` : 'This game waits for its review.'}</p>
      <button className="primary" onClick={onReview} disabled={asked}>{g.status === 'failed' ? 'Try again' : 'Review it next'}</button>
    </div>
  )
}

function MoveCard({ g, cur, blackFirst, onLine, onRetry }: { g: Detail; cur: Ply; blackFirst: boolean; onLine: () => void; onRetry: () => void }) {
  const l = labels[cur.label!]
  const num = moveNumber(cur.ply - 1, blackFirst)
  const wrong = bad.includes(cur.label!)
  return (
    <div className="bubble" style={{ borderColor: l.color }}>
      <Badge label={cur.label!} size={30} />
      <div>
        {cur.ply === g.turningPly && <span className="turning">Turning point</span>}
        <b>{num.n}{num.white ? '.' : '...'} {cur.san} {l.article}</b>
        <p>{cur.comment}</p>
        <p className="facts">
          {evalText(cur.eval, cur.win)}
          {cur.loss >= 1 && <span>gave away {cur.loss.toFixed(0)}% of the win</span>}
          {cur.spentMs !== null && <span>took {spent(cur.spentMs)}</span>}
        </p>
        {cur.line.length > 0 && cur.bestUci !== cur.uci && cur.label !== 'best' && (
          <div className="row">
            <button className="quiet" onClick={onLine}>Show the best line</button>
            {wrong && <button className="quiet" onClick={onRetry}>Try again</button>}
          </div>
        )}
      </div>
    </div>
  )
}

function Report({ g, goTo, blackFirst, onReview, asked }: { g: Detail; goTo: (p: number) => void; blackFirst: boolean; onReview: () => void; asked: boolean }) {
  const left: Color = g.myColor ?? 'white'
  const right: Color = left === 'white' ? 'black' : 'white'
  const acc = (c: Color) => (c === 'white' ? g.whiteAccuracy : g.blackAccuracy)
  const site = (c: Color) => g.siteAccuracy[c === 'white' ? 0 : 1]
  const turn = g.turningPly ? g.plies[g.turningPly - 1] : null
  const num = turn && moveNumber(turn.ply - 1, blackFirst)
  if (g.whiteAccuracy === null && g.blackAccuracy === null) {
    return <p className="opening">{g.opening ? <><small>{g.eco}</small> {g.opening}</> : 'The report comes with the review.'}</p>
  }
  const who = (c: Color) => (c === g.myColor ? 'You' : g[c])
  return (
    <div className="report">
      <div className="versus">
        {[left, right].map((c) => (
          <div key={c}><small>{who(c)}</small><strong>{acc(c)?.toFixed(1) ?? '-'}</strong><small>accuracy</small></div>
        ))}
      </div>
      {g.opening && <p className="opening"><small>{g.eco}</small> {g.opening}</p>}
      {turn && num && (
        <button className="turn-card" onClick={() => goTo(turn.ply)}>
          <Badge label={turn.label!} size={26} />
          <span><small>The move that decided it</small><b>{num.n}{num.white ? '.' : '...'} {turn.san}</b> by {turn.color === g.myColor ? 'you' : g[turn.color]}. {turn.comment}</span>
        </button>
      )}
      <table className="counts">
        <thead><tr><th>{who(left)}</th><th className="sr">Label</th><th>{who(right)}</th></tr></thead>
        <tbody>
          {labelOrder.filter((l) => g.counts[left]?.[l] || g.counts[right]?.[l]).map((l) => (
            <tr key={l}>
              {[left, null, right].map((c, i) => c
                ? <td key={i}><button disabled={!g.counts[c]?.[l]} onClick={() => { const p = g.plies.find((q) => q.color === c && q.label === l); if (p) goTo(p.ply) }}>{g.counts[c]?.[l] ?? 0}</button></td>
                : <td key={i} className="label"><Badge label={l} size={20} />{labels[l].name}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
      <table className="counts phases">
        <caption>Accuracy by phase</caption>
        <tbody>
          {g.phases.map((p) => (
            <tr key={p.name}>
              <td>{p.accuracy[left === 'white' ? 0 : 1]?.toFixed(0) ?? '-'}</td>
              <td className="label"><button className="quiet" onClick={() => goTo(p.fromPly)}>{p.name[0].toUpperCase() + p.name.slice(1)}</button></td>
              <td>{p.accuracy[right === 'white' ? 0 : 1]?.toFixed(0) ?? '-'}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="fine">
        Accuracy by the Lichess formula{g.engine && `, from ${g.engine}`}.
        {site(left) !== null && ` ${sourceName[g.source]} itself says ${site(left)?.toFixed(0)} for ${g.myColor ? 'you' : g[left]} and ${site(right)?.toFixed(0) ?? '-'} for ${g[right]}.`}
        {' '}<button className="link" onClick={onReview} disabled={asked}>Review it again</button>
      </p>
    </div>
  )
}

function Moves({ g, ply, goTo, blackFirst }: { g: Detail; ply: number; goTo: (p: number) => void; blackFirst: boolean }) {
  const now = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    // Only the list scrolls, never the page.
    const b = now.current, list = b?.closest('.moves')
    if (b && list) list.scrollTo({ top: b.offsetTop - list.clientHeight / 2 })
  }, [ply])
  const rows: (Ply | null)[][] = []
  g.plies.forEach((p, i) => {
    const { n, white } = moveNumber(i, blackFirst)
    rows[n - 1] ??= [null, null]
    rows[n - 1][white ? 0 : 1] = p
  })
  return (
    <ol className="moves">
      {rows.map((r, i) => (
        <li key={i}>
          <span>{i + 1}.</span>
          {r.map((p, k) => p
            ? <button key={k} ref={p.ply === ply ? now : undefined} aria-current={p.ply === ply} onClick={() => goTo(p.ply)}>
                {p.label && <Badge label={p.label} size={16} />}{p.san}<small>{evalText(p.eval, p.win)}</small>
              </button>
            : <i key={k} />)}
        </li>
      ))}
    </ol>
  )
}
