import type { LabelName } from './api'

interface Meta { name: string; color: string; glyph: string; article: string }

/** Each glyph is drawn in a 24 by 24 box, dark on the colored disc. */
export const labels: Record<LabelName, Meta> = {
  brilliant: { name: 'Brilliant', article: 'is brilliant', color: '#4fb8b0', glyph: '<path d="M7.2 5.5h3.2l-.6 8H7.8zM13.6 5.5h3.2l-.6 8h-2z"/><circle cx="8.8" cy="16.9" r="1.6"/><circle cx="15.2" cy="16.9" r="1.6"/>' },
  great: { name: 'Great', article: 'is a great move', color: '#7da6d9', glyph: '<path d="M10.2 5h3.6l-.7 8.7h-2.2z"/><circle cx="12" cy="17.2" r="1.8"/>' },
  best: { name: 'Best', article: 'is best', color: '#a9b665', glyph: '<path d="M12 4.8l2.1 4.6 5 .6-3.7 3.4 1 4.9L12 15.8l-4.4 2.5 1-4.9L4.900 10l5-.6z"/>' },
  excellent: { name: 'Excellent', article: 'is excellent', color: '#93ad72', glyph: '<path d="M4.600 12.300l3.300 3.300 6-7M11.300 15.200l.5.5 6.900-7.600" fill="none" stroke="#1d2021" stroke-width="2.300" stroke-linecap="round" stroke-linejoin="round"/>' },
  good: { name: 'Good', article: 'is good', color: '#8a9a7b', glyph: '<path d="M6.500 12.400l3.700 3.700 7.300-8.200" fill="none" stroke="#1d2021" stroke-width="2.600" stroke-linecap="round" stroke-linejoin="round"/>' },
  book: { name: 'Book', article: 'is a book move', color: '#b89a75', glyph: '<path d="M11.300 7.600C9.700 6.500 7.600 6.200 5.500 6.500v9.600c2.100-.3 4.200 0 5.800 1.100zM12.700 7.600c1.600-1.100 3.700-1.400 5.800-1.100v9.600c-2.100-.3-4.200 0-5.800 1.100z"/>' },
  forced: { name: 'Forced', article: 'is forced', color: '#928374', glyph: '<path d="M6 12h10M12.500 8l4 4-4 4" fill="none" stroke="#1d2021" stroke-width="2.400" stroke-linecap="round" stroke-linejoin="round"/>' },
  inaccuracy: { name: 'Inaccuracy', article: 'is an inaccuracy', color: '#d8a657', glyph: '<path d="M5.600 9.200a3 3 0 1 1 4.500 2.600c-1 .6-1.500 1.100-1.500 2.200" fill="none" stroke="#1d2021" stroke-width="2.100" stroke-linecap="round"/><circle cx="8.600" cy="17.300" r="1.400"/><path d="M14.600 5.600h3l-.6 8.300h-1.800z"/><circle cx="16.100" cy="17.300" r="1.400"/>' },
  mistake: { name: 'Mistake', article: 'is a mistake', color: '#e78a4e', glyph: '<path d="M8.500 9.300a3.500 3.500 0 1 1 5.200 3c-1.200.7-1.700 1.200-1.700 2.300" fill="none" stroke="#1d2021" stroke-width="2.500" stroke-linecap="round"/><circle cx="12" cy="17.900" r="1.600"/>' },
  miss: { name: 'Miss', article: 'is a miss', color: '#d3869b', glyph: '<path d="M8 8l8 8M16 8l-8 8" stroke="#1d2021" stroke-width="2.800" stroke-linecap="round"/>' },
  blunder: { name: 'Blunder', article: 'is a blunder', color: '#ea6962', glyph: '<path d="M5.200 9.200a2.900 2.900 0 1 1 4.300 2.600c-1 .6-1.400 1-1.400 2.200M13.200 9.200a2.900 2.900 0 1 1 4.300 2.600c-1 .6-1.400 1-1.400 2.200" fill="none" stroke="#1d2021" stroke-width="2.100" stroke-linecap="round"/><circle cx="8.100" cy="17.300" r="1.400"/><circle cx="16.100" cy="17.300" r="1.400"/>' },
}

export const labelOrder = Object.keys(labels) as LabelName[]

const disc = (l: LabelName) => `<circle cx="12" cy="12" r="11" fill="${labels[l].color}"/><g fill="#1d2021">${labels[l].glyph}</g>`

export function Badge({ label, size = 20 }: { label: LabelName; size?: number }) {
  return (
    <svg className="badge" width={size} height={size} viewBox="0 0 24 24" role="img" aria-label={labels[label].name}
      dangerouslySetInnerHTML={{ __html: disc(label) }} />
  )
}

/** The marks that he gives a move himself, as PGN has them. */
export const glyphs: { glyph: string; name: string; badge: LabelName | 'interesting'; color: string }[] = [
  { glyph: '!!', name: 'Brilliant move', badge: 'brilliant', color: labels.brilliant.color },
  { glyph: '!', name: 'Good move', badge: 'great', color: labels.great.color },
  { glyph: '!?', name: 'Interesting move', badge: 'interesting', color: '#b48ead' },
  { glyph: '?!', name: 'Dubious move', badge: 'inaccuracy', color: labels.inaccuracy.color },
  { glyph: '?', name: 'Mistake', badge: 'mistake', color: labels.mistake.color },
  { glyph: '??', name: 'Blunder', badge: 'blunder', color: labels.blunder.color },
]

const interesting = `<circle cx="12" cy="12" r="11" fill="#b48ead"/><g fill="#1d2021"><path d="M6.200 5.600h3l-.6 8.300H6.800z"/><circle cx="7.700" cy="17.300" r="1.400"/><path d="M12.200 9.200a3 3 0 1 1 4.500 2.600c-1 .6-1.500 1.100-1.500 2.200" fill="none" stroke="#1d2021" stroke-width="2.100" stroke-linecap="round"/><circle cx="15.200" cy="17.300" r="1.400"/></g>`

/** The badge in the corner of a square, in the 100 by 100 box of the board. */
export const badgeOnSquare = (l: LabelName | 'interesting', rightEdge: boolean, topEdge: boolean) =>
  `<g transform="translate(${rightEdge ? 47 : 62} ${topEdge ? 1 : -14}) scale(2.15)"><circle cx="12" cy="13" r="11.600" fill="#1d2021" opacity=".35"/>${l === 'interesting' ? interesting : disc(l)}</g>`
