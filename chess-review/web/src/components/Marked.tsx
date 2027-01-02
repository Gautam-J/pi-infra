import { pieces } from '../search'

/** A text with the words of a search in color. */
export function Marked({ text, words }: { text: string; words: string[] }) {
  return pieces(text, words).map((s, i) => (i % 2 ? <mark key={i}>{s}</mark> : s))
}
