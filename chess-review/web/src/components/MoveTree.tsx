import { memo, useEffect, useRef, type ReactNode } from 'react'
import { glyphs } from '../labels'
import { GameDetails } from './GameDetails'
import { shownTag } from '../tags'
import { numberOf, type Doc, type Node, type Path } from '../tree'

const colorOf = (glyph?: string) => glyphs.find((g) => g.glyph === glyph)?.color

interface Props { doc: Doc; path: Path; onPick: (path: Path) => void; onDetails: () => void }

/**
 * All moves: the main line in two columns, and between its rows the comments
 * and the variations.
 */
export const MoveTree = memo(function MoveTree({ doc, path, onPick, onDetails }: Props) {
  const box = useRef<HTMLDivElement>(null)
  const now = path.join('.')
  useEffect(() => {
    // Only the list scrolls, never the page.
    const list = box.current, b = list?.querySelector<HTMLElement>('[aria-current="true"]')
    if (!list) return
    if (!b) { list.scrollTo({ top: 0 }); return }
    const top = b.getBoundingClientRect().top - list.getBoundingClientRect().top + list.scrollTop
    if (top < list.scrollTop + 8 || top + b.offsetHeight > list.scrollTop + list.clientHeight - 8) list.scrollTo({ top: top - list.clientHeight / 2 })
  }, [now, doc])

  const move = (n: Node, p: Path, number: ReactNode = null) => (
    <button key={p.join('.')} aria-current={p.join('.') === now} onClick={() => onPick(p)}>
      {number}{n.san}{n.glyph && <b style={{ color: colorOf(n.glyph) }}>{n.glyph}</b>}
    </button>
  )

  /** A variation as running text; what branches off it stands in a box of its own. */
  const text = (first: Node, at: Path): ReactNode[] => {
    const out: ReactNode[] = []
    let n: Node | undefined = first, p = at, fresh = true
    while (n) {
      const num = numberOf(n)
      out.push(move(n, p, num.white || fresh ? <i>{num.n}{num.white ? '.' : '...'}</i> : null))
      fresh = false
      if (n.note) { out.push(<span key={`n${p.join('.')}`} className="said">{n.note}</span>); fresh = true }
      const others = n === first ? [] : siblings(doc, p)
      others.forEach(([o, op]) => { out.push(<div key={`v${op.join('.')}`} className="var">{text(o, op)}</div>); fresh = true })
      n = n.next[0]
      p = [...p, 0]
    }
    return out
  }

  const rows: ReactNode[] = []
  let white: ReactNode = null, n: Node | undefined = doc.next[0], p: Path = [0]
  const row = (num: number, a: ReactNode, b: ReactNode) => rows.push(<div key={`r${rows.length}`} className="pair"><span>{num}.</span>{a}{b}</div>)
  const gap = <em>...</em>
  while (n) {
    const num = numberOf(n), cell = move(n, p)
    const others = siblings(doc, p)
    const stop = n.note || others.length > 0
    if (num.white) {
      if (stop || !n.next.length) row(num.n, cell, n.next.length ? gap : <span />)
      else white = cell
    } else {
      row(num.n, white ?? gap, cell)
      white = null
    }
    if (n.note) rows.push(<p key={`n${p.join('.')}`} className="said">{n.note}</p>)
    others.forEach(([o, op]) => rows.push(<div key={`v${op.join('.')}`} className="var">{text(o, op)}</div>))
    n = n.next[0]
    p = [...p, 0]
  }
  const result = shownTag(doc.tags, 'Result')
  return (
    <div className="tree" ref={box}>
      <GameDetails tags={doc.tags} onEdit={onDetails} />
      {doc.note && <p className="said">{doc.note}</p>}
      {rows}
      {!rows.length && <p className="empty">Move a piece on the board, or tap a move of the engine.</p>}
      {rows.length > 0 && result && <p className="result">{result}</p>}
    </div>
  )
})

/** The other moves in the place of the first one at a path. */
function siblings(doc: Doc, path: Path): [Node, Path][] {
  let list = doc.next
  const up = path.slice(0, -1)
  for (const i of up) list = list[i].next
  return list.slice(1).map((n, i) => [n, [...up, i + 1]])
}
