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
}

export interface Status {
  total: number
  done: number
  queued: number
  failed: number
  running: number | null
  percent: number
  sync: { source: 'lichess' | 'chesscom'; lastOkAt: string | null; lastRunAt: string | null; lastError: string | null; games: number }[]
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
  solved: number
  tried: number
  examples: { gameId: number; ply: number; san: string; bestSan: string; label: LabelName; loss: number; opponent: string; playedAt: string }[]
}

export interface Overview {
  focus: Focus[]
  trend: { id: number; playedAt: string; accuracy: number | null; outcome: string; color: Color; phases: Phase[] }[]
  pace: { moves: number; mistakes: number; fastMistakes: number; avgMs: number | null; mistakeMs: number | null }
  openings: { name: string; color: Color; games: number; wins: number; draws: number; losses: number; accuracy: number | null }[] | null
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

export class ApiError extends Error {}

export async function api<T>(path: string, body?: unknown): Promise<T> {
  let r: Response
  try {
    r = await fetch(path, body === undefined ? undefined : {
      method: 'POST',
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
  if (!r.ok) throw new ApiError(data.error ?? `The server answered ${r.status}.`)
  return data as T
}
