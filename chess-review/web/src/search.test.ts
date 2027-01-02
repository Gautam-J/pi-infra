import { expect, it } from 'vitest'
import { match, pieces, wordsOf } from './search'

const tags = { Event: 'Ghent - Terneuzen', Site: '?', Date: '1929.01.10', Round: '3', White: 'Réti, Richard', Black: 'Delvaux', Result: '1/2-1/2', Link: 'https://x.y/secret' }
const find = (s: string, name = 'My favorite', t: Record<string, string> = tags) => match(name, t, wordsOf(s))

it('finds an analysis by its title and its headers, and says why', () => {
  expect(['FAVOR', 'reti', 'delv favorite', 'terneuzen 1929', 'round', ''].map((s) => find(s))).toEqual([[], ['White'], ['Black'], ['Event', 'Date'], null, []])
  // Each word must be somewhere.
  expect([find('reti lasker'), find('secret'), find('?'), find('colle', 'Colle', {}), match('Colle', undefined, ['x'])]).toEqual([null, null, null, [], null])
})

it('finds dates and results in the ways he writes them', () => {
  expect(['1929', 'jan', 'January', '10 jan 1929', '1929-01', '1929.01.10', '1929/01/10'].map((s) => find(s))).toEqual(Array(7).fill(['Date']))
  expect(['1929-02', 'february'].map((s) => find(s))).toEqual([null, null])
  expect(['½-½', '1/2-1/2', 'draw'].map((s) => find(s))).toEqual(Array(3).fill(['Result']))
  // The result 1-0 is not the middle of a date.
  expect([find('1-0'), find('1-0', 'x', { Date: '2026-01-01', Result: '1-0' }), find('0-1', 'x', { Date: '2026-10-10', Result: '1-0' })]).toEqual([null, ['Result'], null])
})

it('marks what he looked for', () => {
  expect(pieces('Réti, Richard', wordsOf('reti RICH'))).toEqual(['', 'Réti', ', ', 'Rich', 'ard'])
  expect(pieces('abc', [])).toEqual(['abc'])
  expect(pieces('banana', ['ana'])).toEqual(['b', 'anana'])
})
