import type { Key } from '@lichess-org/chessground/types'
import { useEffect, useRef, useState } from 'react'
import { Back } from '../components/Back'
import { PickPicture, Shown } from '../components/Pictures'
import type { Found, Point, Quad } from '../picture/find'
import { placement, sure, turned, whiteBelow, type Read } from '../picture/read'
import { startReader, type Reader } from '../picture/reader'
import { grayOf, open, straight, taken, usePicture } from '../picture/take'
import { Editor } from './SetUp'

type Step =
  | { at: 'pick'; wrong?: string }
  | { at: 'look'; doing: string }
  | { at: 'choose'; found: Found[] }
  | { at: 'corners'; quad: Quad; why: string }
  | { at: 'read'; read: Read; view: HTMLCanvasElement }

/** Reads a position from a picture. He checks it before he analyses it. */
export function PictureScreen() {
  const [step, setStep] = useState<Step>({ at: 'pick' })
  const [picture, setPicture] = useState<HTMLCanvasElement | null>(null)
  const reader = useRef<Reader | null>(null)
  const quad = useRef<Quad | null>(null), turn = useRef(0)
  const first = useRef(true)
  /** A phone has little memory for pictures, and gives it back late by itself. */
  const held = useRef<HTMLCanvasElement | null>(null)
  const hold = (c: HTMLCanvasElement | null) => { if (held.current && held.current !== c) held.current.width = held.current.height = 0; held.current = c; setPicture(c) }
  useEffect(() => () => { turn.current++; reader.current?.stop(); reader.current = null; if (held.current) held.current.width = held.current.height = 0 }, [])

  /** Runs a part of the work. What an older picture brings in is left alone. */
  const run = async (doing: string, work: (r: Reader, current: () => boolean) => Promise<Step | null>) => {
    const mine = ++turn.current, current = () => mine === turn.current
    setStep({ at: 'look', doing })
    try {
      const next = await work((reader.current ??= startReader()), current)
      if (next && current()) setStep(next)
    } catch {
      reader.current?.stop()
      reader.current = null
      if (current()) setStep({ at: 'pick', wrong: 'The reader did not start. Check the connection and try again.' })
    }
  }
  const take = (file: File) => run('Opening the picture', async (r, current) => {
    let c: HTMLCanvasElement
    try { c = await open(file) } catch { hold(null); return { at: 'pick', wrong: 'This browser cannot open that picture. A screenshot, JPEG or PNG works.' } }
    if (!current()) return null
    hold(c)
    setStep({ at: 'look', doing: 'Looking for the board' })
    const found = await r.find(grayOf(c))
    if (!current()) return null
    if (found.length > 1) return { at: 'choose', found }
    if (!found.length) return { at: 'corners', quad: middle(c), why: 'No board found by itself.' }
    return show(r, c, found[0])
  })
  const show = async (r: Reader, c: HTMLCanvasElement, f: Found): Promise<Step> => {
    quad.current = f.quads[0]
    return result(c, await r.read(f.quads), f.quads[0])
  }
  const result = (c: HTMLCanvasElement, read: Read | null, at: Quad): Step => {
    if (!read) return { at: 'corners', quad: at, why: 'These corners do not make a board.' }
    quad.current = read.quad
    return { at: 'read', read, view: straight(c, read.quad) }
  }
  const choose = (f: Found) => run('Reading the pieces', (r) => show(r, picture!, f))
  const readAt = (q: Quad) => run('Reading the pieces', async (r) => result(picture!, await r.readAt(q), q))
  const byHand = (why: string) => { turn.current++; setStep({ at: 'corners', quad: quad.current ?? middle(picture!), why }) }
  usePicture(take)
  useEffect(() => { if (first.current) { first.current = false; const f = taken(); if (f) take(f) } }, [])

  if (step.at === 'read') {
    const below = whiteBelow(step.read.board), board = below ? step.read.board : turned(step.read.board)
    const key = (i: number) => (below ? 'abcdefgh'[i & 7] + (8 - (i >> 3)) : 'hgfedcba'[i & 7] + ((i >> 3) + 1)) as Key
    return (
      <Editor title="Position from a picture" fen={`${placement(board)} w KQkq - 0 1`} turned={!below} doubts={step.read.sure.flatMap((s, i) => (s < sure ? [key(i)] : []))}
        picture={{ view: step.view, contested: !!step.read.contested, corners: () => byHand(''), take }} />
    )
  }
  return (
    <div className="review analysis setup picture">
      <div className="bar"><Back to="/analysis" /><div className="bar-title"><b>Position from a picture</b></div></div>
      <div className="stage">
        {picture && <Overlay key={step.at === 'corners' ? 'hand' : 'plain'} picture={picture} found={step.at === 'choose' ? step.found : []} choose={choose}
          corners={step.at === 'corners' ? step.quad : null} moved={(q) => { quad.current = q }} />}
      </div>
      <div className="panel">
        <div role="status" aria-live="polite">
          {step.at === 'look' && <p>{step.doing}…</p>}
          {step.at === 'choose' && <p>{step.found.length} boards found. Tap yours.</p>}
          {step.at === 'corners' && <p>{step.why && <>{step.why}<br /></>}Drag the four dots to the corners of the 64 squares.</p>}
          {step.at === 'pick' && (step.wrong ? <p className="warn">{step.wrong}</p> : !picture && <p>Pick a screenshot, or a photo of a printed puzzle. The picture stays on this device.</p>)}
        </div>
        {step.at === 'corners' && <button className="primary" onClick={() => readAt(quad.current ?? step.quad)}>Read this board</button>}
        <div className="row">
          {step.at === 'choose' && <button className="quiet" onClick={() => byHand('')}>None of these</button>}
          <PickPicture take={take} primary={!picture}>{picture ? 'Another picture' : 'Pick a picture'}</PickPicture>
        </div>
      </div>
    </div>
  )
}

