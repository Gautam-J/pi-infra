import type { Doc } from './tree'

export type LabelName =
  | 'brilliant' | 'great' | 'best' | 'excellent' | 'good' | 'book' | 'forced'
  | 'inaccuracy' | 'mistake' | 'miss' | 'blunder'

export type Color = 'white' | 'black'

export interface Summary {
  id: number
  source: 'lichess' | 'chesscom' | 'pgn'
  url: string | null
  speed: string | null
  rated: boolean | null
  timeControl: string | null
  playedAt: string
  white: string
  black: string
  whiteRating: number | null
  blackRating: number | null
  result: '1-0' | '0-1' | '1/2-1/2' | '*'
  endedBy: string
  myColor: Color | null
  eco: string | null
  opening: string | null
  plyCount: number
  status: 'none' | 'queued' | 'running' | 'done' | 'failed'
  progress: number
  error?: string | null
  whiteAccuracy: number | null
  blackAccuracy: number | null
  counts: Partial<Record<Color, Partial<Record<LabelName, number>>>>
}

export interface Ply {
  ply: number
  color: Color
  san: string
  uci: string
  fen: string
  clockMs: number | null
  spentMs: number | null
  eval: { cp?: number; mate?: number }
  win: number | null
  label?: LabelName
  accuracy: number | null
  loss: number
  bestUci: string | null
  bestSan: string | null
  secondUci: string | null
  secondLoss: number | null
  line: string[]
  reply: string[]
  comment: string
  /** The engine's best moves before this one, best first, from White's side. */
  choices: { san: string; uci: string; cp?: number; mate?: number }[]
}

export interface Phase {
  name: 'opening' | 'middlegame' | 'endgame'
  fromPly: number
  toPly: number
  accuracy: [number | null, number | null]
}

export interface Detail extends Summary {
  pgn: string
  startFen: string
  phases: Phase[]
  turningPly: number | null
  engine: string | null
  siteAccuracy: [number | null, number | null]
  plies: Ply[]
  notes: Notes | null
  lines: Trace | null
}

export interface SideNotes {
  acpl: number | null
  ahead: number
  peak: number
  peakPly: number
  gifts: Pair
  accurate: number
  avgMs: number | null
  longestMs: number | null
  longestPly: number
}

export interface Notes { story: string[]; white: SideNotes; black: SideNotes; moments: number[] }

export interface Pair { hits: number; tries: number }
export interface Score { key: string; games: number; wins: number; draws: number; losses: number }
export interface Rate { key: string; moves: number; big: number }
export interface Point { gameId: number; playedAt: string; value: number; outcome: string }
export interface Slip { gameId: number; opponent: string; playedAt: string; outcome: string; endedBy: string; peak: number; ply: number; san: string }

export interface Insights {
  games: number
  reviewed: number
  total: Score
  accuracy: number | null
  bigPerGame: number | null
  findings: { key: string; good: boolean; title: string; text: string; rests: string; theme?: string; view: 'results' | 'moves' | 'time' }[]
  /** His ratings of today, whatever the filter says. */
  now: { source: 'lichess' | 'chesscom'; speed: string; value: number; games: number; provisional: boolean; asOf: string }[]
  ratings: { key: 'lichess' | 'chesscom' | 'pgn'; speed: string; points: Point[] }[]
  trend: Point[]
  colors: Score[]
  rivals: Score[]
  endings: { key: string; wins: number; draws: number; losses: number }[]
  openings: (Score & { color: Color; accuracy: number | null; reviewed: number })[]
  phases: (Rate & { accuracy: number | null; games: number })[]
  numbers: Rate[]
  pieces: Rate[]
  labels: Partial<Record<LabelName, number>>
  advantage: { won: number; converted: number; slips: Slip[]; lost: number; saved: number; saves: Slip[] }
  gifts: Pair
  after: Rate
  others: Rate
  castled: Score[]
  timed: number
  spent: Rate[]
  trouble: Rate
  calm: Rate
  clock: { key: string; value: number; n: number }[]
  session: Score[]
  hours: Score[]
  rebound: Score
}

