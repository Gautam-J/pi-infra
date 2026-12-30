import type { Color, LabelName, Ply, Summary } from './api'

/** The evaluation as text, from White's side: +1.4, -0.3, M3, -M2, 1-0. */
export function evalText(e: Ply['eval'], win: number | null): string {
  if (e.mate !== undefined) {
    if (e.mate === 0) return (win ?? 50) > 50 ? '1-0' : '0-1'
    return `${e.mate < 0 ? '-' : ''}M${Math.abs(e.mate)}`
  }
  if (e.cp === undefined) return ''
  const pawns = e.cp / 100
  const text = Math.abs(pawns) >= 10 ? Math.round(pawns).toString() : pawns.toFixed(1)
  if (text === '0.0' || text === '-0.0') return '0.0'
  return pawns > 0 ? `+${text}` : text
}

export function clock(ms: number): string {
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const pad = (n: number) => n.toString().padStart(2, '0')
  return h > 0 ? `${h}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}` : `${Math.floor(s / 60)}:${pad(s % 60)}`
}

export function spent(ms: number): string {
  if (ms < 60000) return `${(ms / 1000).toFixed(ms < 10000 ? 1 : 0)}s`
  return `${Math.floor(ms / 60000)}m ${Math.round((ms % 60000) / 1000)}s`
}

export type Outcome = 'win' | 'loss' | 'draw' | 'none'

export function outcome(g: Pick<Summary, 'result' | 'myColor'>): Outcome {
  if (g.result === '1/2-1/2') return 'draw'
  if (g.result === '*' || !g.myColor) return 'none'
  return (g.result === '1-0') === (g.myColor === 'white') ? 'win' : 'loss'
}

const endings: Record<string, string> = {
  mate: 'by checkmate', resign: 'by resignation', time: 'on time', abandoned: 'by abandonment',
  stalemate: 'by stalemate', draw: '',
}

export function resultText(g: Pick<Summary, 'result' | 'myColor' | 'endedBy'>): string {
  const how = endings[g.endedBy] ?? ''
  const what = {
    win: 'You won', loss: 'You lost', draw: 'Draw',
    none: g.result === '1-0' ? 'White won' : g.result === '0-1' ? 'Black won' : 'No result',
  }[outcome(g)]
  return `${what} ${how}`.trim()
}

/** 0 is the first half-move; blackFirst is for games from a set position. */
export function moveNumber(index: number, blackFirst: boolean): { n: number; white: boolean } {
  const i = index + (blackFirst ? 1 : 0)
  return { n: Math.floor(i / 2) + 1, white: i % 2 === 0 }
}

/** A line from the first move on, with numbers: 1. e4 e5 2. Nf3. */
export function lineText(sans: string[], from = 0): string {
  return sans.map((s, i) => {
    const at = moveNumber(from + i, false)
    return at.white ? `${at.n}. ${s}` : i === 0 ? `${at.n}... ${s}` : s
  }).join(' ')
}

/** One move with its number; 0 is the first half-move. */
export const numbered = (san: string, index: number) => lineText([san], index)

export const bad: LabelName[] = ['inaccuracy', 'mistake', 'miss', 'blunder']

/** The moves worth a stop: his bad ones, every brilliant or great, the turn. */
export function keyMoves(plies: Ply[], mine: Color | null, turning: number | null): number[] {
  return plies
    .filter((p) => p.ply === turning || p.label === 'brilliant' || p.label === 'great'
      || (p.label && ['mistake', 'miss', 'blunder'].includes(p.label) && (!mine || p.color === mine)))
    .map((p) => p.ply)
}

type Role = 'q' | 'r' | 'b' | 'n' | 'p'
const worth: Record<Role, number> = { q: 9, r: 5, b: 3, n: 3, p: 1 }

/** The pieces that a side has more of than the other, and its lead in points. */
export function material(fen: string, color: Color): { ahead: Role[]; points: number } {
  const board = fen.split(' ')[0]
  const count = (c: string) => board.split(c).length - 1
  const ahead: Role[] = []
  let points = 0
  for (const r of ['q', 'r', 'b', 'n', 'p'] as const) {
    const d = (count(r.toUpperCase()) - count(r)) * (color === 'white' ? 1 : -1)
    points += d * worth[r]
    for (let i = 0; i < d; i++) ahead.push(r)
  }
  return { ahead, points }
}

export function mean(values: (number | null | undefined)[]): number | null {
  const v = values.filter((x): x is number => typeof x === 'number')
  return v.length ? v.reduce((a, b) => a + b, 0) / v.length : null
}

const day = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
export const dateText = (iso: string) => day.format(new Date(iso))

export const sourceName = { lichess: 'Lichess', chesscom: 'Chess.com', pgn: 'Pasted' }

export function speedText(g: Summary): string {
  const tc = g.timeControl
  let time = ''
  const m = tc?.match(/^(\d+)(?:\+(\d+))?$/)
  if (m) {
    const min = Number(m[1]) / 60
    time = `${Number.isInteger(min) ? min : min.toFixed(1)}${m[2] && m[2] !== '0' ? `+${m[2]}` : ' min'}`
  }
  const speed = g.speed ? g.speed[0].toUpperCase() + g.speed.slice(1) : ''
  return [speed, time].filter(Boolean).join(' ')
}
