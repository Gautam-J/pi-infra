import { useEffect, useRef, useState } from 'react'
import { dateTag, dayOf, daysIn, monthNames, roster, shownTag, tagOf, type Header, type Tags } from '../tags'

/** All seven headers, above the moves. */
export function GameDetails({ tags, onEdit }: { tags?: Tags; onEdit: () => void }) {
  const any = roster.some((k) => tagOf(tags, k))
  return (
    <div className="details">
      {any && (
        <dl>{(['White', 'Black', 'Result', 'Event', 'Site', 'Date', 'Round'] as const).map((k) => (
          <div key={k}><dt>{k}</dt> <dd className={shownTag(tags, k) ? '' : 'unknown'}>{shownTag(tags, k) || '?'}</dd></div>
        ))}</dl>
      )}
      <button className="link" onClick={onEdit}>{any ? 'Change the details' : 'Add the players, event and date'}</button>
    </div>
  )
}

const texts: { key: Header; hint?: string }[] = [{ key: 'White' }, { key: 'Black' }, { key: 'Event' }, { key: 'Site', hint: 'City or website' }]
const results = [['*', 'None'], ['1-0', '1-0'], ['0-1', '0-1'], ['1/2-1/2', '½-½']]

/** The form for the headers. onDone gets only what he changed. */
export function EditDetails({ tags, onDone, onClose }: { tags?: Tags; onDone: (changes: Partial<Record<Header, string>>) => void; onClose: () => void }) {
  const box = useRef<HTMLDialogElement>(null)
  const [first] = useState(() => Object.fromEntries(roster.map((k) => [k, tagOf(tags, k)])) as Record<Header, string>)
  const [form, setForm] = useState(first)
  const [day, setDay] = useState(() => dayOf(first.Date))
  useEffect(() => { box.current?.showModal() }, [])
  const set = (k: Header, v: string) => setForm((f) => ({ ...f, [k]: v }))
  const date = dateTag(day)
  const badYear = day.year !== '' && !/^[12]\d{3}$/.test(day.year)
  const done = () => {
    if (badYear) return
    const now = { ...form, Date: date === dateTag(dayOf(first.Date)) ? first.Date : date }
    onDone(Object.fromEntries(roster.filter((k) => now[k].trim() !== first[k]).map((k) => [k, now[k]])))
  }
  return (
    <dialog ref={box} className="edit-details" aria-label="Game details" onClose={onClose} onClick={(e) => { if (e.target === box.current) onClose() }}>
      <form onSubmit={(e) => { e.preventDefault(); done() }}>
        <h2>Game details</h2>
        {texts.map(({ key, hint }) => (
          <label key={key}>{key}<input value={form[key]} onChange={(e) => set(key, e.target.value)} placeholder={hint} maxLength={200} autoComplete="off" /></label>
        ))}
        <div className="fields day" role="group" aria-label="Date"><span aria-hidden="true">Date</span>
          <input aria-label="Year" inputMode="numeric" maxLength={4} placeholder="Year" autoComplete="off" value={day.year} onChange={(e) => setDay({ ...day, year: e.target.value.replace(/\D/g, '') })} />
          <select aria-label="Month" value={day.month} disabled={!day.year} onChange={(e) => {
            const month = e.target.value
            setDay({ ...day, month, day: month && Number(day.day) <= daysIn(day.year, month) ? day.day : '' })
          }}>
            <option value="">Month</option>{monthNames.map((m, i) => <option key={m} value={i + 1}>{m}</option>)}
          </select>
          <select aria-label="Day" value={day.day} disabled={!day.year || !day.month} onChange={(e) => setDay({ ...day, day: e.target.value })}>
            <option value="">Day</option>{Array.from({ length: day.month ? daysIn(day.year, day.month) : 0 }, (_, i) => <option key={i} value={i + 1}>{i + 1}</option>)}
          </select>
        </div>
        {badYear && <p className="warn">Write the year with four digits.</p>}
        <label>Round<input value={form.Round} onChange={(e) => set('Round', e.target.value)} maxLength={40} autoComplete="off" /></label>
        <div className="fields result-pick" role="group" aria-label="Result"><span aria-hidden="true">Result</span>
          {results.map(([v, text]) => (
            <button key={v} type="button" aria-pressed={(form.Result || '*') === v} onClick={() => set('Result', v === '*' && !first.Result ? '' : v)}>{text}</button>
          ))}
        </div>
        <div className="row">
          <button className="primary" disabled={badYear}>Done</button>
          <button type="button" className="quiet" onClick={onClose}>Cancel</button>
        </div>
      </form>
    </dialog>
  )
}
