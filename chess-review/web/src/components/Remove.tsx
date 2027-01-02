import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '../api'

/** The button that deletes a row of a list, after a second tap. */
export function Remove({ path, name, onDone }: { path: string; name: string; onDone: () => void }) {
  const [sure, setSure] = useState(false)
  const del = useMutation({ mutationFn: () => api(path, undefined, 'DELETE'), onSuccess: onDone })
  return sure
    ? <div className="sure"><button className="quiet danger" disabled={del.isPending} onClick={() => del.mutate()}>Delete</button><button className="quiet" onClick={() => setSure(false)}>Keep</button>{del.error && <small className="warn">{del.error.message}</small>}</div>
    : <button className="icon-button" aria-label={`Delete ${name}`} onClick={() => setSure(true)}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 7h14M10 7V4.500h4V7M7 7l1 13h8l1-13M10.500 11v5M13.500 11v5" /></svg>
      </button>
}
