/**
 * Finds the chess boards in a picture, also in a tilted photo of a page.
 *
 * A printed board mostly has a frame, or dark squares that hang together at
 * their corners: a dark shape with four corners. Where that gives no board, the
 * points where four squares meet do: they stand in a grid. Either way the grid
 * is then set on those points, and the board has to look like one: squares that
 * turn light and dark.
 */

/** Brightness from 0 to 255, row by row. */
export interface Gray { data: Float32Array; w: number; h: number }
export interface Point { x: number; y: number }
/** The corners from the top left one on, clockwise. */
export type Quad = [Point, Point, Point, Point]
export interface Found {
  /** Where the board may be, the likeliest first. They lie close together: the reader settles which is right. */
  quads: Quad[]
  /** How much it looks like a board, up to 1. */
  like: number
}
/** Takes a place on the board, in squares from the top left corner, to the picture. */
type Map3 = number[]

export const at = (m: Map3, x: number, y: number): Point => {
  const w = m[6] * x + m[7] * y + 1
  return { x: (m[0] * x + m[1] * y + m[2]) / w, y: (m[3] * x + m[4] * y + m[5]) / w }
}
const far = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)

/** The map that takes the first places closest to the second ones. */
export function fit(from: Point[], to: Point[]): Map3 | null {
  // Around the middle and at the same size, so that the sums stay exact.
  let cx = 0, cy = 0, s = 0
  for (const p of to) { cx += p.x / to.length; cy += p.y / to.length }
  for (const p of to) s += Math.hypot(p.x - cx, p.y - cy) / to.length
  if (!s) return null
  const a = Array.from({ length: 8 }, () => new Float64Array(9))
  const add = (r: number[], v: number) => { for (let i = 0; i < 8; i++) { for (let j = 0; j < 8; j++) a[i][j] += r[i] * r[j]; a[i][8] += r[i] * v } }
  from.forEach(({ x, y }, i) => {
    const u = (to[i].x - cx) / s, v = (to[i].y - cy) / s
    x = (x - 4) / 4; y = (y - 4) / 4
    add([x, y, 1, 0, 0, 0, -u * x, -u * y], u)
    add([0, 0, 0, x, y, 1, -v * x, -v * y], v)
  })
  for (let i = 0; i < 8; i++) {
    let p = i
    for (let k = i + 1; k < 8; k++) if (Math.abs(a[k][i]) > Math.abs(a[p][i])) p = k
    if (Math.abs(a[p][i]) < 1e-9) return null
    ;[a[i], a[p]] = [a[p], a[i]]
    for (let k = 0; k < 8; k++) {
      if (k === i) continue
      const f = a[k][i] / a[i][i]
      for (let j = i; j < 9; j++) a[k][j] -= f * a[i][j]
    }
  }
  const r = a.map((row, i) => row[8] / row[i])
  // Back to squares and pixels.
  const n = [[r[0], r[1], r[2]], [r[3], r[4], r[5]], [r[6], r[7], 1]]
  const px = [0, 1, 2].map((k) => n[0][k] * s + n[2][k] * cx), py = [0, 1, 2].map((k) => n[1][k] * s + n[2][k] * cy)
  const back = (q: number[]) => [q[0] / 4, q[1] / 4, q[2] - q[0] - q[1]]
  const [mx, my, mw] = [px, py, n[2]].map(back)
  if (Math.abs(mw[2]) < 1e-9) return null
  return [...mx, ...my, mw[0], mw[1]].map((v) => v / mw[2])
}

const square: Point[] = [{ x: 0, y: 0 }, { x: 8, y: 0 }, { x: 8, y: 8 }, { x: 0, y: 8 }]
export const mapOf = (q: Quad) => fit(square, q)
const quadOf = (m: Map3) => square.map((p) => at(m, p.x, p.y)) as Quad

