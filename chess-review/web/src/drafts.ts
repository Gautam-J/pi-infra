import type { Doc } from './tree'

/**
 * What he changed and did not save, kept in this browser: a phone closes a
 * page in the background without asking. 'new' is the analysis that has no
 * place among the saved ones yet.
 */
export interface Draft { name: string; doc: Doc; version: number }

const prefix = 'chess-analysis:'
const memory = new Map<string, string>()

export function readDraft(id: string): Draft | null {
  try {
    const t = localStorage.getItem(prefix + id) ?? memory.get(id)
    return t ? JSON.parse(t) as Draft : null
  } catch { return null }
}

export function writeDraft(id: string, d: Draft) {
  const t = JSON.stringify(d)
  memory.set(id, t)
  try { localStorage.setItem(prefix + id, t) } catch { /* it lasts until the page closes */ }
}

export function dropDraft(id: string) {
  memory.delete(id)
  try { localStorage.removeItem(prefix + id) } catch { /* nothing is there */ }
}
