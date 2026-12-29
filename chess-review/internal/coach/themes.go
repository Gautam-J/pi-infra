// Package coach finds the motif behind each mistake and picks what to
// practise. Its themes carry the names of the Lichess puzzle themes, so a
// weakness leads straight to puzzles about it.
package coach

import (
	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Motif names the idea of a line that wins something for the side to move in
// p, or returns "" when it sees none. mate is the number of moves to mate,
// or 0.
func Motif(p *chess.Position, line []chess.Move, mate int) string {
	if len(line) == 0 {
		return ""
	}
	m := line[0]
	after, err := p.Play(m)
	if err != nil {
		return ""
	}
	if mate > 0 {
		return mateMotif(p, line, mate)
	}
	us, them := p.Turn(), p.Turn().Other()
	taken := p.Captured(m).Kind()
	if m.Promo != chess.None {
		return "promotion"
	}
	// The piece that moved must be able to stay, or the threat is empty.
	stays := true
	for _, r := range after.LegalMoves() {
		if r.To == m.To && after.Exchange(r) > taken.Value() {
			stays = false
		}
	}
	// Taking a loose piece is the point even when the taker then hits two more.
	free := taken > chess.Pawn && p.Exchange(m) >= taken.Value()
	if stays && !free && fork(&after, m.To, them) {
		return "fork"
	}
	if taken != chess.None && p.Exchange(m) >= taken.Value() {
		return "hangingPiece"
	}
	if discovered(p, &after, m, us, them) {
		return "discoveredAttack"
	}
	if stays {
		if t := ray(&after, m.To, them); t != "" {
			return t
		}
		if trapped(&after, us, them) {
			return "trappedPiece"
		}
	}
	if taken != chess.None && len(line) >= 3 {
		if next, err := after.Play(line[1]); err == nil && next.Captured(line[2]) != 0 && line[2].To != m.To && defended(p, m.To, line[2].To) {
			return "capturingDefender"
		}
	}
	return ""
}

func mateMotif(p *chess.Position, line []chess.Move, mate int) string {
	pos := *p
	for _, m := range line {
		next, err := pos.Play(m)
		if err != nil {
			break
		}
		pos = next
	}
	if pos.InCheck() && len(pos.LegalMoves()) == 0 && len(line) > 0 {
		k := pos.KingSquare(pos.Turn())
		home := 0
		if pos.Turn() == chess.Black {
			home = 7
		}
		last := line[len(line)-1].To
		if kind := pos.At(last).Kind(); k.Rank() == home && last.Rank() == home && (kind == chess.Rook || kind == chess.Queen) {
			return "backRankMate"
		}
	}
	switch mate {
	case 1:
		return "mateIn1"
	case 2:
		return "mateIn2"
	case 3:
		return "mateIn3"
	}
	return "mateIn4"
}

// worth is the value of a target; the king is worth more than all.
func worth(k chess.Kind) int {
	if k == chess.King {
		return 100
	}
	return k.Value()
}

// hangs reports whether the color by can win something by taking on s.
func hangs(p *chess.Position, s chess.Square, by chess.Color) bool {
	q := *p
	if q.Turn() != by {
		q = p.Flip()
	}
	for _, m := range q.LegalMoves() {
		if m.To == s && q.Exchange(m) > 0 {
			return true
		}
	}
	return false
}

func fork(p *chess.Position, s chess.Square, them chess.Color) bool {
	attacker := p.At(s).Kind()
	n := 0
	for _, t := range p.Attacks(s) {
		pc := p.At(t)
		if pc == 0 || pc.Color() != them || pc.Kind() == chess.Pawn {
			continue
		}
		if worth(pc.Kind()) > worth(attacker) || pc.Kind() == chess.King || hangs(p, t, them.Other()) {
			n++
		}
	}
	return n >= 2
}

func discovered(before, after *chess.Position, m chess.Move, us, them chess.Color) bool {
	found := false
	before.Pieces(func(s chess.Square, pc chess.Piece) {
		if found || pc.Color() != us || s == m.From {
			return
		}
		switch pc.Kind() {
		case chess.Bishop, chess.Rook, chess.Queen:
		default:
			return
		}
		old := map[chess.Square]bool{}
		opened := false
		for _, t := range before.Attacks(s) {
			old[t] = true
			opened = opened || t == m.From
		}
		if !opened || after.At(s) != pc {
			return
		}
		for _, t := range after.Attacks(s) {
			if q := after.At(t); !old[t] && q != 0 && q.Color() == them && worth(q.Kind()) > worth(pc.Kind()) {
				found = true
			}
		}
	})
	return found
}

// ray looks through the first enemy piece on each line of a slider: a pin
// has the better piece behind, a skewer the better piece in front.
func ray(p *chess.Position, s chess.Square, them chess.Color) string {
	kind := p.At(s).Kind()
	if kind != chess.Bishop && kind != chess.Rook && kind != chess.Queen {
		return ""
	}
	for _, t := range p.Attacks(s) {
		front := p.At(t)
		if front == 0 || front.Color() != them {
			continue
		}
		df, dr := sign(t.File()-s.File()), sign(t.Rank()-s.Rank())
		for f, r := t.File()+df, t.Rank()+dr; f >= 0 && f < 8 && r >= 0 && r < 8; f, r = f+df, r+dr {
			back := p.At(chess.Square(r*8 + f))
			if back == 0 {
				continue
			}
			if back.Color() != them {
				break
			}
			a, b := worth(front.Kind()), worth(back.Kind())
			if a > b && b >= 3 && a > worth(kind) {
				return "skewer"
			}
			if b > a && a >= 3 && b > worth(kind) {
				return "pin"
			}
			break
		}
	}
	return ""
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

// trapped reports whether an enemy piece hangs and has no safe square.
func trapped(p *chess.Position, us, them chess.Color) bool {
	if p.Turn() != them || p.InCheck() {
		return false
	}
	moves := p.LegalMoves()
	found := false
	p.Pieces(func(s chess.Square, pc chess.Piece) {
		if found || pc.Color() != them || pc.Kind() == chess.Pawn || pc.Kind() == chess.King || !hangs(p, s, us) {
			return
		}
		for _, m := range moves {
			if m.From != s {
				continue
			}
			q, _ := p.Play(m)
			if !hangs(&q, m.To, us) || p.Captured(m).Kind().Value() >= pc.Kind().Value() {
				return
			}
		}
		found = true
	})
	return found
}

// defended reports whether the piece on from guards the square to.
func defended(p *chess.Position, from, to chess.Square) bool {
	for _, t := range p.Attacks(from) {
		if t == to {
			return true
		}
	}
	return false
}

func endgame(p *chess.Position) string {
	n := func(k chess.Kind) int { return p.Count(chess.White, k) + p.Count(chess.Black, k) }
	q, r, b, k := n(chess.Queen), n(chess.Rook), n(chess.Bishop), n(chess.Knight)
	switch {
	case q+r+b+k == 0:
		return "pawnEndgame"
	case r > 0 && q+b+k == 0:
		return "rookEndgame"
	case q > 0 && r+b+k == 0:
		return "queenEndgame"
	case b > 0 && q+r+k == 0:
		return "bishopEndgame"
	case k > 0 && q+r+b == 0:
		return "knightEndgame"
	}
	return "endgame"
}

// Mistakes returns the moves of a color that gave something away, each with
// the motif behind it.
func Mistakes(g *chess.Game, res review.Result, me chess.Color) []store.Mistake {
	var out []store.Mistake
	pos := g.Start
	for i, m := range res.Moves {
		p := pos
		pos = g.Moves[i].After
		if p.Turn() != me {
			continue
		}
		switch m.Label {
		case review.Inaccuracy, review.Mistake, review.Blunder, review.Miss:
		default:
			continue
		}
		phase := "middlegame"
		for _, ph := range res.Phases {
			if i+1 >= ph.FromPly && i+1 <= ph.ToPly {
				phase = ph.Name
			}
		}
		best := parse(&p, m.Line)
		reply := parse(&pos, m.Reply)
		theme, side := "", "missed"
		// What he let happen comes first: it is why the move is bad.
		if review.Swing(&pos, reply, me) <= -1 || mateFor(m.Eval, me.Other()) > 0 {
			if t := Motif(&pos, reply, mateFor(m.Eval, me.Other())); t != "" {
				theme, side = t, "allowed"
			}
		}
		if theme == "" && (review.Swing(&p, best, me) >= 1 || mateFor(m.BestEval, me) > 0) {
			theme = Motif(&p, best, mateFor(m.BestEval, me))
		}
		if theme == "" {
			side = "missed"
			theme = phase
			if phase == "endgame" {
				theme = endgame(&p)
			}
		}
		out = append(out, store.Mistake{Ply: i + 1, Label: string(m.Label), Theme: theme, Side: side, Phase: phase, Loss: m.Loss,
			// One clear answer, and a game that was still on.
			Drill: m.SecondLoss >= 5 && m.BestEval.WinFor(me) >= 15})
	}
	return out
}

func mateFor(e review.Eval, c chess.Color) int {
	switch {
	case !e.IsMate:
		return 0
	case e.Mate > 0 && c == chess.White:
		return e.Mate
	case e.Mate < 0 && c == chess.Black:
		return -e.Mate
	}
	return 0
}

func parse(p *chess.Position, line []string) []chess.Move {
	pos := *p
	var out []chess.Move
	for _, san := range line {
		m, err := pos.ParseSAN(san)
		if err != nil {
			break
		}
		out = append(out, m)
		pos, _ = pos.Play(m)
	}
	return out
}