/** Clockwise on the screen, from the corner that is nearest to the top left. */
export function ordered(q: Point[]): Quad {
  const cx = q.reduce((a, p) => a + p.x / 4, 0), cy = q.reduce((a, p) => a + p.y / 4, 0)
  const r = [...q].sort((a, b) => Math.atan2(a.y - cy, a.x - cx) - Math.atan2(b.y - cy, b.x - cx))
  let first = 0
  r.forEach((p, i) => { if (p.x + p.y < r[first].x + r[first].y) first = i })
  return [0, 1, 2, 3].map((i) => r[(first + i) % 4]) as Quad
}

export function blur(g: Gray, s: number): Gray {
  const n = Math.max(1, Math.ceil(2.5 * s)), k = new Float32Array(2 * n + 1)
  let sum = 0
  for (let i = -n; i <= n; i++) sum += k[i + n] = Math.exp(-i * i / (2 * s * s))
  for (let i = 0; i < k.length; i++) k[i] /= sum
  const { w, h } = g, side = new Float32Array(w * h), out = new Float32Array(w * h)
  for (let y = 0; y < h; y++) {
    const o = y * w
    for (let x = 0; x < w; x++) {
      let v = 0
      if (x >= n && x + n < w) for (let i = 0, j = o + x - n; i < k.length; i++, j++) v += k[i] * g.data[j]
      else for (let i = -n; i <= n; i++) v += k[i + n] * g.data[o + Math.min(w - 1, Math.max(0, x + i))]
      side[o + x] = v
    }
  }
  for (let y = 0; y < h; y++) {
    const o = y * w
    for (let i = -n; i <= n; i++) {
      const f = k[i + n], j = Math.min(h - 1, Math.max(0, y + i)) * w
      for (let x = 0; x < w; x++) out[o + x] += f * side[j + x]
    }
  }
  return { data: out, w, h }
}

export function smaller(g: Gray, size: number): { g: Gray; by: number } {
  const by = size / Math.max(g.w, g.h)
  if (by >= 1) return { g, by: 1 }
  const w = Math.round(g.w * by), h = Math.round(g.h * by), data = new Float32Array(w * h)
  // The mean of the pixels under each new one.
  for (let y = 0; y < h; y++) {
    const y0 = Math.floor(y / by), y1 = Math.max(y0 + 1, Math.min(g.h, Math.round((y + 1) / by)))
    for (let x = 0; x < w; x++) {
      const x0 = Math.floor(x / by), x1 = Math.max(x0 + 1, Math.min(g.w, Math.round((x + 1) / by)))
      let v = 0
      for (let j = y0; j < y1; j++) for (let i = x0; i < x1; i++) v += g.data[j * g.w + i]
      data[y * w + x] = v / ((y1 - y0) * (x1 - x0))
    }
  }
  return { g: { data, w, h }, by }
}

const pixel = (g: Gray, x: number, y: number) => g.data[Math.min(g.h - 1, Math.max(0, Math.round(y))) * g.w + Math.min(g.w - 1, Math.max(0, Math.round(x)))]

/** The picture as a print: the same light everywhere, and ink no darker than a grey, so that pieces and letters do not drown a hatched square. */
function print(g: Gray): Gray {
  const { w, h } = g, n = Math.round(Math.max(w, h) / 40), cw = Math.ceil(w / n), ch = Math.ceil(h / n), top = new Float32Array(cw * ch), data = new Float32Array(w * h)
  const b = blur(g, 1)
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) { const k = Math.floor(y / n) * cw + Math.floor(x / n), v = b.data[y * w + x]; if (v > top[k]) top[k] = v }
  const paper = blur({ data: top, w: cw, h: ch }, 1).data
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const fx = Math.min(cw - 1, Math.max(0, (x + 0.5) / n - 0.5)), fy = Math.min(ch - 1, Math.max(0, (y + 0.5) / n - 0.5)), x0 = Math.floor(fx), y0 = Math.floor(fy), x1 = Math.min(cw - 1, x0 + 1), y1 = Math.min(ch - 1, y0 + 1), ax = fx - x0, ay = fy - y0
      const p = (paper[y0 * cw + x0] * (1 - ax) + paper[y0 * cw + x1] * ax) * (1 - ay) + (paper[y1 * cw + x0] * (1 - ax) + paper[y1 * cw + x1] * ax) * ay
      data[y * w + x] = 255 * Math.min(1, Math.max(0.6, b.data[y * w + x] / Math.max(1, p)))
    }
  }
  return { data, w, h }
}

