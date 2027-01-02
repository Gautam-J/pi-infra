import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, type Color, type Gap, type Repertoire, type Study, type StudySide } from '../api'
import { Board } from '../components/Board'
import { Share } from '../components/Share'
import { dateText, evalText, lineText, numbered } from '../lib'
import { linePGN } from '../pgn'

const key = ['repertoire']

export function RepertoireScreen() {
  const [params, setParams] = useSearchParams()
  const client = useQueryClient()
  const q = useQuery({ queryKey: key, queryFn: () => api<Repertoire>('/api/repertoire') })
  const sync = useMutation({
    mutationFn: () => api<Repertoire>('/api/repertoire/sync', {}),
    onSuccess: (r) => {
      client.setQueryData(key, r)
      // The ideas of the engine for new gaps come a little later.
      setTimeout(() => client.invalidateQueries({ queryKey: key }), 15000)
    },
  })
  const r = q.data
  if (q.error) return <div className="page"><p className="empty">{q.error.message}</p></div>
  if (!r) return <div className="page"><header className="top"><h1>Repertoire</h1></header></div>
  const side: Color = params.get('side') === 'black' ? 'black' : params.get('side') === 'white' || r.sides.white.cards ? 'white' : r.sides.black.cards ? 'black' : 'white'
  const s = r.sides[side]
  const cards = r.sides.white.cards + r.sides.black.cards
  const due = r.sides.white.due + r.sides.black.due, fresh = r.sides.white.new + r.sides.black.new
  return (
    <div className="page">
      <header className="top"><h1>Repertoire</h1></header>
      {cards > 0 ? (
        <section className="hero">
          <div>
            <h2>{due + fresh ? `${due + fresh} moves to play from memory` : 'You know all of it for now'}</h2>
            <p>{[due && `${due} to repeat`, fresh && `${fresh} new`].filter(Boolean).join(', ') || `All ${cards} moves come back when they are due`}.
              {r.triedToday > 0 && ` Today you knew ${r.solvedToday} of ${r.triedToday}.`}</p>
          </div>
          <Link className="primary button" to="/drill">Drill</Link>
        </section>
      ) : <p className="lead">Write your lines as a public study on Lichess, and they show up here.</p>}

      <div className="chips first sides">
        {(['white', 'black'] as const).map((c) => (
          <button key={c} aria-pressed={c === side} onClick={() => setParams({ side: c }, { replace: true })}>As {c}</button>
        ))}
      </div>
      {s.cards > 0 ? <Side key={side} s={s} r={r} /> : <p className="empty">No study for {side} yet.</p>}

      <section>
        <h2>Your studies</h2>
        <p className="lead">You write them on Lichess, and the app reads them. They need to be public.</p>
        {!r.studies.length && <p>Lichess shows no public study of yours.</p>}
        <ul className="studies">{r.studies.map((x) => <StudyRow key={x.id} x={x} />)}</ul>
        <div className="row">
          <button className="quiet" onClick={() => sync.mutate()} disabled={sync.isPending}>{sync.isPending ? 'Asking Lichess' : 'Check Lichess now'}</button>
          <small>{sync.isSuccess && !sync.isPending ? 'Up to date.' : r.sync.lastOkAt ? `Last checked ${new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(r.sync.lastOkAt))}.` : 'Not checked yet.'}</small>
        </div>
        {(sync.error || r.sync.lastError) && <p className="warn">{sync.error?.message ?? 'The last check failed. Your lines stay as they were.'}</p>}
      </section>
    </div>
  )
}

