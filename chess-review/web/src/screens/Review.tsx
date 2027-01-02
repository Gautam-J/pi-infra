import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Chess } from 'chess.js'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { api, type Color, type Detail, type Insights, type LabelName, type Ply, type SideNotes, type Trace } from '../api'
import { Back } from '../components/Back'
import { Board } from '../components/Board'
import { EvalGraph } from '../components/EvalGraph'
import { Material } from '../components/Material'
import { Share } from '../components/Share'
import { SoundSwitch } from '../components/SoundSwitch'
import { TimeGraph } from '../components/TimeGraph'
import { Badge, labelOrder, labels } from '../labels'
import { useWide } from '../wide'
import { bad, clock, dateText, evalText, keyMoves, numbered, moveNumber, resultText, sourceName, speedText, spent } from '../lib'
import { play, playMove } from '../sound'
import { shownTag, tagsOf } from '../tags'

interface Side { kind: 'line'; reply?: boolean; study?: boolean; ply: number; fens: string[]; sans: string[]; ucis: string[]; at: number }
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
  const [graph, setGraph] = useState<'win' | 'time'>('win')
  const wide = useWide()
  const timed = g.plies.some((p) => p.spentMs !== null)
  const mine = g.myColor
  const tags = useMemo(() => tagsOf(g.pgn), [g.pgn])
  const orientation: Color = (mine === 'black') !== flip ? 'black' : 'white'
  const reviewed = g.plies.some((p) => p.label)
  const blackFirst = g.plies[0]?.color === 'black'
  const cur: Ply | undefined = g.plies[ply - 1]
  const marks = useMemo(() => keyMoves(g.plies, mine, g.turningPly), [g, mine])
  const fenAt = (p: number) => (p > 0 ? g.plies[p - 1].fen : g.startFen)

  const goTo = useCallback((p: number, quiet?: boolean) => {
    setSide(null)
    const to = Math.max(0, Math.min(n, p))
    // Forward has the sound of the move. A step back is a plain one.
    if (!quiet && to !== ply) {
      if (to > ply) playMove(g.plies[to - 1].san, to === n)
      else play('move')
    }
    if (to > 0) setTab('moves')
    setParams(to ? { ply: String(to) } : {}, { replace: true })
  }, [n, ply, g, setParams])

  const walk = (s: Side, at: number) => {
    if (at > 0) playMove(s.sans[at - 1])
    else play('move')
    setSide({ ...s, at })
  }

  const step = useCallback((d: number) => {
    if (side?.kind === 'line') {
      const at = side.at + d
      if (at < 0) goTo(side.ply)
      else if (at <= side.sans.length) walk(side, at)
      return
    }
    goTo(ply + d)
  }, [side, ply, goTo])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).closest('input, textarea, dialog')) return
      const act = { ArrowLeft: () => step(-1), ArrowRight: () => step(1), Home: () => goTo(0), End: () => goTo(n), f: () => setFlip((v) => !v) }[e.key]
      if (act) { e.preventDefault(); act() }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [step, goTo, n])

  // On a phone the card stands below the board: bring the board back.
  const lookUp = () => window.scrollTo({ top: 0, behavior: 'smooth' })
  const showLine = (at = 1) => { if (!cur) return; lookUp(); walk({ kind: 'line', ply, at, ...playLine(fenAt(ply - 1), cur.line) }, at) }
  const showReply = () => { if (!cur) return; lookUp(); walk({ kind: 'line', reply: true, ply, at: 1, ...playLine(cur.fen, cur.reply) }, 1) }
  const left = g.lines && g.lines.ply > 0 ? g.lines : null
  const showStudy = () => {
    if (!left?.study.length) return
    lookUp()
    walk({ kind: 'line', study: true, ply: left.ply, at: 1, ...playLine(fenAt(left.ply - 1), left.study[0].line) }, 1)
  }
  const retry = () => { lookUp(); setSide({ kind: 'retry', ply, state: 'try', round: 0 }) }
  const tryMove = (uci: string) => {
    if (side?.kind !== 'retry' || !cur) return
    const right = uci.slice(0, 4) === cur.bestUci?.slice(0, 4)
      || (uci.slice(0, 4) === cur.secondUci?.slice(0, 4) && (cur.secondLoss ?? 99) < 2)
    if (right) {
      const m = new Chess(fenAt(ply - 1)).move({ from: uci.slice(0, 2), to: uci.slice(2, 4), promotion: 'q' })
      playMove(m.san)
      play('solved', 0.15)
    } else play('wrong')
    setSide({ ...side, state: right ? 'right' : 'wrong', round: side.round + 1, played: uci })
  }

  // What the board shows: the game, a line of the engine, or a second try.
  let fen = fenAt(ply), last: string | null = cur?.uci ?? null, badge: LabelName | null = cur?.label ?? null
  let arrows: { uci: string; brush: 'best' | 'played' }[] = []
  if (side?.kind === 'line') {
    fen = side.fens[side.at]
    last = side.at ? side.ucis[side.at - 1] : side.reply ? cur!.uci : null
    badge = side.at === 1 && !side.reply && !side.study ? 'best' : side.at === 0 && side.reply ? cur!.label! : null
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

  // The card of a wrong move has the better moves in it, so it stays while he
  // walks through them. Any other line has a card of its own.
  const better = side?.kind === 'line' && !side.reply && !side.study && cur?.label && bad.includes(cur.label) ? side.at : null

  const graphs = reviewed && (
    <div className="graphs">
      {timed && (
        <div className="graph-pick" role="group" aria-label="Graph">
          <button aria-pressed={graph === 'win'} onClick={() => setGraph('win')}>Who stands better</button>
          <button aria-pressed={graph === 'time'} onClick={() => setGraph('time')}>Time for each move</button>
        </div>
      )}
      {(graph === 'win' || !timed
        ? <EvalGraph plies={g.plies} ply={ply} marks={marks} turning={g.turningPly} mine={mine} blackFirst={blackFirst} onPick={(p) => goTo(p, true)} />
        : <TimeGraph plies={g.plies} ply={ply} mine={mine ?? 'white'} blackFirst={blackFirst} onPick={goTo} />)}
      {timed && graph === 'time' && <p className="fine">{mine ? 'Your' : "White's"} moves go up, {mine ? 'theirs' : "Black's"} go down. A colored bar is a big mistake.</p>}
    </div>
  )
  const card = (side || ply > 0 || !reviewed) && (
    <div className="card" key="card">
      {side?.kind === 'line' && better === null && (
        <div className="bubble">
          <Badge label={side.study ? 'book' : side.reply ? cur!.label! : 'best'} size={30} />
          <div>
            <b>{side.study ? 'From your study' : side.reply ? `What ${cur!.san} allows` : "The engine's line"}</b>
            <p className="line">{side.sans.map((s, i) => (
              <button key={i} aria-pressed={i + 1 === side.at} onClick={() => walk(side, i + 1)}>{s}</button>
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
            <p>{{ try: `${mine ? 'You' : cur && g[cur.color]} played ${cur?.san} here.`, wrong: 'Have another go.', right: `In the game, ${cur?.san}: ${cur?.comment}` }[side.state]}</p>
            <div className="row">
              {side.state !== 'right' && <button className="quiet" onClick={() => showLine()}>Show me</button>}
              <button className="quiet" onClick={() => setSide(null)}>Back to the game</button>
            </div>
          </div>
        </div>
      )}
      {(!side || better !== null) && left?.ply === ply && ply > 0 && (
        <div className="left-here"><Badge label="book" size={20} /><span>{leftText(g, left)}</span>
          {left.study.length > 0 && <button className="link" onClick={showStudy}>Show my line</button>}</div>
      )}
      {(!side || better !== null) && cur?.label && (
        <MoveCard g={g} cur={cur} blackFirst={blackFirst} at={better} onLine={showLine} onBack={() => setSide(null)} onReply={showReply} onRetry={retry} />
      )}

      {!reviewed && <Waiting g={g} onReview={onReview} asked={asked} />}
    </div>
  )
  const list = (
    <div className="list" key="list">
      <div className="switch" role="tablist">
        <button role="tab" aria-selected={tab === 'report'} onClick={() => setTab('report')}>Report</button>
        <button role="tab" aria-selected={tab === 'moves'} onClick={() => setTab('moves')}>Moves</button>
      </div>
      <div className="tab-body" key={tab}>{tab === 'report'
        ? <Report g={g} onStudy={showStudy} goTo={goTo} blackFirst={blackFirst} onReview={onReview} asked={asked} />
        : <Moves g={g} ply={ply} goTo={goTo} blackFirst={blackFirst} />}</div>
    </div>
  )

  return (
    <div className="review game-review">
      <div className="bar">
        <Back to={mine ? '/' : '/analysis?list=reviewed'} />
        <div className="bar-title">
          <b>{resultText(g)}</b>
          <small>{(mine ? [dateText(g.playedAt), speedText(g)] : [shownTag(tags, 'Event'), shownTag(tags, 'Date')]).filter(Boolean).join(', ')}</small>
        </div>
        <Share get={() => ({ fen, pgn: `${g.pgn.trim()}\n`, name: [g.white, g.black, mine ? g.playedAt.slice(0, 10) : shownTag(tags, 'Date')].join(' ') })} />
        <SoundSwitch />
        {g.url && <a className="quiet button" href={g.url} target="_blank" rel="noreferrer">{sourceName[g.source]}</a>}
      </div>

      <div className="stage">
        <Player g={g} color={top} ply={ply} fen={fen} />
        <div className="board-row">
          <div className={`evalbar ${orientation}`} aria-hidden="true">
            <i style={{ height: `${shownWin ?? 50}%` }} />
            {cur && !side && <span className={(cur.win ?? 50) >= 50 === (orientation === 'white') ? 'low' : 'high'}>{evalText(cur.eval, cur.win)}</span>}
          </div>
          <Board fen={fen} orientation={orientation} lastMove={last} badge={badge} arrows={arrows}
            onMove={side?.kind === 'retry' && side.state !== 'right' ? tryMove : undefined}
            round={side?.kind === 'retry' ? side.round : 0} />
        </div>
        <Player g={g} color={orientation} ply={ply} fen={fen} />
        {wide && graphs}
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

        {/* On a wide screen the list stands above the card, in a place of its
            own: what the engine says about a move never pushes it around. On a
            phone the card comes right after the board, and the graph last. */}
        {wide ? <>{list}{card}</> : <>{card}{list}{graphs}</>}
      </div>
    </div>
  )
}

function Player({ g, color, ply, fen }: { g: Detail; color: Color; ply: number; fen: string }) {
  // The clock after the newest move of this side.
  let time: number | null = null
  for (let i = ply - 1; i >= 0; i--) if (g.plies[i].color === color) { time = g.plies[i].clockMs; break }
  const accuracy = color === 'white' ? g.whiteAccuracy : g.blackAccuracy
  const rating = color === 'white' ? g.whiteRating : g.blackRating
  return (
    <div className="player">
      <i className={`side ${color}`} />
      <b>{g[color]}</b>{rating && <small>{rating}</small>}
      <Material fen={fen} color={color} />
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

interface CardProps {
  g: Detail; cur: Ply; blackFirst: boolean
  /** The move of the better line on the board; null while the board shows the game. */
  at: number | null
  onLine: (at: number) => void; onBack: () => void; onReply: () => void; onRetry: () => void
}

function MoveCard({ g, cur, blackFirst, at, onLine, onBack, onReply, onRetry }: CardProps) {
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
        {wrong && cur.line.length > 0 && (
          <p className="better" role="group" aria-label="The better moves">{cur.line.map((san, i) => {
            const m = moveNumber(cur.ply - 1 + i, blackFirst)
            return (
              <button key={i} aria-pressed={i + 1 === at} onClick={() => onLine(i + 1)}>
                {(m.white || i === 0) && <i>{m.n}{m.white ? '.' : '...'}</i>}{san}
              </button>
            )
          })}</p>
        )}
        <p className="facts">
          {evalText(cur.eval, cur.win)}
          {cur.loss >= 1 && <span>gave away {cur.loss.toFixed(0)}% of the win</span>}
          {cur.spentMs !== null && <span>took {spent(cur.spentMs)}</span>}
        </p>
        {!(wrong && cur.line.length > 0) && cur.choices.length > 1 && (
          <p className="facts">
            <span>Engine's top moves:</span>
            {cur.choices.map((c) => <span key={c.uci}><b>{c.san}</b> {evalText(c, null)}</span>)}
          </p>
        )}
        {cur.line.length > 0 && cur.bestUci !== cur.uci && cur.label !== 'best' && (
          <div className="row">
            {at === null
              ? <button className="quiet" onClick={() => onLine(1)}>Show the best line</button>
              : <button className="quiet" onClick={onBack}>Back to the game</button>}
            {wrong && cur.reply.length > 0 && <button className="quiet" onClick={onReply}>What it allows</button>}
            {wrong && <button className="quiet" onClick={onRetry}>Try again</button>}
          </div>
        )}
      </div>
    </div>
  )
}

function Report({ g, goTo, blackFirst, onReview, asked, onStudy }: { g: Detail; onStudy: () => void; goTo: (p: number) => void; blackFirst: boolean; onReview: () => void; asked: boolean }) {
  const left: Color = g.myColor ?? 'white'
  const right: Color = left === 'white' ? 'black' : 'white'
  const acc = (c: Color) => (c === 'white' ? g.whiteAccuracy : g.blackAccuracy)
  const site = (c: Color) => g.siteAccuracy[c === 'white' ? 0 : 1]
  const mean = useQuery({
    queryKey: ['insights', '', '', ''], queryFn: () => api<Insights>('/api/insights'), enabled: g.whiteAccuracy !== null && !!g.myColor,
  }).data?.accuracy
  const mine = g.myColor ? acc(g.myColor) : null
  const turn = g.turningPly ? g.plies[g.turningPly - 1] : null
  const num = turn && moveNumber(turn.ply - 1, blackFirst)
  if (g.whiteAccuracy === null && g.blackAccuracy === null) {
    return <><p className="opening">{g.opening ? <><small>{g.eco}</small> {g.opening}</> : 'The report comes with the review.'}</p>
      {g.lines && <StudyCard g={g} t={g.lines} goTo={goTo} onStudy={onStudy} />}</>
  }
  const who = (c: Color) => (c === g.myColor ? 'You' : g[c])
  return (
    <div className="report">
      <div className="versus">
        {[left, right].map((c) => (
          <div key={c}><small>{who(c)}</small><strong>{acc(c)?.toFixed(1) ?? '-'}</strong><small>accuracy</small></div>
        ))}
      </div>
      {typeof mean === 'number' && mine !== null && (
        <p className="against">{Math.abs(mine - mean) < 1 ? 'Right on your mean accuracy' : `${Math.abs(mine - mean).toFixed(0)} ${mine > mean ? 'above' : 'below'} your mean accuracy`} of {mean.toFixed(0)}</p>
      )}
      {g.opening && <p className="opening"><small>{g.eco}</small> {g.opening}</p>}
      {g.notes && g.notes.story.length > 0 && (
        <section className="story"><h3>What happened</h3><p>{g.notes.story.join(' ')}</p></section>
      )}
      {g.lines && <StudyCard g={g} t={g.lines} goTo={goTo} onStudy={onStudy} />}
      {turn && num && (
        <button className="turn-card" onClick={() => goTo(turn.ply)}>
          <Badge label={turn.label!} size={26} />
          <span><small>The move that decided it</small><b>{num.n}{num.white ? '.' : '...'} {turn.san}</b> by {turn.color === g.myColor ? 'you' : g[turn.color]}. {turn.comment}</span>
        </button>
      )}
      {g.notes && g.notes.moments.length > 1 && (
        <section>
          <h3>The biggest swings</h3>
          <ul className="moments">
            {g.notes.moments.map((m) => {
              const p = g.plies[m - 1], at = moveNumber(m - 1, blackFirst)
              return (
                <li key={m}><button onClick={() => goTo(m)}>
                  <Badge label={p.label!} size={20} />
                  <b>{at.n}{at.white ? '.' : '...'} {p.san}</b>
                  <small>{who(p.color)}</small>
                  <span>-{p.loss.toFixed(0)}%</span>
                </button></li>
              )
            })}
          </ul>
        </section>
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
      {g.notes && <Figures left={g.notes[left]} right={g.notes[right]} names={[who(left), who(right)]} goTo={goTo} />}
      <p className="fine">
        Accuracy by the Lichess formula{g.engine && `, from ${g.engine}`}.
        {site(left) !== null && ` ${sourceName[g.source]} itself says ${site(left)?.toFixed(0)} for ${g.myColor ? 'you' : g[left]} and ${site(right)?.toFixed(0) ?? '-'} for ${g[right]}.`}
        {' '}<button className="link" onClick={onReview} disabled={asked}>Review it again</button>
      </p>
    </div>
  )
}

/** Where the game left his studies, in one sentence. */
function leftText(g: Detail, t: Trace): string {
  const at = t.ply - 1
  const played = t.played ? numbered(t.played, at) : ''
  if (t.by === 'you') {
    const study = numbered(t.study[0].san, at)
    if (t.weak) return `Your study marks ${played} as a mistake, and plays ${study}.`
    return at < 2 ? `You played ${played}. Your study plays ${study}.` : `You left your lines with ${played}. Your study plays ${study}.`
  }
  if (t.by === 'opponent') return `${g[g.myColor === 'white' ? 'black' : 'white']} left your lines with ${played}. Your studies have no answer to it yet.`
  if (t.by === 'end') return `Your study stops before ${played}, so you were on your own from there.`
  return 'The whole game is in your study.'
}

function StudyCard({ g, t, goTo, onStudy }: { g: Detail; t: Trace; goTo: (p: number) => void; onStudy: () => void }) {
  return (
    <section className="study-card">
      <h3>Your lines</h3>
      <p>{leftText(g, t)}</p>
      {t.study[0]?.note && <p className="note">{t.study[0].note}</p>}
      {t.older && <p className="fine">You played this game before you wrote the study.</p>}
      <div className="row">
        {t.ply > 0 && <button className="quiet" onClick={() => goTo(t.ply)}>Go to the move</button>}
        {t.study.length > 0 && <button className="quiet" onClick={onStudy}>Show my line</button>}
        {(t.by === 'opponent' || t.by === 'end') && <Link className="quiet button" to={`/repertoire?side=${g.myColor}`}>See what to add</Link>}
      </div>
    </section>
  )
}

/** More figures of both sides, with the same columns as the labels. */
function Figures({ left, right, names, goTo }: { left: SideNotes; right: SideNotes; names: string[]; goTo: (p: number) => void }) {
  const rows: [string, (s: SideNotes) => string | null, ((s: SideNotes) => number)?][] = [
    ['Moves close to the best', (s) => `${s.accurate.toFixed(0)}%`],
    ['Average loss, centipawns', (s) => s.acpl?.toFixed(0) ?? null],
    ['Mistakes punished', (s) => (s.gifts.tries ? `${s.gifts.hits} of ${s.gifts.tries}` : null)],
    ['Part of the game ahead', (s) => `${s.ahead.toFixed(0)}%`],
    ['Best chance to win', (s) => (s.peakPly ? `${s.peak.toFixed(0)}%` : null), (s) => s.peakPly],
    ['Average time for a move', (s) => (s.avgMs === null ? null : spent(s.avgMs))],
    ['Longest think', (s) => (s.longestMs === null ? null : spent(s.longestMs)), (s) => s.longestPly],
  ]
  return (
    <table className="counts figures">
      <caption>More figures</caption>
      <thead><tr><th>{names[0]}</th><th className="sr">Figure</th><th>{names[1]}</th></tr></thead>
      <tbody>
        {rows.filter(([, f]) => f(left) ?? f(right)).map(([name, f, to]) => {
          const cell = (s: SideNotes) => (to && to(s) && f(s) ? <button className="link" onClick={() => goTo(to(s))}>{f(s)}</button> : f(s) ?? '-')
          return <tr key={name}><td>{cell(left)}</td><td className="label">{name}</td><td>{cell(right)}</td></tr>
        })}
      </tbody>
    </table>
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