/** How much the squares turn light and dark, from 0 to 1. It looks at their corners, where a piece seldom is. */
function like(g: Gray, m: Map3): number {
  const v = new Float32Array(64), spots: number[] = []
  for (let y = 0; y < 8; y++) {
    for (let x = 0; x < 8; x++) {
      spots.length = 0
      for (const dy of [0.13, 0.2, 0.8, 0.87]) for (const dx of [0.13, 0.2, 0.8, 0.87]) { const p = at(m, x + dx, y + dy); spots.push(pixel(g, p.x, p.y)) }
      spots.sort((a, b) => a - b)
      v[y * 8 + x] = (spots[7] + spots[8]) / 2
    }
  }
  const d: number[] = []
  for (let y = 0; y < 8; y++) {
    for (let x = 0; x < 8; x++) {
      const s = (x + y) % 2 ? -1 : 1
      if (x < 7) d.push(s * (v[y * 8 + x] - v[y * 8 + x + 1]))
      if (y < 7) d.push(s * (v[y * 8 + x] - v[y * 8 + x + 8]))
    }
  }
  const size = d.map(Math.abs).sort((a, b) => a - b), enough = Math.max(1.5, 0.25 * size[56])
  return d.filter((x) => x > enough).length / d.length
}

/** The points where four squares meet, as far as the picture shows them: a saddle of brightness. The clearest first. */
function crossings(g: Gray, s: number, most: number): Point[] {
  const b = blur(g, s), { w, h } = g, r = new Float32Array(w * h), d = Math.max(1, Math.round(s / 2))
  let top = 0
  for (let y = d; y < h - d; y++) {
    for (let x = d; x < w - d; x++) {
      const i = y * w + x, c = 2 * b.data[i], xx = b.data[i + d] + b.data[i - d] - c, yy = b.data[i + d * w] + b.data[i - d * w] - c
      const xy = (b.data[i + d * w + d] - b.data[i + d * w - d] - b.data[i - d * w + d] + b.data[i - d * w - d]) / 4, v = xy * xy - xx * yy
      if (v > 0) { r[i] = v; if (v > top) top = v }
    }
  }
  const n = Math.round(2 * s), out: (Point & { v: number })[] = []
  for (let y = n; y < h - n; y++) {
    next: for (let x = n; x < w - n; x++) {
      const v = r[y * w + x]
      if (v < top * 0.004) continue
      for (let j = -n; j <= n; j++) for (let i = -n; i <= n; i++) if (r[(y + j) * w + x + i] > v) continue next
      // Between the pixels, where the peak is.
      const i = y * w + x, sub = (a: number, c: number) => { const k = a - 2 * v + c; return k < 0 ? Math.max(-0.5, Math.min(0.5, (a - c) / (2 * k))) : 0 }
      out.push({ x: x + sub(r[i - 1], r[i + 1]), y: y + sub(r[i - w], r[i + w]), v })
    }
  }
  return out.sort((a, b2) => b2.v - a.v).slice(0, most)
}

/** Points, with a quick way to the one nearest to a place. */
class Spots {
  readonly all: Point[]
  private cells = new Map<number, Point[]>()
  private size: number
  constructor(all: Point[], size: number) {
    this.all = all
    this.size = size
    for (const p of all) { const k = this.key(Math.floor(p.x / size), Math.floor(p.y / size)), c = this.cells.get(k); if (c) c.push(p); else this.cells.set(k, [p]) }
  }
  private key(x: number, y: number) { return y * 10000 + x }
  near(x: number, y: number, within: number): Point | null {
    let best: Point | null = null, d = within
    for (let j = Math.floor((y - within) / this.size); j <= (y + within) / this.size; j++) {
      for (let i = Math.floor((x - within) / this.size); i <= (x + within) / this.size; i++) {
        for (const p of this.cells.get(this.key(i, j)) ?? []) { const e = Math.hypot(p.x - x, p.y - y); if (e < d) { d = e; best = p } }
      }
    }
    return best
  }
}

