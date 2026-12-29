package review

import (
	"fmt"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/openings"
)

// numbered writes a move with its number: 12. Nf3 or 12... Nf6. ply counts
// from 0.
func (in *Input) numbered(ply int, san string) string {
	first := 0
	if in.Game.Start.Turn() == chess.Black {
		first = 1
	}
	n := (ply+first)/2 + 1
	if (ply+first)%2 == 0 {
		return fmt.Sprintf("%d. %s", n, san)
	}
	return fmt.Sprintf("%d... %s", n, san)
}

// material names an amount of material in pawns.
func material(n int) string {
	switch {
	case n <= 1:
		return "a pawn"
	case n == 2:
		return "two pawns' worth of material"
	case n <= 4:
		return "a piece"
	case n <= 6:
		return "a rook's worth of material"
	case n <= 8:
		return "a lot of material"
	}
	return "a queen's worth of material"
}

// Swing plays a line until nothing hangs and returns how the material of a
// color changed against the other's, in pawns.
func Swing(p *chess.Position, line []chess.Move, c chess.Color) int {
	balance := func(q *chess.Position) int { return q.Material(c) - q.Material(c.Other()) }
	pos, start, last := *p, balance(p), 0
	for i, m := range line {
		if i == 8 {
			break
		}
		next, err := pos.Play(m)
		if err != nil {
			break
		}
		pos = next
		if _, hangs := pos.BestCapture(); hangs == 0 && i > 0 {
			last = balance(&pos) - start
			if last != 0 {
				return last
			}
		}
	}
	return last
}

func matesFor(e Eval, c chess.Color) (int, bool) {
	if !e.IsMate || (e.Mate > 0) != (c == chess.White) {
		return 0, false
	}
	return abs(e.Mate), true
}

// comment explains a label in one or two sentences.
func (in *Input) comment(i int, m *Move, evals []*Eval, opening openings.Opening, book int) string {
	p := in.before(i)
	us := p.Turn()
	played := in.Game.Moves[i]
	after := &played.After
	if e := evals[i+1]; e.Over {
		if e.White != 0 {
			return "Checkmate."
		}
		if evals[i].WinFor(us) >= 60 {
			return "Stalemate: the win slips into a draw."
		}
		return "A draw."
	}
	best := "Better was " + in.numbered(i, m.BestSAN) + "."
	switch m.Label {
	case Book:
		if o, ok := openings.Find(after); ok {
			return o.Name + "."
		}
		return "A known opening move."
	case Forced:
		return "The only legal move."
	case Brilliant:
		return "Offers the " + offered(p, played.Move).Name() + ", and it works."
	case Great:
		if evals[i+1].WinFor(us) >= 65 {
			return "The only move that keeps the win in hand."
		}
		return "The only move that holds. Everything else is clearly worse."
	case Best:
		if n, ok := matesFor(*evals[i+1], us); ok {
			return fmt.Sprintf("On the way to mate in %d.", n)
		}
		return "The engine's first choice."
	case Excellent:
		if m.Loss < 1 {
			return "As good as the engine's choice, " + m.BestSAN + "."
		}
		return "Nearly as good as the engine's choice, " + m.BestSAN + "."
	case Good:
		return "A solid move. " + m.BestSAN + " was a little stronger."
	}

	if n, ok := matesFor(*evals[i+1], us.Other()); ok && len(m.Reply) > 0 {
		if _, already := matesFor(*evals[i], us.Other()); !already {
			return fmt.Sprintf("Allows mate in %d, starting with %s. %s", n, m.Reply[0], best)
		}
	}
	if n, ok := matesFor(*evals[i], us); ok {
		if _, still := matesFor(*evals[i+1], us); !still {
			return fmt.Sprintf("Mate in %d was there, starting with %s.", n, m.BestSAN)
		}
	}
	bestSwing := Swing(p, in.Positions[i][0].Line, us)
	got := p.Captured(played.Move).Kind().Value()
	playedSwing := got
	if len(in.Positions[i+1]) > 0 {
		playedSwing += Swing(after, in.Positions[i+1][0].Line, us)
	}
	switch {
	case playedSwing <= -1 && playedSwing < bestSwing && len(m.Reply) > 0:
		return fmt.Sprintf("Loses %s after %s. %s", material(-playedSwing), in.numbered(i+1, m.Reply[0]), best)
	case bestSwing >= 1 && bestSwing > playedSwing:
		return fmt.Sprintf("Misses a chance to win %s with %s.", material(bestSwing-playedSwing), in.numbered(i, m.BestSAN))
	case m.Label == Miss:
		return "Lets the opponent's last mistake go unpunished. " + best
	case evals[i].WinFor(us) >= 60:
		return "Lets part of the advantage go. " + best
	case evals[i+1].WinFor(us) >= 45:
		return "Keeps the game level, but there was more. " + best
	}
	if evals[i].WinFor(us) < 40 {
		return "Makes a hard position harder. " + best
	}
	return "Hands the opponent the better position. " + best
}
