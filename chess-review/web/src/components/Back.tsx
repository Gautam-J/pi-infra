import { useNavigate } from 'react-router'

/** Goes back inside the app, or to the games when it was opened by a link. */
export function Back({ to = '/' }: { to?: string }) {
  const go = useNavigate()
  return (
    <button className="back" aria-label="Back" onClick={() => (window.history.state?.idx > 0 ? go(-1) : go(to))}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
    </button>
  )
}