/** Sets the grid on the crossings near it. */
function settle(m: Map3, points: Spots): { m: Map3; seen: number } {
  let seen = 0
  for (const reach of [0.3, 0.2, 0.12, 0.1]) {
    const from: Point[] = [], to: Point[] = []
    for (let y = 1; y < 8; y++) {
      for (let x = 1; x < 8; x++) {
        const p = at(m, x, y), unit = far(p, at(m, x + 1, y))
        const best = points.near(p.x, p.y, reach * unit)
        if (best) { from.push({ x, y }); to.push(best) }
      }
    }
    seen = from.length
    if (seen < 12 || new Set(from.map((p) => p.x)).size < 3 || new Set(from.map((p) => p.y)).size < 3) return { m, seen: 0 }
    const next = fit(from, to)
    if (!next || !sane(quadOf(next))) return { m, seen: 0 }
    m = next
  }
  return { m, seen }
}

/** Four corners that a flat board can have in a picture. */
function sane(q: Quad): boolean {
  const side = q.map((p, i) => far(p, q[(i + 1) % 4])), turn = q.map((p, i) => { const a = q[(i + 1) % 4], b = q[(i + 2) % 4]; return (a.x - p.x) * (b.y - a.y) - (a.y - p.y) * (b.x - a.x) })
  return turn.every((t, i) => t > 0.5 * side[i] * side[(i + 1) % 4]) && Math.max(...side) < 1.8 * Math.min(...side)
}

/** The four corners of the dark shapes that are large enough to be a board. */
function shapes(g: Gray, smallest: number): Quad[] {
  const { w, h, data } = g, sum = new Float64Array((w + 1) * (h + 1)), n = Math.round(Math.max(w, h) / 90)
  for (let y = 0; y < h; y++) { let row = 0; for (let x = 0; x < w; x++) { row += data[y * w + x]; sum[(y + 1) * (w + 1) + x + 1] = sum[y * (w + 1) + x + 1] + row } }
  const dark = new Uint8Array(w * h)
  for (let y = 0; y < h; y++) {
    const y0 = Math.max(0, y - n), y1 = Math.min(h, y + n + 1)
    for (let x = 0; x < w; x++) {
      const x0 = Math.max(0, x - n), x1 = Math.min(w, x + n + 1)
      const mean = (sum[y1 * (w + 1) + x1] - sum[y0 * (w + 1) + x1] - sum[y1 * (w + 1) + x0] + sum[y0 * (w + 1) + x0]) / ((y1 - y0) * (x1 - x0))
      if (data[y * w + x] < mean - 7) dark[y * w + x] = 1
    }
  }
  const out: Quad[] = [], todo = new Int32Array(w * h)
  for (let i = 0; i < dark.length; i++) {
    if (dark[i] !== 1) continue
    let n0 = 0, n1 = 1, left = w, right = 0, up = h, down = 0
    const lo = new Map<number, number>(), hi = new Map<number, number>()
    todo[0] = i; dark[i] = 2
    while (n0 < n1) {
      const k = todo[n0++], x = k % w, y = (k - x) / w
      if (x < left) left = x
      if (x > right) right = x
      if (y < up) up = y
      if (y > down) down = y
      if (x < (lo.get(y) ?? w)) lo.set(y, x)
      if (x > (hi.get(y) ?? -1)) hi.set(y, x)
      for (let j = Math.max(0, y - 1); j <= Math.min(h - 1, y + 1); j++) for (let c = Math.max(0, x - 1); c <= Math.min(w - 1, x + 1); c++) {
        if (dark[j * w + c] === 1) { dark[j * w + c] = 2; todo[n1++] = j * w + c }
      }
    }
    if (right - left < smallest || down - up < smallest || (right - left) > 2.2 * (down - up) || (down - up) > 2.2 * (right - left)) continue
    const edge: Point[] = []
    for (const [y, x] of lo) edge.push({ x, y })
    for (const [y, x] of hi) edge.push({ x: x + 1, y })
    const q = corners(hull(edge))
    if (q) out.push(q)
  }
  return out
}

