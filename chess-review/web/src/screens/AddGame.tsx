import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { api } from '../api'
import { queued } from './Analyses'

export function AddGame() {
  const [pgn, setPgn] = useState('')
  const go = useNavigate()
  const client = useQueryClient()
  const add = useMutation({
    mutationFn: () => api<{ ids: number[]; mine: number }>('/api/games', { pgn }),
    onSuccess: (r) => {
      client.invalidateQueries()
      if (r.ids.length === 1) go(`/games/${r.ids[0]}`)
      else if (r.mine === r.ids.length) go('/')
      else if (!r.mine) go('/analysis?list=reviewed')
      else setPgn('') // and a line says where they went
    },
  })
  return (
    <div className="page narrow">
      <header className="top"><h1>Add a game</h1></header>
      <p className="lead">Paste a PGN, or open a .pgn file. It goes to the front of the review queue. A game between others goes to the Analysis tab, after yours.</p>
      <form onSubmit={(e) => { e.preventDefault(); add.mutate() }}>
        <textarea value={pgn} onChange={(e) => setPgn(e.target.value)} rows={12} spellCheck={false} autoCapitalize="off" autoCorrect="off"
          aria-label="PGN" placeholder={'[White "..."]\n[Black "..."]\n\n1. e4 e5 2. Nf3 ...'} />
        {add.data && <p className="lead" role="status">{queued(add.data)}</p>}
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
