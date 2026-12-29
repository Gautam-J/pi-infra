import { useSyncExternalStore } from 'react'

/**
 * The sounds of the board, made here from noise and tones: a wooden knock for
 * a move, and small signs on top for a capture, a check and so on. There is
 * no sound file.
 */
export type Sound = 'move' | 'capture' | 'castle' | 'check' | 'promote' | 'end' | 'solved' | 'wrong'

/** The sound of a move, from its notation. */
export function soundOf(san: string): Sound {
  if (san.endsWith('#')) return 'end'
  if (san.includes('=')) return 'promote'
  if (san.endsWith('+')) return 'check'
  if (san.startsWith('O-O')) return 'castle'
  return san.includes('x') ? 'capture' : 'move'
}

let noise: AudioBuffer | null = null
function noiseOf(ctx: BaseAudioContext): AudioBuffer {
  if (noise?.sampleRate === ctx.sampleRate) return noise
  noise = ctx.createBuffer(1, Math.floor(ctx.sampleRate * 0.1), ctx.sampleRate)
  const data = noise.getChannelData(0)
  for (let i = 0; i < data.length; i++) data[i] = Math.random() * 2 - 1
  return noise
}

/** A gain that jumps up and dies away within a time. */
function fall(ctx: BaseAudioContext, out: AudioNode, at: number, level: number, length: number, attack = 0.002) {
  const g = ctx.createGain()
  g.gain.setValueAtTime(0.0001, at)
  g.gain.exponentialRampToValueAtTime(level, at + attack)
  g.gain.exponentialRampToValueAtTime(0.0001, at + attack + length)
  g.connect(out)
  return g
}

function knock(ctx: BaseAudioContext, out: AudioNode, at: number, pitch: number, level: number, bright = 1500) {
  const hit = ctx.createBufferSource()
  hit.buffer = noiseOf(ctx)
  const band = ctx.createBiquadFilter()
  band.type = 'bandpass'
  band.frequency.value = bright
  band.Q.value = 0.9
  hit.connect(band).connect(fall(ctx, out, at, level * 0.9, 0.035))
  hit.start(at)
  hit.stop(at + 0.09)
  const body = ctx.createOscillator()
  body.frequency.setValueAtTime(pitch, at)
  body.frequency.exponentialRampToValueAtTime(pitch * 0.55, at + 0.07)
  body.connect(fall(ctx, out, at, level * 0.75, 0.085))
  body.start(at)
  body.stop(at + 0.12)
}

function tone(ctx: BaseAudioContext, out: AudioNode, at: number, pitch: number, level: number, length: number, type: OscillatorType = 'sine') {
  const o = ctx.createOscillator()
  o.type = type
  o.frequency.value = pitch
  o.connect(fall(ctx, out, at, level, length, 0.006))
  o.start(at)
  o.stop(at + length + 0.05)
}

/** Puts a sound on a context. It works on an offline one too, for the tests. */
export function render(ctx: BaseAudioContext, out: AudioNode, sound: Sound, at: number) {
  switch (sound) {
    case 'move':
      knock(ctx, out, at, 210, 0.5)
      break
    case 'capture':
      knock(ctx, out, at, 320, 0.5, 3200)
      knock(ctx, out, at + 0.045, 190, 0.55, 1900)
      break
    case 'castle':
      knock(ctx, out, at, 210, 0.45)
      knock(ctx, out, at + 0.13, 180, 0.5)
      break
    case 'check':
      knock(ctx, out, at, 210, 0.5)
      tone(ctx, out, at + 0.03, 880, 0.16, 0.16, 'triangle')
      break
    case 'promote':
      knock(ctx, out, at, 210, 0.45)
      ;[523, 659, 784].forEach((p, i) => tone(ctx, out, at + 0.06 + i * 0.07, p, 0.15, 0.2, 'triangle'))
      break
    case 'end':
      knock(ctx, out, at, 170, 0.5)
      ;[196, 294, 392, 494].forEach((p, i) => tone(ctx, out, at + 0.07 + i * 0.025, p, 0.11, 0.7, 'triangle'))
      break
    case 'solved':
      ;[659, 988].forEach((p, i) => tone(ctx, out, at + i * 0.09, p, 0.16, 0.22, 'triangle'))
      break
    case 'wrong':
      tone(ctx, out, at, 175, 0.26, 0.16, 'triangle')
      tone(ctx, out, at + 0.09, 139, 0.24, 0.2, 'triangle')
      break
  }
}

const key = 'chess-sound'
const read = () => { try { return localStorage.getItem(key) !== 'off' } catch { return true } }
let on = read()
const listeners = new Set<() => void>()

export function setSound(value: boolean) {
  on = value
  try { localStorage.setItem(key, value ? 'on' : 'off') } catch { /* it lasts until the page closes */ }
  listeners.forEach((l) => l())
  wake()
}

export const useSoundOn = () => useSyncExternalStore((l) => { listeners.add(l); return () => listeners.delete(l) }, () => on)

let ctx: AudioContext | null = null
let master: AudioNode | null = null

function wake() {
  if (!on) return
  if (!ctx) {
    ctx = new AudioContext()
    const g = ctx.createGain()
    g.gain.value = 1.2
    g.connect(ctx.destination)
    master = g
    // Plays along with music on an iPhone instead of stopping it.
    const session = (navigator as { audioSession?: { type: string } }).audioSession
    if (session) session.type = 'ambient'
  }
  // An iPhone stops the context after a call or in the background.
  if (ctx.state !== 'running') void ctx.resume().catch(() => {})
}

/** Browsers allow sound only after a tap or a key: each one wakes it. */
export function listenForTaps() {
  for (const e of ['touchend', 'mousedown', 'click', 'keydown']) document.addEventListener(e, wake, { capture: true, passive: true })
}

export function play(sound: Sound, delay = 0) {
  if (!on || !ctx || !master || document.hidden) return
  render(ctx, master, sound, ctx.currentTime + 0.005 + delay)
}

/** The sound of a move, and the end of the game after its last one. */
export function playMove(san: string, last = false) {
  const s = soundOf(san)
  play(s)
  if (last && s !== 'end') play('end', 0.12)
}