function hull(p: Point[]): Point[] {
  p.sort((a, b) => a.x - b.x || a.y - b.y)
  const half = (list: Point[]) => {
    const o: Point[] = []
    for (const c of list) {
      while (o.length > 1) { const a = o[o.length - 2], b = o[o.length - 1]; if ((b.x - a.x) * (c.y - a.y) - (b.y - a.y) * (c.x - a.x) > 0) break; o.pop() }
      o.push(c)
    }
    o.pop()
    return o
  }
  return [...half(p), ...half([...p].reverse())]
}
const area = (p: Point[]) => Math.abs(p.reduce((a, c, i) => { const d = p[(i + 1) % p.length]; return a + c.x * d.y - c.y * d.x }, 0)) / 2

/** The hull with its edges taken away, the one that adds least first, until four are left. */
function corners(p: Point[]): Quad | null {
  const whole = area(p)
  p = [...p]
  while (p.length > 4) {
    let best = -1, least = Infinity, where: Point | null = null
    for (let i = 0; i < p.length; i++) {
      const n = p.length, a = p[(i + n - 1) % n], b = p[i], c = p[(i + 1) % n], d = p[(i + 2) % n]
      const ux = b.x - a.x, uy = b.y - a.y, vx = c.x - d.x, vy = c.y - d.y, k = ux * vy - uy * vx
      if (Math.abs(k) < 1e-9) continue
      const t = ((c.x - b.x) * vy - (c.y - b.y) * vx) / k
      if (t < 0) continue
      const x = { x: b.x + t * ux, y: b.y + t * uy }, more = area([b, x, c])
      if (more < least) { least = more; best = i; where = x }
    }
    if (best < 0 || !where) return null
    p[best] = where
    p.splice((best + 1) % p.length, 1)
  }
  if (p.length < 4 || area(p) > 1.12 * whole) return null
  const q = ordered(p)
  return sane(q) ? q : null
}

/** Moves each corner, by less and less, to where the squares turn light and dark the most. */
function pull(soft: Gray, q: Quad): Quad {
  const score = (c: Quad) => { const m = mapOf(c); return m ? like(soft, m) : 0 }
  let top = score(q)
  for (const step of [0.5, 0.3, 0.2, 0.1, 0.05]) {
    const d = (step * far(q[0], q[1])) / 8
    for (let more = true, n = 0; more && n < 4; n++) {
      more = false
      for (let i = 0; i < 4; i++) for (const [x, y] of [[d, 0], [-d, 0], [0, d], [0, -d]]) {
        const c = q.map((p, k) => (k === i ? { x: p.x + x, y: p.y + y } : p)) as Quad, l = score(c)
        if (l > top) { top = l; q = c; more = true }
      }
    }
  }
  return q
}

/**
 * The boards in a picture, the surest first. With the corners that he set, it
 * looks only there, and puts its grid on the squares.
 */
