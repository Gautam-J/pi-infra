/** The headers of a PGN by name. */
export type Tags = Record<string, string>

/** The seven headers that every PGN has, in the order of the standard. */
export const roster = ['Event', 'Site', 'Date', 'Round', 'White', 'Black', 'Result'] as const
export type Header = typeof roster[number]

/** The headers at the top of a PGN. */
export function tagsOf(pgn: string): Tags {
  const out: Tags = {}
  for (const line of pgn.split('\n')) {
    const m = line.match(/^\s*\[\s*(\w+)\s+"((?:[^"\\]|\\.)*)"\s*\]\s*$/)
    if (m) out[m[1]] = m[2].replace(/\\(["\\])/g, '$1')
    else if (line.trim()) break
  }
  return out
}

/** What a header says; a PGN writes ? for what nobody knows. */
export function tagOf(tags: Tags | undefined, key: string): string {
  const v = (tags?.[key] ?? '').trim()
  return /^[?.\-*]*$/.test(v) ? '' : v
}

const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

export interface Day { year: string; month: string; day: string }

/** A date of a PGN, such as 1929.??.??, in its parts. What is unknown is empty. */
export function dayOf(date: string): Day {
  const m = date.trim().match(/^(\d{4})(?:[./-](\d{1,2}|\?+))?(?:[./-](\d{1,2}|\?+))?$/)
  const part = (v: string | undefined, most: number) => (Number(v) >= 1 && Number(v) <= most ? String(Number(v)) : '')
  const month = part(m?.[2], 12)
  return { year: m?.[1] ?? '', month, day: month && part(m?.[3], 31) }
}

export const dateTag = (d: Day) => (d.year ? [d.year, d.month.padStart(2, '0') || '??', d.month && d.day ? d.day.padStart(2, '0') : '??'].join('.').replace('.00', '.??') : '')

/** A header as he reads it. */
export function shownTag(tags: Tags | undefined, key: Header): string {
  const v = tagOf(tags, key)
  if (key === 'Result') return v === '1/2-1/2' ? '½-½' : v
  if (key !== 'Date') return v
  const d = dayOf(v)
  return d.year ? [d.day, d.month && months[Number(d.month) - 1], d.year].filter(Boolean).join(' ') : v
}

export const monthNames = months

/** The days of a month; a leap year when the year is not known. */
export const daysIn = (year: string, month: string) => new Date(Date.UTC(Number(year) || 2000, Number(month), 0)).getUTCDate()

/** The tags with some headers changed. All others stay, and an empty one goes away. */
export function withTags(tags: Tags | undefined, changes: Partial<Record<Header, string>>): Tags | undefined {
  const out = { ...tags }
  for (const [k, v] of Object.entries(changes)) {
    if (v.trim()) out[k] = v.trim()
    else delete out[k]
  }
  return Object.keys(out).length ? out : undefined
}

/** The name that an analysis gets from its players, as the server makes it. */
export function nameFrom(tags: Tags | undefined): string {
  const white = tagOf(tags, 'White'), black = tagOf(tags, 'Black'), { year } = dayOf(tagOf(tags, 'Date'))
  return white || black ? `${white || 'White'} vs ${black || 'Black'}${year && `, ${year}`}` : ''
}
