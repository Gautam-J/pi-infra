import { useEffect, useSyncExternalStore } from 'react'
import engineUrl from './engine/stockfish-19-lite-single.js?url'
import wasmUrl from './engine/stockfish-19-lite-single.wasm?url'

/** One line of the engine, with the score from White's side. */
export interface EngineLine { cp?: number; mate?: number; pv: string[] }

export interface Found {
  lines: EngineLine[]
  depth: number
  /** Thousands of positions in a second. */
  speed: number
  /** How long the search may take, in milliseconds. */
  time: number
  state: 'loading' | 'thinking' | 'done' | 'failed'
}

interface Report { at: number; depth: number; bound: boolean; cp?: number; mate?: number; pv: string[]; nps: number }

export function parseInfo(text: string): Report | null {
  const f = text.split(' ')
  if (f[0] !== 'info' || f[1] === 'string') return null
  const r: Report = { at: 1, depth: 0, bound: false, pv: [], nps: 0 }
  for (let i = 1; i < f.length; i++) {
    const n = Number(f[i + 1])
    if (f[i] === 'depth') r.depth = n
    else if (f[i] === 'multipv') r.at = n
    else if (f[i] === 'cp') r.cp = n
    else if (f[i] === 'mate') r.mate = n
    else if (f[i] === 'nps') r.nps = n
    else if (f[i] === 'lowerbound' || f[i] === 'upperbound') r.bound = true
    else if (f[i] === 'pv') { r.pv = f.slice(i + 1); break }
  }
  return r.pv.length && (r.cp !== undefined || r.mate !== undefined) ? r : null
}

const value = (r: Report) => (r.mate === undefined ? r.cp! : r.mate > 0 ? 1e6 - r.mate : -1e6 - r.mate)

/**
 * Puts the lines of one report together. A search that stops or still runs
 * mixes two depths: only a report with all lines of one depth and real
 * scores, best first, can be compared. The Go side follows the same rule.
 */
export class Reports {
  private now: Report[] = []
  private want: number
  constructor(want: number) { this.want = want }
  add(r: Report): Report[] | null {
    if (r.at === 1) this.now = []
    if (r.at !== this.now.length + 1) return null
    this.now.push(r)
    const whole = this.now.length === this.want && this.now.every((o, i) =>
      !o.bound && o.depth === r.depth && (i === 0 || value(o) <= value(this.now[i - 1])))
    return whole ? this.now : null
  }
}

const turned = (n: number | undefined, sign: number) => (n === undefined ? undefined : n * sign || 0)

/** The engine in a worker of the browser. It searches one position at a time. */
class Engine {
  private worker: Worker | null = null
  private ready = false
  private busy = false
  /** The running search is not wanted any more: its last words do not count. */
  private left = false
  private job: { fen: string; want: number; time: number } | null = null
  private next: { fen: string; want: number; time: number } | null = null
  private reports = new Reports(1)
  private cache = new Map<string, Found>()
  private listeners = new Set<() => void>()
  private timer = 0

  subscribe = (f: () => void) => { this.listeners.add(f); return () => { this.listeners.delete(f) } }
  get = (fen: string) => this.cache.get(fen)

  private tell(now = false) {
    const send = () => { this.timer = 0; this.listeners.forEach((f) => f()) }
    if (now) { clearTimeout(this.timer); send() } else this.timer ||= window.setTimeout(send, 150)
  }

  private put(fen: string, change: Partial<Found>) {
    const old = this.cache.get(fen) ?? { lines: [], depth: 0, speed: 0, time: 0, state: 'loading' as const }
    this.cache.delete(fen) // the newest stands last
    this.cache.set(fen, { ...old, ...change })
    if (this.cache.size > 400) this.cache.delete(this.cache.keys().next().value!)
  }

  private start() {
    const w = new Worker(`${engineUrl}#${encodeURIComponent(wasmUrl)}`)
    this.worker = w
    w.onmessage = (e) => { if (this.worker === w) this.hear(String(e.data)) }
    w.onerror = () => {
      if (this.worker !== w) return
      const job = this.next ?? this.job
      this.close()
      if (job) { this.put(job.fen, { state: 'failed' }); this.tell(true) }
    }
    for (const c of ['uci', 'setoption name Hash value 32', 'setoption name UCI_ShowWDL value false', 'isready']) w.postMessage(c)
  }

  private hear(text: string) {
    if (text === 'readyok') { this.ready = true; this.go(); return }
    if (!this.job) return
    if (text.startsWith('bestmove')) {
      const { fen, time } = this.job
      this.busy = false
      this.job = null
      // A search that he left is not done: it goes on when he comes back.
      if (!this.left) { this.put(fen, { state: 'done', time }); this.tell(true) }
      this.go()
      return
    }
    if (this.left) return
    const r = parseInfo(text)
    const whole = r && this.reports.add(r)
    if (!whole) return
    const sign = this.job.fen.split(' ')[1] === 'w' ? 1 : -1
    const old = this.cache.get(this.job.fen)
    // A longer search starts at depth 1 again: keep the deeper answer until then.
    if (old && old.depth > r.depth) return
    this.put(this.job.fen, { state: 'thinking', depth: r.depth, speed: r.nps / 1000,
      lines: whole.map((l) => ({ cp: turned(l.cp, sign), mate: turned(l.mate, sign), pv: l.pv })) })
    this.tell()
  }

  private go() {
    if (!this.ready || this.busy || !this.next || !this.worker) return
    this.job = this.next
    this.next = null
    this.busy = true
    this.left = false
    this.reports = new Reports(this.job.want)
    this.worker.postMessage(`setoption name MultiPV value ${this.job.want}`)
    this.worker.postMessage(`position fen ${this.job.fen}`)
    this.worker.postMessage(`go movetime ${this.job.time}`)
  }

  /** Searches a position for a time, or shows what an earlier search found. */
  search(fen: string, want: number, time: number) {
    const old = this.cache.get(fen)
    if (old?.state === 'done' && old.time >= time) { this.stop(); return }
    if (this.job?.fen === fen && this.job.time >= time && !this.left) return
    this.put(fen, { state: old?.lines.length ? 'thinking' : 'loading' })
    this.next = { fen, want, time }
    this.tell(true)
    if (!this.worker) this.start()
    else this.leave()
    this.go()
  }

  private leave() {
    if (!this.busy || this.left) return
    this.left = true
    this.worker!.postMessage('stop')
  }

  /** Ends the search and keeps what it found. */
  stop() {
    this.next = null
    this.leave()
  }

  close() {
    this.worker?.terminate()
    this.worker = null
    this.ready = this.busy = this.left = false
    this.job = this.next = null
  }
}

const engine = new Engine()

const quick = 12000
const long = 90000

/** What the engine says about a position. want is the number of lines. */
export function useEngine(fen: string, want: number, on: boolean): { found: Found | undefined; deeper: () => void } {
  const found = useSyncExternalStore(engine.subscribe, () => engine.get(fen))
  useEffect(() => {
    if (!on || !want) { engine.stop(); return }
    const look = () => { if (document.hidden) engine.stop(); else engine.search(fen, want, quick) }
    look()
    // A phone in the pocket needs no search.
    document.addEventListener('visibilitychange', look)
    return () => document.removeEventListener('visibilitychange', look)
  }, [fen, want, on])
  useEffect(() => () => engine.close(), [])
  return { found: on ? found : undefined, deeper: () => engine.search(fen, want, long) }
}
