import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Chess } from 'chess.js'
import { createElement, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { api, ApiError, type Analysis, type Color, type Mark } from '../api'
import { Back } from '../components/Back'
import { Board } from '../components/Board'
import { EnginePanel } from '../components/EnginePanel'
import { Material } from '../components/Material'
import { EditDetails } from '../components/GameDetails'
import { MoveTree } from '../components/MoveTree'
import { Share } from '../components/Share'
import { SoundSwitch } from '../components/SoundSwitch'
import { dropDraft, readDraft, writeDraft, type Draft } from '../drafts'
import { useEngine } from '../engine'
import { glyphs } from '../labels'
import { evalText } from '../lib'
import { writePGN } from '../pgn'
import { play, playMove } from '../sound'
import { nameFrom, shownTag, tagOf, withTags, type Header } from '../tags'
import { along, at, edit, emptyDoc, ending, playAt, remove, toEnd, toMain, valid, winOf, type Doc, type Node, type Path } from '../tree'

/** Opens a saved analysis, or with the id 'new' the one that is not saved yet. */
export function AnalysisScreen() {
  const { id = 'new' } = useParams()
  return <Opened key={id} id={id} />
}

function Opened({ id }: { id: string }) {
  const isNew = id === 'new'
  const q = useQuery({
    queryKey: ['analysis', id], queryFn: () => api<Analysis>(`/api/analyses/${id}`), enabled: !isNew,
    // What he is working on never changes under his hands.
    staleTime: Infinity, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false,
  })
  const [draft] = useState(() => readDraft(id))
  if (isNew) return <Workbench id={id} first={draft ?? { name: '', doc: emptyDoc(), version: 0 }} changed={!!draft} />
  if (q.error) return <div className="page"><Back to="/analysis" /><p className="empty">{q.error.message}</p></div>
  if (!q.data) return <div className="page"><Back to="/analysis" /></div>
  return <Workbench id={id} first={draft ?? q.data} changed={!!draft} saved={q.data} />
}

const engineKey = 'chess-engine'
const pens: Mark['color'][] = ['green', 'red', 'yellow', 'blue']

function Workbench({ id, first, changed, saved }: { id: string; first: Draft; changed: boolean; saved?: Analysis }) {
  const go = useNavigate()
  const client = useQueryClient()
  const [doc, setDoc] = useState<Doc>(first.doc)
  const [path, setPath] = useState<Path>(() => valid(first.doc, first.doc.at))
  const [name, setName] = useState(first.name)
  const [version, setVersion] = useState(first.version)
  const [dirty, setDirty] = useState(changed)
  const [past, setPast] = useState<{ doc: Doc; path: Path; what: string } | null>(null)
  const [promote, setPromote] = useState<string | null>(null)
  const [round, setRound] = useState(0)
  const [pen, setPen] = useState<Mark['color'] | null>(null)
  const [on, setOn] = useState(() => { try { return localStorage.getItem(engineKey) !== 'off' } catch { return true } })
  const [details, setDetails] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const edits = useRef(0)

  const here = at(doc, path)
  const node = path.length ? here as Node : null
  const chess = useMemo(() => new Chess(here.fen), [here.fen])
  const over = ending(chess)
  const want = useMemo(() => (over ? 0 : Math.min(3, chess.moves().length)), [chess, over])
  const { found, deeper } = useEngine(here.fen, want, on)
  const orientation: Color = doc.flipped ? 'black' : 'white'

  /** Every change of the content goes through here. */
  const change = (next: Doc, to: Path = path, what?: string) => {
    setPast(what ? { doc, path, what } : null)
    setDoc(next)
    setPath(to)
    setDirty(true)
    edits.current++
  }
  const patch = (p: Partial<Node>) => change(edit(doc, path, (n) => ({ ...n, ...p })))

  const openDetails = useCallback(() => setDetails(true), [])
  const setHeaders = (changes: Partial<Record<Header, string>>) => {
    setDetails(false)
    if (!Object.keys(changes).length) return
    const tags = withTags(doc.tags, changes)
    change({ ...doc, tags }, path, 'the new details')
    // A name that the app made follows the players. One of his own stays.
    if (!name.trim() || name === nameFrom(doc.tags)) setName(nameFrom(tags))
  }

  // A phone can close the page at any time, so each change is kept at once.
  useEffect(() => { if (dirty) writeDraft(id, { name, doc: { ...doc, at: path }, version }) }, [dirty, id, name, doc, path, version])

  const walk = useCallback((to: Path) => {
    setPromote(null)
    const line = along(doc, to)
    if (to.length > path.length && line.length) playMove(line.at(-1)!.san)
    else if (to.length !== path.length || to.join() !== path.join()) play('move')
    setPath(to)
  }, [doc, path])

  const step = useCallback((d: number) => {
    if (d < 0) { if (path.length) walk(path.slice(0, -1)) }
    else if (here.next.length) walk([...path, 0])
  }, [path, here, walk])

  const move = (uci: string) => {
    const piece = chess.get(uci.slice(0, 2) as never)
    if (piece?.type === 'p' && /[18]$/.test(uci)) { setPromote(uci); return }
    addMoves([uci])
  }
  const addMoves = (ucis: string[]) => {
    let d = doc, p = path, san = '', isNew = false
    for (const u of ucis) {
      const r = playAt(d, p, u)
      if (!r) break
      ;({ doc: d, path: p, san } = r)
      isNew ||= r.isNew
    }
    if (!san) { setRound(round + 1); return }
    playMove(san)
    setPromote(null)
    if (isNew) change(d, p)
    else setPath(p)
  }
  const flip = useCallback(() => setDoc((d) => ({ ...d, flipped: !d.flipped })), [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).closest('input, textarea, select, dialog') || e.metaKey || e.ctrlKey || e.altKey) return
      const act = { ArrowLeft: () => step(-1), ArrowRight: () => step(1), Home: () => walk([]), End: () => walk(toEnd(doc, path)), f: flip, Escape: () => { setPromote(null); setPen(null); setRound((r) => r + 1) } }[e.key]
      if (act) { e.preventDefault(); act() }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [step, walk, doc, path, flip])

  const save = async (as = version) => {
    const title = name.trim() || `Analysis of ${new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', year: 'numeric' }).format(new Date())}`
    const body = { name: title, doc: { ...doc, at: path }, version: as }
    const before = edits.current
    setSaving(true)
    setError(null)
    try {
      if (id === 'new') {
        const r = await api<{ id: number; version: number }>('/api/analyses', body)
        dropDraft('new')
        client.setQueryData(['analysis', String(r.id)], { ...body, id: r.id, version: r.version, updatedAt: new Date().toISOString() })
        // What he changed while it was on its way is still to save.
        if (edits.current !== before) writeDraft(String(r.id), { ...body, version: r.version })
        client.invalidateQueries({ queryKey: ['analyses'] })
        go(`/analysis/${r.id}`, { replace: true })
        return
      }
      const r = await api<{ version: number }>(`/api/analyses/${id}`, body, 'PUT')
      setVersion(r.version)
      setName(title)
      if (edits.current === before) { setDirty(false); dropDraft(id) }
      client.invalidateQueries({ queryKey: ['analyses'] })
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError('It was not saved. Try again.'))
    }
    setSaving(false)
  }
  /** Goes back to the saved version. */
  const discard = async () => {
    dropDraft(id)
    if (id === 'new') { go('/analysis', { replace: true }); return }
    const x = await api<Analysis>(`/api/analyses/${id}`).catch(() => saved!)
    setDoc(x.doc); setPath(valid(x.doc, x.doc.at)); setName(x.name); setVersion(x.version)
    setDirty(false); setError(null)
    setPast({ doc, path, what: 'that' })
  }

  const top = found?.lines[0]
  const mated = chess.isCheckmate()
  const win = mated ? (chess.turn() === 'w' ? 0 : 100) : over ? 50 : top ? winOf(top) : null
  const score = over ? '' : top ? evalText(top, null) : ''
  const names = tagOf(doc.tags, 'White') || tagOf(doc.tags, 'Black')
  const about = (['Event', 'Date', 'Result'] as const).map((k) => shownTag(doc.tags, k)).filter(Boolean).join(', ')
  const other: Color = orientation === 'white' ? 'black' : 'white'
  const person = (c: Color) => names && (
    <div className="player">
      <i className={`side ${c}`} /><b>{tagOf(doc.tags, c === 'white' ? 'White' : 'Black') || (c === 'white' ? 'White' : 'Black')}</b>
      <small>{tagOf(doc.tags, c === 'white' ? 'WhiteElo' : 'BlackElo')}</small>
      <Material fen={here.fen} color={c} />
    </div>
  )
  const inVariation = path.some((i) => i > 0)

  return (
    <div className={names ? 'review analysis named' : 'review analysis'}>
      <div className="bar">
        <Back to="/analysis" />
        <div className="titles">
          <input className="name" value={name} onChange={(e) => { setName(e.target.value); setDirty(true); edits.current++ }} placeholder="Name this analysis" aria-label="Name"
            maxLength={200} autoComplete="off" />
          <button className="about" aria-label="Game details" onClick={openDetails}>{about || (names ? 'Game details' : 'Add game details')}</button>
        </div>
        <Share get={() => ({ fen: here.fen, pgn: writePGN(doc), name: name || nameFrom(doc.tags) || 'analysis' })} />
        <SoundSwitch />
        <button className={dirty || id === 'new' ? 'primary save' : 'quiet save'} disabled={saving || (!dirty && id !== 'new')} onClick={() => save()}>
          {saving ? 'Saving' : dirty || id === 'new' ? 'Save' : 'Saved'}
        </button>
      </div>
      {error && (
        <div className="save-error" role="alert">
          <p>{error.message}</p>
          {error.status === 409 && <><button className="quiet" onClick={() => save(0)}>Keep this one</button><button className="quiet" onClick={discard}>Open the other one</button></>}
        </div>
      )}

      {details && <EditDetails tags={doc.tags} onDone={setHeaders} onClose={() => setDetails(false)} />}

      <div className="stage">
        {person(other)}
        <div className="board-row">
          <div className={`evalbar ${orientation}${win === null ? ' idle' : ''}`} role="img" aria-label={score ? `Score ${score}` : 'No score yet'}>
            <i style={{ height: `${win ?? 50}%` }} />
            {score && <span className={win! >= 50 === (orientation === 'white') ? 'low' : 'high'}>{score}</span>}
          </div>
          <div className="board-box">
            <Board fen={here.fen} orientation={orientation} lastMove={node?.uci} badge={glyphs.find((g) => g.glyph === node?.glyph)?.badge}
              arrows={top?.pv[0] && !pen ? [{ uci: top.pv[0], brush: 'best' }] : []} marks={here.marks} onMarks={(marks) => patch({ marks: marks.length ? marks : undefined })}
              draw={pen} onMove={move} round={round} />
            {promote && (
              <div className="promote" role="dialog" aria-label="Promote to" onClick={() => { setPromote(null); setRound(round + 1) }}>
                <div className="cg-wrap">{(['queen', 'knight', 'rook', 'bishop'] as const).map((r) => (
                  <button key={r} aria-label={r} onClick={(e) => { e.stopPropagation(); addMoves([promote + (r === 'knight' ? 'n' : r[0])]) }}>
                    {createElement('piece', { class: `${chess.turn() === 'w' ? 'white' : 'black'} ${r}` })}
                  </button>
                ))}</div>
              </div>
            )}
          </div>
        </div>
        {person(orientation)}
      </div>

      <div className="panel">
        <div className="controls">
          <button aria-label="First position" onClick={() => walk([])} disabled={!path.length}>«</button>
          <button aria-label="Move back" onClick={() => step(-1)} disabled={!path.length}>‹</button>
          <button aria-label="Move forward" className="next" onClick={() => step(1)} disabled={!here.next.length}>›</button>
          <button aria-label="Last position" onClick={() => walk(toEnd(doc, path))} disabled={!here.next.length}>»</button>
          <button aria-label="Turn the board" onClick={flip}>⇅</button>
        </div>

        <EnginePanel fen={here.fen} on={on} want={want} found={found} over={over} onDeeper={deeper} onLine={addMoves}
          onSwitch={() => { try { localStorage.setItem(engineKey, on ? 'off' : 'on') } catch { /* it lasts until the page closes */ } setOn(!on) }} />

        <section className={pen ? 'write drawing' : 'write'} aria-label="Your notes">
          <div className="marks-row">
            {glyphs.map((g) => (
              <button key={g.glyph} disabled={!node} aria-pressed={node?.glyph === g.glyph} aria-label={g.name} title={g.name}
                style={{ '--mark': g.color } as never} onClick={() => patch({ glyph: node?.glyph === g.glyph ? undefined : g.glyph })}>{g.glyph}</button>
            ))}
            <button className="pen" aria-pressed={!!pen} aria-label="Draw arrows and circles" title="Draw arrows and circles" onClick={() => setPen(pen ? null : 'green')}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 19L18 6M10 6h8v8" /></svg>
            </button>
          </div>
          {pen && (
            <div className="pens">
              {pens.map((c) => <button key={c} className={c} aria-pressed={pen === c} aria-label={c} onClick={() => setPen(c)} />)}
              <small>Drag for an arrow, tap for a circle.</small>
            </div>
          )}
          <textarea value={here.note ?? ''} onChange={(e) => patch({ note: e.target.value || undefined })} rows={2}
            aria-label="Comment" placeholder={node ? `Write a comment on ${node.san}` : 'Write a comment on the start'} />
          <div className="tools">
            {inVariation && <button className="link" onClick={() => { const r = toMain(doc, path); change(r.doc, r.path, 'the new main line') }}>Make it the main line</button>}
            {node && <button className="link" onClick={() => { const r = remove(doc, path); change(r.doc, r.path, `the delete of ${node.san}`) }}>Delete from {node.san}</button>}
            {past && <button className="link" onClick={() => { setDoc(past.doc); setPath(past.path); setPast(null); setDirty(true); edits.current++ }}>Undo {past.what}</button>}
            <button className="link" onClick={() => go(`/analysis/setup?fen=${encodeURIComponent(here.fen)}`)}>Set up from here</button>
            {dirty && id !== 'new' && !past && <button className="link" onClick={discard}>Undo all since the last save</button>}
          </div>
        </section>

        <MoveTree doc={doc} path={path} onPick={walk} onDetails={openDetails} />
      </div>
    </div>
  )
}
