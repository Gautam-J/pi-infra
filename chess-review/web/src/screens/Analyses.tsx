import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { api, type Analysis, type AnalysisRow } from '../api'
import { Board } from '../components/Board'
import { Marked } from '../components/Marked'
import { Others } from '../components/Others'
import { PickPicture } from '../components/Pictures'
import { Remove } from '../components/Remove'
import { Share } from '../components/Share'
import { give, usePicture } from '../picture/take'
import { dropDraft, readDraft, writeDraft } from '../drafts'
import { dateText } from '../lib'
import { writePGN } from '../pgn'
import { match, wordsOf } from '../search'
import { shownTag, type Header } from '../tags'
import { along, emptyDoc, startFen, type Doc } from '../tree'

interface Named { name: string; doc: Doc }

/** The analysis that waits to be saved, if there is anything in it. */
function unsaved() {
  const d = readDraft('new')
  return d && (d.name || d.doc.next.length || d.doc.note || d.doc.marks?.length || d.doc.fen !== startFen) ? d : null
}

/** Opens a new analysis. One that is not saved yet does not go away without a word. */
export function useOpenNew() {
  const go = useNavigate()
  const [waiting, setWaiting] = useState<Named | null>(null)
  const open = (x: Named) => { writeDraft('new', { ...x, version: 0 }); go('/analysis/new') }
  const ask = waiting && (
    <div className="ask" role="alert">
      <p>You have an analysis that is not saved. A new one takes its place.</p>
      <div className="row">
        <Link className="primary button" to="/analysis/new">Go on with that one</Link>
        <button className="quiet" onClick={() => open(waiting)}>Replace it</button>
      </div>
    </div>
  )
  return { ask, start: (x: Named) => (unsaved() ? setWaiting(x) : open(x)) }
}

export function Analyses() {
  const client = useQueryClient()
  const [text, setText] = useState('')
  const [several, setSeveral] = useState<Named[] | null>(null)
  const [find, setFind] = useState('')
  const { ask, start } = useOpenNew()
  const draft = unsaved()
  const q = useQuery({ queryKey: ['analyses'], queryFn: () => api<{ analyses: AnalysisRow[] }>('/api/analyses') })
  const read = useMutation({
    mutationFn: () => api<{ found: Named[] }>('/api/analyses/read', { text }),
    onSuccess: ({ found }) => { if (found.length === 1) start(found[0]); else setSeveral(found) },
  })
  const keep = useMutation({
    mutationFn: async () => {
      for (const x of [...several!]) {
        await api('/api/analyses', { ...x, name: x.name || 'Analysis' })
        // One that is saved leaves the list, so that a second try saves no double.
        setSeveral((l) => l!.slice(1))
      }
    },
    onSuccess: () => { setSeveral(null); setText('') },
    onSettled: () => client.invalidateQueries({ queryKey: ['analyses'] }),
  })
  const go = useNavigate()
  const fromPicture = (f: File) => { give(f); go('/analysis/picture') }
  usePicture(fromPicture)
  const [params, setParams] = useSearchParams()
  const reviewed = params.get('list') === 'reviewed'
  const pick = (on: boolean) => setParams(on ? { list: 'reviewed' } : {}, { replace: true })
  const review = useMutation({
    mutationFn: () => api<{ ids: number[]; mine: number }>('/api/games', { pgn: text }),
    onSuccess: async (r) => {
      client.invalidateQueries()
      if (r.ids.length === 1) {
        if (!r.mine) await setParams({ list: 'reviewed' }, { replace: true }) // for the way back
        go(`/games/${r.ids[0]}`)
      } else {
        setText('')
        if (r.mine < r.ids.length) pick(true)
      }
    },
  })
  const all = q.data?.analyses ?? []
  const words = wordsOf(find)
  const shown = all.flatMap((a) => { const because = match(a.name, a.tags ?? undefined, words); return because ? [{ a, because }] : [] })
  return (
    <div className="page">
      <header className="top"><h1>Analysis</h1></header>
      {draft && !ask && (
        <section className="hero">
          <div><h2>{draft.name || 'An analysis without a name'}</h2><p>You did not save it yet.</p></div>
          <Link className="primary button" to="/analysis/new">Go on</Link>
        </section>
      )}
      <form className="paste" onSubmit={(e) => { e.preventDefault(); setSeveral(null); review.reset(); read.mutate() }}>
        <textarea value={text} onChange={(e) => setText(e.target.value)} rows={4} spellCheck={false} autoCapitalize="off" autoCorrect="off"
          aria-label="PGN or FEN" placeholder="Paste a PGN or a FEN" />
        {(read.error ?? review.error) && <p className="warn" role="alert">{(read.error ?? review.error)!.message}</p>}
        <div className="row">
          <button className="primary" disabled={!text.trim() || read.isPending}>Analyze it</button>
          <button type="button" className="quiet" disabled={!text.trim() || review.isPending} onClick={() => { setSeveral(null); read.reset(); review.mutate() }}>Review the game</button>
          <label className="quiet button">Open a file
            <input type="file" accept=".pgn,.fen,text/plain,application/x-chess-pgn" hidden
              onChange={async (e) => { const f = e.target.files?.[0]; if (f) setText(await f.text()); e.target.value = '' }} />
          </label>
        </div>
        {review.data && review.data.ids.length > 1 && <p className="lead" role="status">{queued(review.data)}</p>}
      </form>
      {several && (
        <section className="several">
          <h2>{several.length} games</h2>
          {keep.error && <p className="warn" role="alert">{keep.error.message} The games that are still here are not saved.</p>}
          <button className="primary" disabled={keep.isPending} onClick={() => keep.mutate()}>{keep.isPending ? `Saving, ${several.length} left` : `Save all ${several.length}`}</button>
          <p className="lead">Or open one of them.</p>
          <ul>{several.slice(0, 100).map((x, i) => (
            <li key={i}><button className="link" disabled={keep.isPending} onClick={() => start(x)}>{x.name || `Game ${i + 1}`}</button> <small>{halfMoves(x.doc)}</small></li>
          ))}</ul>
        </section>
      )}
      <div className="row starts">
        <button className="quiet" onClick={() => start({ name: '', doc: emptyDoc(startFen) })}>Start position</button>
        <Link className="quiet button" to="/analysis/setup">Set up a position</Link>
        <PickPicture take={fromPicture}>Read a picture</PickPicture>
      </div>
      {ask}

      <section>
        <div className="switch" role="tablist">
          <button role="tab" aria-selected={!reviewed} onClick={() => pick(false)}>Saved</button>
          <button role="tab" aria-selected={reviewed} onClick={() => pick(true)}>Reviewed games</button>
        </div>
        {reviewed ? <Others /> : <>
        {q.error && <p className="warn">{q.error.message}</p>}
        {q.data && !all.length && <p className="lead">Nothing yet. Save an analysis, and it stands here.</p>}
        {all.length > 0 && <div className="filters"><input type="search" value={find} onChange={(e) => setFind(e.target.value)} placeholder="Title, player, event, year" aria-label="Search by title or details" /></div>}
        {all.length > 0 && !shown.length && <p className="lead">No title or details have “{find.trim()}”.</p>}
        <ul className="saved">{shown.map(({ a, because }) => <Row key={a.id} a={a} words={words} because={because} />)}</ul>
        </>}
      </section>
    </div>
  )
}

