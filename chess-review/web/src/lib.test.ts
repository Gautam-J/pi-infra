import { describe, expect, it } from 'vitest'
import { clock, evalText, material, moveNumber, outcome, resultText, spent } from './lib'
import { soundOf } from './sound'

describe('evalText', () => {
  it.each([
    [{ cp: 140 }, 60, '+1.4'], [{ cp: -34 }, 40, '-0.3'], [{ cp: 3 }, 50, '0.0'], [{ cp: -4 }, 50, '0.0'],
    [{ cp: 1240 }, 97, '+12'], [{ mate: 3 }, 97, 'M3'], [{ mate: -2 }, 2, '-M2'], [{ mate: 0 }, 2.5, '0-1'], [{}, null, ''],
  ])('%o is %s', (e, win, want) => expect(evalText(e, win as number | null)).toBe(want))
})

it('writes clocks and durations', () => {
  expect([clock(598500), clock(3661000), spent(2300), spent(45000), spent(95000)]).toEqual(['9:58', '1:01:01', '2.3s', '45s', '1m 35s'])
})

it('counts moves from a position with Black to move', () => {
  expect([moveNumber(0, false), moveNumber(1, false), moveNumber(0, true), moveNumber(1, true)]).toEqual([
    { n: 1, white: true }, { n: 1, white: false }, { n: 1, white: false }, { n: 2, white: true }])
})

it('names results from his side', () => {
  expect(outcome({ result: '0-1', myColor: 'black' })).toBe('win')
  expect(resultText({ result: '1-0', myColor: 'black', endedBy: 'time' })).toBe('You lost on time')
  expect(resultText({ result: '1-0', myColor: null, endedBy: 'mate' })).toBe('White won by checkmate')
})

it('counts what a side is ahead by', () => {
  // White has a rook for a bishop and a pawn.
  const fen = '4k3/pp3b2/8/8/8/8/P6R/4K3 b - - 0 1'
  expect(material(fen, 'white')).toEqual({ ahead: ['r'], points: 1 })
  expect(material(fen, 'black')).toEqual({ ahead: ['b', 'p'], points: -1 })
})

it('gives each move its sound', () => {
  expect(['e4', 'Nxe5', 'O-O', 'O-O-O+', 'Bb5+', 'exd8=Q+', 'Qxf7#'].map(soundOf)).toEqual(
    ['move', 'capture', 'castle', 'check', 'check', 'promote', 'end'])
})