export function findBoards(picture: Gray, his?: Quad): Found[] {
  if (Math.min(picture.w, picture.h) < 64) return []
  const { g, by } = smaller(picture, 1600), { g: low, by: lowBy } = smaller(g, 900)
  const found: (Found & { likes: number[] })[] = []
  /** A picture to look in, with what was worked out on it. */
  const look = (pic: Gray) => {
    const spots = new Map<number, Spots>(), softs = new Map<number, Gray>()
    return {
      points: (s: number) => spots.get(s) ?? (spots.set(s, new Spots(crossings(pic, s, 1500), 24)), spots.get(s)!),
      // Hatched and dotted squares turn grey in a blur that suits their size.
      soft: (unit: number) => { const s = unit > 40 ? 4 : unit > 22 ? 2.5 : 1.2; return softs.get(s) ?? (softs.set(s, blur(pic, s)), softs.get(s)!) },
    }
  }
  type Look = ReturnType<typeof look>
  const plain = look(low)
  const middle = (q: Quad) => ({ x: (q[0].x + q[1].x + q[2].x + q[3].x) / 4, y: (q[0].y + q[1].y + q[2].y + q[3].y) / 4 })

  /** Keeps a place for a board if it looks like one, with its grid set and not a square off. */
  const keep = (m: Map3, { points, soft }: Look, enough: number) => {
    const unit = Math.sqrt(area(quadOf(m))) / 8
    if (unit < 9) return 0
    const wide = unit > 60 ? [3.5, 5, 7] : unit > 30 ? [3.5, 5, 2] : [2, 3.5]
    const tries = [{ m, like: like(soft(unit), m) - 0.02 }] // a shape's corners are rough
    for (const s of wide) {
      const t = settle(m, points(s))
      if (t.seen < 20) continue
      for (let dy = -1; dy <= 1; dy++) for (let dx = -1; dx <= 1; dx++) {
        if ((dx + dy) % 2) continue
        const q = square.map((p) => at(t.m, p.x + dx, p.y + dy))
        if (q.some((p) => p.x < -0.4 * unit || p.y < -0.4 * unit || p.x > low.w + 0.4 * unit || p.y > low.h + 0.4 * unit)) continue
        const moved = fit(square, q)
        if (moved) tries.push({ m: moved, like: like(soft(unit), moved) - (dx || dy ? 0.03 : 0) })
      }
    }
    const top = Math.max(...tries.map((t) => t.like))
    if (top < enough) return 0
    for (const t of tries) {
      if (t.like < top - 0.06) continue
      const quad = ordered(quadOf(t.m).map((p) => ({ x: p.x / (by * lowBy), y: p.y / (by * lowBy) }))), c = middle(quad), size = far(quad[0], quad[1])
      const f = found.find((o) => far(middle(o.quads[0]), c) < 0.5 * Math.max(size, far(o.quads[0][0], o.quads[0][1])))
      if (!f) { found.push({ quads: [quad], likes: [t.like], like: t.like }); continue }
      if (f.quads.some((q) => q.every((p, k) => far(p, quad[k]) < 0.006 * size))) continue
      f.quads.push(quad); f.likes.push(t.like); f.like = Math.max(f.like, t.like)
    }
    return top
  }

  const sorted = () => found.map(({ quads, likes, like: l }) => ({
    like: l, quads: quads.map((q, i) => ({ q, l: likes[i] })).filter((x) => x.l > l - 0.06).sort((a, b) => b.l - a.l).slice(0, 4).map((x) => x.q),
  })).sort((a, b) => b.like - a.like)

  let printed: Look | null = null
  if (his) {
    const q = his.map((p) => ({ x: p.x * by * lowBy, y: p.y * by * lowBy })) as Quad
    for (const pic of [plain, look(print(low))]) { const m = mapOf(pull(pic.soft(far(q[0], q[1]) / 8), q)); if (m && keep(m, pic, 0.6)) break }
    const close = (q: Quad) => q.every((p, i) => far(p, his[i]) < 0.09 * far(his[0], his[1]))
    return [{ like: 1, quads: [...sorted().flatMap((f) => f.quads).filter(close).slice(0, 3), his] }]
  }
  const low1 = Math.max(low.w, low.h) / 9
  for (const q of [...shapes(g, low1 / lowBy).map((s) => s.map((p) => ({ x: p.x * lowBy, y: p.y * lowBy })) as Quad)]) { const m = mapOf(q); if (m && !keep(m, plain, 0.8)) { printed ??= look(print(low)); keep(m, printed, 0.66) } }
  const left = (l: Look) => (s: number) => l.points(s).all.filter((p) => !found.some((f) => inside(f.quads[0], p.x / (by * lowBy), p.y / (by * lowBy)))).slice(0, 260)
  // One board that fills much of the picture is the one that he means.
  const big = (f: Found) => f.like > 0.95 && area(f.quads[0]) > 0.45 * picture.w * picture.h
  if (found.some(big)) return sorted()
  byCrossings(left(plain), [3.5, 2, 5, 7], low, (m) => keep(m, plain, 0.8))
  printed ??= look(print(low))
  byCrossings(left(printed), [3.5, 2, 5], low, (m) => keep(m, printed!, 0.8))
  return sorted()
}

