import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { api } from '../api'

export function AddGame() {
  const [pgn, setPgn] = useState('')
  const go = useNavigate()
  const client = useQueryClient()
  const add = useMutation({
    mutationFn: () => api<{ ids: number[]; added: number }>('/api/games', { pgn }),
    onSuccess: (r) => {
      client.invalidateQueries()
      go(r.ids.length === 1 ? `/games/${r.ids[0]}` : '/')
    },
  })
  return (
    <div className="page narrow">
      <header className="top"><h1>Add a game</h1></header>
      <p className="lead">Paste a PGN, or open a .pgn file. It goes to the front of the review queue.</p>
      <form onSubmit={(e) => { e.preventDefault(); add.mutate() }}>
        <textarea value={pgn} onChange={(e) => setPgn(e.target.value)} rows={12} spellCheck={false} autoCapitalize="off" autoCorrect="off"
          aria-label="PGN" placeholder={'[White "..."]\n[Black "..."]\n\n1. e4 e5 2. Nf3 ...'} />
        {add.error && <p className="warn" role="alert">{add.error.message}</p>}
        <div className="row">
          <button className="primary" disabled={!pgn.trim() || add.isPending}>{add.isPending ? 'Adding' : 'Review it'}</button>
          <label className="quiet button">Open a file
            <input type="file" accept=".pgn,text/plain,application/x-chess-pgn" hidden
              onChange={async (e) => { const f = e.target.files?.[0]; if (f) setPgn(await f.text()) }} />
          </label>
        </div>
      </form>
    </div>
  )
}
