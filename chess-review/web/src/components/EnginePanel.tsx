import { Fragment } from 'react'
import type { Found } from '../engine'
import { evalText } from '../lib'
import { readLine } from '../tree'

interface Props { fen: string; on: boolean; want: number; found?: Found; over: string; onSwitch: () => void; onDeeper: () => void; onLine: (ucis: string[]) => void }

/** The best lines. It has one height, so that nothing below it moves. */
export function EnginePanel({ fen, on, want, found, over, onSwitch, onDeeper, onLine }: Props) {
  const turn = fen.split(' ')[1] === 'w' ? 'White' : 'Black'
  const busy = found?.state === 'loading' || found?.state === 'thinking'
  return (
    <section className="engine" aria-label="Engine">
      <div className="engine-head">
        <button role="switch" aria-checked={on} aria-label="Engine" className="toggle" onClick={onSwitch}><i /></button>
        <b>{over ? 'The end' : `${turn} to move`}</b>
        {on && !over && found && found.state !== 'failed' && (
          <small>{found.depth ? `depth ${found.depth}` : 'starting'}{busy && found.speed > 0 && `, ${Math.round(found.speed)}k/s`}</small>
        )}
        {on && !over && found?.state === 'done' && found.time < 60000 && found.depth < 100 && <button className="link" onClick={onDeeper}>Look deeper</button>}
      </div>
      {over ? <p className="engine-say">{over}</p>
        : !on ? <p className="engine-say">The engine is off. Turn it on for the best moves and the score.</p>
        : found?.state === 'failed' ? <p className="engine-say">The engine did not start. <button className="link" onClick={onDeeper}>Try again</button></p>
        : (
          <ol className={found?.lines.length ? 'engine-lines' : 'engine-lines waiting-lines'}>
            {Array.from({ length: want }, (_, i) => {
              const l = found?.lines[i]
              const moves = l ? readLine(fen, l.pv) : []
              return (
                <li key={i}>
                  <b className={l && (l.mate ?? l.cp ?? 0) < 0 ? 'score black' : 'score'}>{l ? evalText(l, null) : ''}</b>
                  <span>{moves.map((m, k) => (
                    <Fragment key={k}>{m.number && <i>{m.number}</i>}<button onClick={() => onLine(moves.slice(0, k + 1).map((x) => x.uci))}>{m.san}</button></Fragment>
                  ))}</span>
                </li>
              )
            })}
          </ol>
        )}
    </section>
  )
}