export interface Status {
  total: number
  done: number
  queued: number
  failed: number
  running: number | null
  percent: number
  sync: { source: 'lichess' | 'chesscom'; lastOkAt: string | null; lastRunAt: string | null; lastError: string | null; games: number }[]
  /** The search for a new game: until is set while it goes on for a late one. */
  looking: { checking: boolean; until: string | null; gaveUp: boolean }
}

export interface Focus {
  theme: string
  name: string
  tip: string
  level: string
  count: number
  games: number
  missed: number
  allowed: number
  cost: number
  weight: number
  solved: number
  tried: number
  examples: { gameId: number; ply: number; san: string; bestSan: string; label: LabelName; loss: number; opponent: string; playedAt: string }[]
}

export interface Overview {
  focus: Focus[]
  trend: { id: number; playedAt: string; accuracy: number | null; outcome: string; color: Color; phases: Phase[] }[]
  habits: { color: Color; fen: string; san: string; uci: string; bestSan: string; bestUci: string; times: number; loss: number; ply: number; opening: string; gameId: number }[] | null
  practice: { due: number; tried7: number; solved7: number; triedToday: number; solvedToday: number }
}

export interface Item {
  kind: 'own' | 'puzzle'
  puzzle?: string
  gameId?: number
  ply?: number
  fen: string
  last?: string
  moves: string[]
  theme: string
  name: string
  tip: string
  rating?: number
  played?: string
  line?: string[]
  comment?: string
  title: string
}

export class ApiError extends Error {
  status: number
  constructor(message: string, status = 0) { super(message); this.status = status }
}

export async function api<T>(path: string, body?: unknown, method = body === undefined ? 'GET' : 'POST'): Promise<T> {
  let r: Response
  try {
    r = await fetch(path, body === undefined ? { method } : {
      method,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  } catch {
    // An expired login of Access ends here too: its page is on another site.
    throw new ApiError('No connection, or your sign-in ran out. Reload the page.')
  }
  // Without a login, Access answers with its own page.
  if (!r.headers.get('Content-Type')?.includes('application/json')) {
    throw new ApiError(r.ok ? 'Your sign-in ran out. Reload the page.' : `The server answered ${r.status}.`)
  }
  const data = await r.json()
  if (!r.ok) throw new ApiError(data.error ?? `The server answered ${r.status}.`, r.status)
  return data as T
}

export interface Mark { color: 'green' | 'red' | 'yellow' | 'blue'; from: string; to?: string }

/** Where a game left his studies. */
export interface Trace {
  by: 'you' | 'opponent' | 'end' | 'none'
  ply: number
  known: number
  played?: string
  weak: boolean
  study: { uci: string; san: string; note?: string; marks?: Mark[]; line: string[] }[]
  chapter?: string
  url?: string
  older: boolean
}

export interface Gap {
  line: string[]
  reply: string
  last: string
  fen: string
  share: number
  common: number | null
  met: number
  points: number | null
  gameId?: number
  written: boolean
  stops: boolean
  opening?: string
  chapter: string
  url: string
  ideas: { san: string; uci: string; cp?: number; mate?: number; line: string[] }[]
}

export interface StudySide { side: Color; games: number; cards: number; due: number; new: number; coverage: number[]; gaps: Gap[] }

export interface Study {
  id: string
  name: string
  url: string
  updatedAt: string
  choice: '' | Color | 'off'
  chapters: { name: string; url: string; side: Color | ''; moves: number; why?: string }[]
}

export interface Repertoire {
  studies: Study[]
  sync: { lastRunAt: string | null; lastOkAt: string | null; lastError: string | null }
  sides: Record<Color, StudySide>
  sample: { games: number; low: number; high: number }
  triedToday: number
  solvedToday: number
}

export interface DrillStep { uci: string; san: string; mine: boolean; ask: boolean; position?: string; note?: string; marks?: Mark[]; also?: string[] }
export interface Drill { side: Color; name: string; opening?: string; url: string; moves: DrillStep[] }

/** A game between others, with the seven headers of its PGN. */
export interface Other extends Summary { tags: Record<string, string> }

export interface AnalysisRow { id: number; name: string; fen: string; flipped: boolean; tags: Record<string, string> | null; updatedAt: string }
export interface Analysis { id: number; name: string; doc: Doc; version: number; updatedAt: string }