function middle(c: HTMLCanvasElement): Quad {
  const s = 0.35 * Math.min(c.width, c.height), x = c.width / 2, y = c.height / 2
  return [{ x: x - s, y: y - s }, { x: x + s, y: y - s }, { x: x + s, y: y + s }, { x: x - s, y: y + s }]
}

const corner = ['top left', 'top right', 'bottom right', 'bottom left']

/** The picture with the boards that were found in it, or with four corners to drag. */
function Overlay({ picture, found, choose, corners, moved }: { picture: HTMLCanvasElement; found: Found[]; choose: (f: Found) => void; corners: Quad | null; moved: (q: Quad) => void }) {
  const { width: w, height: h } = picture
  const [quad, setQuad] = useState(corners)
  const svg = useRef<SVGSVGElement>(null)
  const grab = useRef<{ i: number; dx: number; dy: number } | null>(null)
  const set = (i: number, p: Point) => {
    const q = quad!.map((o, k) => (k === i ? { x: Math.min(w, Math.max(0, p.x)), y: Math.min(h, Math.max(0, p.y)) } : o)) as Quad
    setQuad(q)
    moved(q)
  }
  const where = (e: React.PointerEvent): Point => { const r = svg.current!.getBoundingClientRect(); return { x: ((e.clientX - r.left) / r.width) * w, y: ((e.clientY - r.top) / r.height) * h } }
  const line = (q: Quad) => q.map((p) => `${p.x},${p.y}`).join(' ')
  return (
    <div className="photo" style={{ aspectRatio: `${w} / ${h}`, '--ratio': w / h } as React.CSSProperties}>
      <Shown canvas={picture} />
      <svg ref={svg} viewBox={`0 0 ${w} ${h}`}>
        {found.map((f, i) => (
          <polygon key={i} points={line(f.quads[0])} role="button" tabIndex={0} aria-label={`Board ${i + 1}`} onClick={() => choose(f)}
            onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); choose(f) } }} />
        ))}
        {quad && <polygon className="by-hand" points={line(quad)} />}
      </svg>
      {quad?.map((p, i) => (
        <button key={i} className="corner" aria-label={`Corner at the ${corner[i]}`} style={{ left: `${(100 * p.x) / w}%`, top: `${(100 * p.y) / h}%` }}
          onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); const at = where(e); grab.current = { i, dx: p.x - at.x, dy: p.y - at.y } }}
          onPointerMove={(e) => { const g = grab.current; if (g?.i === i) { const at = where(e); set(i, { x: at.x + g.dx, y: at.y + g.dy }) } }}
          onPointerUp={() => { grab.current = null }} onPointerCancel={() => { grab.current = null }}
          onKeyDown={(e) => {
            const d = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key]
            if (d) { e.preventDefault(); const s = Math.max(w, h) / (e.shiftKey ? 50 : 400); set(i, { x: p.x + d[0] * s, y: p.y + d[1] * s }) }
          }} />
      ))}
    </div>
  )
}