/** Where the games of a text with several went. */
export function queued({ ids, mine }: { ids: number[]; mine: number }): string {
  const n = ids.length, others = n - mine
  if (!mine) return `${n} games are in the list below. Each one gets its review.`
  if (!others) return `${n} games are in your Games tab, since you played in them.`
  return `${others} ${others === 1 ? 'game is' : 'games are'} in the Analysis tab, under Reviewed games. ${mine} ${mine === 1 ? 'is' : 'are'} in your Games tab, since you played ${mine === 1 ? 'it' : 'them'}.`
}

function halfMoves(d: Doc): string {
  let n = 0
  for (let list = d.next; list.length; list = list[0].next) n++
  return n ? `${Math.ceil(n / 2)} moves, ${along(d, [0])[0].san} first` : 'a position'
}

/** A saved analysis, with the headers because of which a search found it. */
function Row({ a, words, because }: { a: AnalysisRow; words: string[]; because: Header[] }) {
  const tags = a.tags ?? undefined, result = shownTag(tags, 'Result')
  const client = useQueryClient()
  return (
    <li>
      <Link to={`/analysis/${a.id}`}>
        <Board fen={a.fen} orientation={a.flipped ? 'black' : 'white'} small />
        <span><b><Marked text={a.name} words={words} /></b><small>{dateText(a.updatedAt)}{result && `, ${result}`}</small>
          {because.map((k) => <small key={k} className="because">{k}: <Marked text={shownTag(tags, k)} words={words} /></small>)}
          {readDraft(String(a.id)) && <small className="left-out">Changes not saved</small>}</span>
      </Link>
      <Share get={() => ({ fen: a.fen, pgn: async () => writePGN((await api<Analysis>(`/api/analyses/${a.id}`)).doc), name: a.name })} />
      <Remove path={`/api/analyses/${a.id}`} name={a.name} onDone={() => { dropDraft(String(a.id)); client.invalidateQueries({ queryKey: ['analyses'] }) }} />
    </li>
  )
}