const inside = (q: Quad, x: number, y: number) => q.every((a, i) => { const b = q[(i + 1) % 4]; return (b.x - a.x) * (y - a.y) - (b.y - a.y) * (x - a.x) > 0 })

/** Looks for a grid in the crossings themselves: a guess from four of them, which then has to hold for many. */
function byCrossings(points: (s: number) => Point[], scales: number[], g: Gray, keep: (m: Map3) => number) {
  let seed = 7
  const random = () => (seed = (seed * 48271) % 2147483647) / 2147483647
  for (const s of scales) {
    const p = points(s), quick = new Spots(p, 24)
    if (p.length < 30) continue
    const near = p.map((a) => p.map((b, i) => ({ i, d: far(a, b) })).sort((a2, b) => a2.d - b.d).slice(1, 10).map((x) => x.i))
    let most = 0
    for (let go = 0; go < 1500; go++) {
      const i = Math.floor(random() * Math.min(p.length, 120)), a = p[i], b = p[near[i][Math.floor(random() * near[i].length)]]
      const ux = b.x - a.x, uy = b.y - a.y, n = Math.hypot(ux, uy)
      if (n < 12) continue
      const c = quick.near(a.x - uy, a.y + ux, 0.3 * n), d = c && quick.near(c.x + ux, c.y + uy, 0.3 * n)
      if (!c || !d) continue
      let m = fit([{ x: 0, y: 0 }, { x: 1, y: 0 }, { x: 0, y: 1 }, { x: 1, y: 1 }], [a, b, c, d])
      let spots: Point[] = []
      // From these four on outwards.
      for (let ring = 1; m && ring <= 7; ring++) {
        const from: Point[] = [], to: Point[] = []
        for (let y = -ring; y <= ring + 1; y++) for (let x = -ring; x <= ring + 1; x++) {
          const q = at(m, x, y)
          if (q.x < 0 || q.y < 0 || q.x >= g.w || q.y >= g.h) continue
          const k = quick.near(q.x, q.y, 0.16 * n)
          if (k) { from.push({ x, y }); to.push(k) }
        }
        spots = from
        if (from.length < 4 + ring) { m = null; break }
        m = fit(from, to)
      }
      if (!m) continue
      const has = new Set(spots.map((q) => q.y * 100 + q.x)), places: { x: number; y: number; n: number }[] = []
      for (let y = -8; y <= 1; y++) for (let x = -8; x <= 1; x++) {
        let k = 0
        for (let j = 1; j < 8; j++) for (let c2 = 1; c2 < 8; c2++) if (has.has((y + j) * 100 + x + c2)) k++
        places.push({ x, y, n: k })
      }
      places.sort((q, r) => r.n - q.n)
      if (places[0].n < 16 || places[0].n < most - 6) continue
      most = Math.max(most, places[0].n)
      let good = 0
      for (const q of places.slice(0, 5)) {
        if (q.n < places[0].n - 3) break
        const quad = square.map((e) => at(m!, e.x + q.x, e.y + q.y)), o = ordered(quad)
        if (!sane(o)) continue
        const t = mapOf(o)
        if (t) good = Math.max(good, keep(t))
      }
      if (good > 0.97) return
    }
  }
}
