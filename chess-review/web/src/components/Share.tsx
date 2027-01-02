import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'

/** What a board has to share: the position on it now, and the game or line around it. */
export interface Shared {
  fen: string
  /** The PGN, or how to get it. Without one, why says the reason. */
  pgn?: string | (() => Promise<string>)
  why?: string
  /** For the name of the file. */
  name: string
}

const Icon = () => <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 15V4M8 7.500L12 3.500l4 4M7 11H5v9h14v-9h-2" /></svg>

/** The same button at every board. get tells what the board shows at that moment. */
export function Share({ get, text, className }: { get: () => Shared; text?: boolean; className?: string }) {
  const [shared, setShared] = useState<Shared | null>(null)
  return (
    <>
      <button className={className ?? (text ? 'quiet' : 'icon-button')} aria-label="Share" title="Share the FEN or PGN" onClick={() => setShared(get())}>{text ? 'Share' : <Icon />}</button>
      {shared && createPortal(<Sheet s={shared} onClose={() => setShared(null)} />, document.body)}
    </>
  )
}

const fileName = (name: string) =>
  `${name.normalize('NFD').replace(/\p{M}/gu, '').replace(/[^\p{L}\p{N}]+/gu, '-').replace(/^-+|-+$/g, '').slice(0, 80).toLowerCase() || 'chess'}.pgn`

/** The file, if this is a phone or a tablet that can hand it on to another app. */
function toSend(pgn: string, name: string): File | null {
  if (!navigator.canShare || !matchMedia('(pointer: coarse)').matches) return null
  // Some browsers do not hand on a type that they do not know.
  return ['application/x-chess-pgn', 'text/plain'].map((type) => new File([pgn], fileName(name), { type }))
    .find((f) => navigator.canShare({ files: [f] })) ?? null
}

function Sheet({ s, onClose }: { s: Shared; onClose: () => void }) {
  const box = useRef<HTMLDialogElement>(null)
  const [pgn, setPgn] = useState(typeof s.pgn === 'string' ? s.pgn : null)
  const [error, setError] = useState('')
  useEffect(() => { box.current?.showModal() }, [])
  useEffect(() => {
    let here = true
    if (typeof s.pgn === 'function') s.pgn().then((t) => { if (here) setPgn(t) }, (e: Error) => { if (here) setError(e.message) })
    return () => { here = false }
  }, [s])
  const file = pgn ? toSend(pgn, s.name) : null
  const save = () => {
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([pgn!], { type: 'application/x-chess-pgn' }))
    a.download = fileName(s.name)
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 60000)
  }
  // He may close the sheet of the phone again: that is no error.
  const send = () => navigator.share({ files: [file!] }).catch((e: Error) => { if (e.name !== 'AbortError') setError('The file did not go out. Copy the PGN instead.') })
  return (
    <dialog ref={box} className="share" aria-label="Share" onClose={onClose} onClick={(e) => { e.stopPropagation(); if (e.target === box.current) onClose() }}>
      <div>
        <h2>Share</h2>
        <Copied what="FEN" text={s.fen} rows={3} />
        {s.pgn === undefined ? <p className="fine">{s.why}</p>
          : error && !pgn ? <p className="warn" role="alert">{error}</p>
          : pgn === null ? <p className="fine">Getting the PGN.</p>
          : <Copied what="PGN" text={pgn} rows={7} />}
        {error && pgn && <p className="warn" role="alert">{error}</p>}
        <div className="row">
          {pgn && (file ? <button className="primary" onClick={send}>Send the file</button> : <button className="primary" onClick={save}>Save the file</button>)}
          <button className="quiet" onClick={onClose}>Close</button>
        </div>
      </div>
    </dialog>
  )
}

/** A text with its copy button. */
function Copied({ what, text, rows }: { what: string; text: string; rows: number }) {
  const field = useRef<HTMLTextAreaElement>(null)
  const [state, setState] = useState<'' | 'done' | 'failed'>('')
  useEffect(() => {
    if (state !== 'done') return
    const t = setTimeout(() => setState(''), 2500)
    return () => clearTimeout(t)
  }, [state])
  const byHand = () => {
    field.current!.select()
    let ok = false
    try { ok = document.execCommand('copy') } catch { /* then he does it */ }
    setState(ok ? 'done' : 'failed')
  }
  const copy = () => {
    // Safari copies only right at the tap, so nothing may wait before this.
    if (navigator.clipboard) navigator.clipboard.writeText(text).then(() => setState('done'), byHand)
    else byHand()
  }
  return (
    <div className="copied">
      <div><b>{what}</b><button className="quiet" onClick={copy}>{state === 'done' ? 'Copied' : `Copy the ${what}`}</button></div>
      <textarea ref={field} readOnly rows={rows} value={text} aria-label={what} spellCheck={false} onFocus={(e) => e.currentTarget.select()} />
      <span className="sr" role="status">{state === 'done' ? `${what} copied` : ''}</span>
      {state === 'failed' && <p className="warn">The browser did not copy it. The text is marked now, so copy it yourself.</p>}
    </div>
  )
}
