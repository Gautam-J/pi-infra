package review

import (
	"context"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/engine"
)

// Searcher is the engine as the review needs it.
type Searcher interface {
	Analyse(ctx context.Context, fen string, nodes, multi int) ([]engine.Line, error)
}

// Lines is how many of the engine's best moves each search weighs.
const Lines = 3

// Budget is the number of nodes for a normal position and for a critical one.
type Budget struct {
	Nodes     int
	DeepNodes int
}

// Analyse searches each position of a game, then searches the critical ones
// again and deeper. It calls pause before each search, and progress with a
// percentage after each.
func Analyse(ctx context.Context, e Searcher, g *chess.Game, b Budget, pause func(context.Context) error, progress func(int)) (Result, error) {
	in := Input{Game: g, Positions: make([][]Candidate, len(g.Moves)+1)}
	search := func(i, nodes int) error {
		p := in.before(i)
		if _, over := EvalOver(p); over {
			return nil
		}
		if err := pause(ctx); err != nil {
			return err
		}
		lines, err := e.Analyse(ctx, p.FEN(), nodes, Lines)
		if err != nil {
			return err
		}
		var c []Candidate
		for _, l := range lines {
			if one, ok := FromLine(p, l); ok {
				c = append(c, one)
			}
		}
		in.Positions[i] = c
		return nil
	}
	// Seven tenths of the bar for the first pass is close to the real split.
	for i := range in.Positions {
		if err := search(i, b.Nodes); err != nil {
			return Result{}, err
		}
		progress(70 * (i + 1) / len(in.Positions))
	}
	if b.DeepNodes > b.Nodes {
		deep := Critical(in)
		for n, i := range deep {
			if err := search(i, b.DeepNodes); err != nil {
				return Result{}, err
			}
			progress(70 + 30*(n+1)/len(deep))
		}
	}
	return Run(in), nil
}

// FromLine reads a line of the engine for a position. ok is false when it
// holds no legal move.
func FromLine(p *chess.Position, l engine.Line) (c Candidate, ok bool) {
	c = Candidate{Eval: fromScore(l.Score, p.Turn()), Line: parseLine(p, l.PV)}
	return c, len(c.Line) > 0
}

func parseLine(p *chess.Position, pv []string) []chess.Move {
	pos := *p
	var out []chess.Move
	for _, t := range pv {
		if len(out) == 12 {
			break
		}
		m, err := pos.ParseUCI(t)
		if err != nil {
			break
		}
		out = append(out, m)
		pos, _ = pos.Play(m)
	}
	return out
}

func fromScore(s engine.Score, turn chess.Color) Eval {
	sign := 1
	if turn == chess.Black {
		sign = -1
	}
	return Eval{CP: sign * s.CP, Mate: sign * s.Mate, IsMate: s.IsMate}
}
