/**
 * Runs the small models of fenshot. They are three layers of pictures and two of
 * numbers each, so this is all it takes, without a library of 15 MB for it.
 * The files are as fenshot has them, in the format ONNX.
 */
import type { Model } from './read'

/** The weights in an ONNX file, by name. It reads only what these models have. */
export function weights(file: Uint8Array): Map<string, Float32Array> {
  const found = new Map<string, Float32Array>()
  for (const [field, graph] of fields(file)) {
    if (field !== 7) continue
    for (const [inner, tensor] of fields(graph)) {
      if (inner !== 5) continue
      let name = '', type = 0, raw: Uint8Array | null = null
      for (const [k, bytes, n] of fields(tensor)) {
        if (k === 2) type = n
        if (k === 8) name = new TextDecoder().decode(bytes)
        if (k === 9) raw = bytes
      }
      if (type === 1 && raw) found.set(name, new Float32Array(raw.slice().buffer))
    }
  }
  return found
}

/** The fields of a protobuf message: number, bytes, and the value of a plain number. */
function* fields(b: Uint8Array): Generator<[number, Uint8Array, number]> {
  let i = 0
  const int = () => { let v = 0, by = 1; for (;;) { const x = b[i++]; v += (x & 127) * by; by *= 128; if (x < 128) return v } }
  while (i < b.length) {
    const key = int(), kind = key & 7
    let n = 0, size = 0
    if (kind === 0) n = int()
    else size = kind === 2 ? int() : kind === 5 ? 4 : 8
    yield [key >>> 3, b.subarray(i, i + size), n]
    i += size
  }
}

/** One layer: 3 by 3 around each pixel, nothing below zero, then the largest of each 2 by 2. */
function layer(from: Float32Array, size: number, w: Float32Array, bias: Float32Array): Float32Array {
  const outs = bias.length, ins = w.length / 9 / outs, half = size / 2, edge = size + 2
  // A border of zeros, so that no pixel needs a question.
  const wide = new Float32Array(ins * edge * edge), used: boolean[] = []
  for (let c = 0; c < ins; c++) {
    let any = false
    for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) { const v = from[(c * size + y) * size + x]; if (v) { any = true; wide[(c * edge + y + 1) * edge + x + 1] = v } }
    used.push(any)
  }
  const sum = new Float32Array(size * size), to = new Float32Array(outs * half * half)
  for (let o = 0; o < outs; o++) {
    sum.fill(bias[o])
    for (let c = 0; c < ins; c++) {
      if (!used[c]) continue
      const k = (o * ins + c) * 9, a = w[k], b = w[k + 1], d = w[k + 2], e = w[k + 3], f = w[k + 4], g = w[k + 5], h = w[k + 6], i = w[k + 7], j = w[k + 8]
      for (let y = 0; y < size; y++) {
        let p = (c * edge + y) * edge, s = y * size
        for (const end = s + size; s < end; s++, p++) {
          sum[s] += a * wide[p] + b * wide[p + 1] + d * wide[p + 2] + e * wide[p + edge] + f * wide[p + edge + 1] + g * wide[p + edge + 2] + h * wide[p + 2 * edge] + i * wide[p + 2 * edge + 1] + j * wide[p + 2 * edge + 2]
        }
      }
    }
    for (let y = 0; y < half; y++) for (let x = 0; x < half; x++) { const p = 2 * (y * size + x); to[(o * half + y) * half + x] = Math.max(0, sum[p], sum[p + 1], sum[p + size], sum[p + size + 1]) }
  }
  return to
}

function full(from: Float32Array, w: Float32Array, bias: Float32Array): Float32Array {
  return bias.map((b, o) => { let s = b; for (let i = 0, k = o * from.length; i < from.length; i++, k++) s += w[k] * from[i]; return s })
}

/** How likely each of the 13 answers is for one square of 32 by 32 pixels. */
function look(square: Float32Array, w: Map<string, Float32Array>): Float32Array {
  const get = (n: string) => [w.get(`net.${n}.weight`)!, w.get(`net.${n}.bias`)!] as const
  let v = layer(square, 32, ...get('conv1'))
  v = layer(v, 16, ...get('conv2'))
  v = layer(v, 8, ...get('conv3'))
  v = full(full(v, ...get('fc1')).map((x) => Math.max(0, x)), ...get('fc2'))
  const top = Math.max(...v), e = v.map((x) => Math.exp(x - top)), all = e.reduce((a, b) => a + b, 0)
  return e.map((x) => x / all)
}

export function model(file: Uint8Array): Model {
  const w = weights(file)
  return async (tiles) => {
    const out = new Float32Array(64 * 13)
    for (let i = 0; i < 64; i++) out.set(look(tiles.subarray(i * 1024, (i + 1) * 1024), w), i * 13)
    return out
  }
}