function Side({ s, r }: { s: StudySide; r: Repertoire }) {
  const [all, setAll] = useState(false)
  const [open, setOpen] = useState<string | null>(s.gaps[0]?.fen ?? null)
  const most = s.gaps[0]?.share ?? 1
  const last = s.coverage.findLastIndex((c) => c >= 0.5)
  return (
    <>
      <section>
        <h2>What to add next</h2>
        <p className="lead">Replies that your studies have no answer to, the most common first. The number is out of 100 games as {s.side}.</p>
        {!s.gaps.length && <p>Your studies answer everything common.</p>}
        <ol className="focus gaps">
          {s.gaps.slice(0, all ? undefined : 6).map((g) => (
            <li key={g.fen}>
              <button className="focus-head" aria-expanded={open === g.fen} onClick={() => setOpen(open === g.fen ? null : g.fen)}>
                <span className="gap-move"><b>{numbered(g.reply, g.line.length - 1)}</b> {g.opening && <span>{g.opening.split(':').at(-1)!.trim()}</span>}</span>
                <b>{g.share.toFixed(0)}</b>
                <span className="gap-line">{g.line.length > 1 ? `after ${lineText(g.line.slice(0, -1))}` : 'on the first move'}</span>
                <span className="meter"><i style={{ width: `${(100 * g.share) / most}%` }} /></span>
              </button>
              {open === g.fen && <GapBody g={g} side={s.side} r={r} />}
            </li>
          ))}
        </ol>
        {s.gaps.length > 6 && <button className="link" onClick={() => setAll(!all)}>{all ? 'Show less' : `Show ${s.gaps.length - 6} more`}</button>}
      </section>
      <section>
        <h2>How far your lines carry you</h2>
        <p className="lead">In how many of 100 games your studies still have your next move.</p>
        <ul className="carry">
          {s.coverage.slice(0, Math.min(s.coverage.length, last + 2)).map((c, i) => (
            <li key={i}><span>Move {i + 1}</span><span className="meter"><i style={{ width: `${c}%` }} /></span><b>{c < 1 && c > 0 ? '<1' : c.toFixed(0)}</b></li>
          ))}
        </ul>
      </section>
    </>
  )
}

function GapBody({ g, side, r }: { g: Gap; side: Color; r: Repertoire }) {
  const best = g.ideas[0]
  const at = g.line.length
  return (
    <div className="focus-body gap-body">
      <Board small fen={g.fen} orientation={side} lastMove={g.last} arrows={best ? [{ uci: best.uci, brush: 'best' }] : []} />
      <div>
        {g.common !== null && <p>{g.common < 1 ? 'Fewer than 1' : g.common.toFixed(0)} in 100 players near your rating choose it here.</p>}
        <p>{g.met ? `You met it ${g.met === 1 ? 'once' : `${g.met} times`} and took ${g.points}% of the points.` : 'You have not met it yet.'}</p>
        {g.written && <p>Your study has this move, but no answer to it.</p>}
        {best && (
          <p>The engine likes <b>{numbered(best.san, at)}</b> ({evalText({ cp: best.cp, mate: best.mate }, null)})
            {g.ideas.length > 1 && <>, and nearly as much {g.ideas.slice(1).map((i) => i.san).join(' or ')}</>}.</p>
        )}
        {best && best.line.length > 1 && <p className="fine">{lineText(best.line, at)}</p>}
        <div className="row">
          <a className="quiet button" href={g.url} target="_blank" rel="noreferrer">Add it on Lichess</a>
          <Share text get={() => ({ fen: g.fen, pgn: linePGN({ Event: g.opening ?? 'Repertoire' }, g.line.map((move) => ({ move }))), name: `${g.opening ?? 'repertoire'} ${g.reply}` })} />
          {g.gameId && <Link className="link" to={`/games/${g.gameId}?ply=${at}`}>My last game with it</Link>}
        </div>
      </div>
      <p className="fine">Counted in {r.sample.games.toLocaleString()} Lichess games with a mean rating of {r.sample.low} to {r.sample.high}, together with yours.</p>
    </div>
  )
}

function StudyRow({ x }: { x: Study }) {
  const client = useQueryClient()
  const choose = useMutation({
    mutationFn: (choice: string) => api<Repertoire>(`/api/repertoire/studies/${x.id}`, { choice }),
    onSuccess: (r) => client.setQueryData(key, r),
  })
  const auto = [...new Set(x.chapters.map((c) => c.side).filter(Boolean))].join(' and ')
  return (
    <li>
      <div className="study-head">
        <a href={x.url} target="_blank" rel="noreferrer"><b>{x.name}</b></a>
        <select aria-label={`Color of ${x.name}`} value={x.choice} disabled={choose.isPending} onChange={(e) => choose.mutate(e.target.value)}>
          <option value="">{x.choice || !auto ? 'By its name' : `For ${auto}`}</option>
          <option value="white">Always white</option><option value="black">Always black</option><option value="off">Do not use</option>
        </select>
      </div>
      <small>{x.chapters.map((c) => c.name).join(', ')}. Changed {dateText(x.updatedAt)}.</small>
      {x.choice !== 'off' && x.chapters.filter((c) => c.why).map((c) => <small key={c.url + c.name} className="left-out">Left out: {c.name}, because {c.why}.</small>)}
      {choose.error && <p className="warn">{choose.error.message}</p>}
    </li>
  )
}
