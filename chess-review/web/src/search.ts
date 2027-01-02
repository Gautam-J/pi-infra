import { dayOf, monthNames, roster, shownTag, tagOf, type Header, type Tags } from './tags'

/** Small letters without accents, so that "reti" finds "Réti". */
const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

export const wordsOf = (find: string) => fold(find).split(/\s+/).filter(Boolean)

const longMonths = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']

/** Whether a word is in a header, as he reads it or as the PGN writes it. */
function inTag(tags: Tags | undefined, key: Header, word: string): boolean {
  const shown = fold(shownTag(tags, key)), raw = tagOf(tags, key)
  if (!shown) return false
  if (shown.includes(word)) return true
  if (key === 'Result') return raw.includes(word) || (raw === '1/2-1/2' && 'draw'.startsWith(word))
  if (key !== 'Date') return false
  // 2026-01 is the start of a date. In the middle of one, 1-0 would be a result.
  if (/^\d{4}[./-]/.test(word)) return raw.replace(/[/-]/g, '.').startsWith(word.replace(/[/-]/g, '.'))
  const { month } = dayOf(raw)
  return word.length >= monthNames[0].length && month !== '' && fold(longMonths[Number(month) - 1]).startsWith(word)
}

/**
 * Whether every word is in the title or in a header. If so, it gives the headers
 * that were needed for it: the ones with a word that the title does not have.
 */
export function match(name: string, tags: Tags | undefined, words: string[]): Header[] | null {
  const title = fold(name), because = new Set<Header>()
  for (const w of words) {
    if (title.includes(w)) continue
    const keys = roster.filter((k) => inTag(tags, k, w))
    if (!keys.length) return null
    keys.forEach((k) => because.add(k))
  }
  return roster.filter((k) => because.has(k))
}

/** A text in pieces, where every second piece is one that he looked for. */
export function pieces(text: string, words: string[]): string[] {
  const letters = [...text], from: number[] = []
  let plain = ''
  letters.forEach((c, i) => { const f = fold(c); plain += f; for (let n = 0; n < f.length; n++) from.push(i) })
  const hit = new Set<number>()
  for (const w of words) for (let at = plain.indexOf(w); at >= 0; at = plain.indexOf(w, at + 1)) for (let n = 0; n < w.length; n++) hit.add(from[at + n])
  const out = ['']
  letters.forEach((c, i) => { if (hit.has(i) !== (out.length % 2 === 0)) out.push(''); out[out.length - 1] += c })
  return out
}
