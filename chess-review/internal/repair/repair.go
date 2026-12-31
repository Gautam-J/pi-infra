// Package repair corrects the stored lists of the engine's top moves. Until
// version 3.5 a list could hold a move twice, in the place of another one.
package repair

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Engine is the engine as the repair needs it.
type Engine interface {
	NewGame(ctx context.Context) error
	AnalyseMoves(ctx context.Context, fen string, moves []string, nodes, multi int) ([]engine.Line, error)
}

// Report says what a repair did, in moves.
type Report struct {
	Games, Moves int
	// Labels lists each label that changes, "id/ply: best to great".
	Labels []string
	// DrillsOn and DrillsOff are the positions to practise that come and go.
	DrillsOn, DrillsOff int
	// Capped counts the moves that scored above the stored best one in the
	// new search. They get the score of the best one.
	Capped int
	// Kept counts the moves that keep label and comment as they are, because
	// the stored review does not follow from the stored evaluations.
	Kept int
	// Skipped counts the moves of games that got a new review meanwhile.
	Skipped int
}

// Choices goes through all lists with a repeat. The best move, its line and
// all evaluations of the game stay as they are: only the second and the third
// move come from a new search, without the best one. The gap to the second
// move decides about a great or brilliant move and about what to practise, so
// these follow. pause comes before each search, and done after each game.
func Choices(ctx context.Context, s *store.Store, e Engine, b review.Budget, pause func(context.Context) error, done func(games, of int, r Report)) (Report, error) {
	var r Report
	ids, err := s.RepeatedChoices(ctx)
	if err != nil {
		return r, err
	}
	for i, id := range ids {
		if err := game(ctx, s, e, b, id, pause, &r); err != nil {
			return r, fmt.Errorf("game %d: %w", id, err)
		}
		done(i+1, len(ids), r)
	}
	return r, nil
}

func game(ctx context.Context, s *store.Store, e Engine, b review.Budget, id int64, pause func(context.Context) error, r *Report) error {
	d, err := s.Game(ctx, id)
	if err != nil {
		return err
	}
	g, err := chess.ParsePGN(d.PGN)
	if err != nil {
		return err
	}
	in, err := rebuild(g, d.Plies)
	if err != nil {
		return err
	}
	was := review.Run(in)
	deep := review.Critical(in)
	if err := e.NewGame(ctx); err != nil {
		return err
	}

	after := in
	after.Positions = slices.Clone(in.Positions)
	var broken []int
	for i := range g.Moves {
		if !repeats(in.Positions[i]) {
			continue
		}
		nodes := b.Nodes
		if slices.Contains(deep, i) {
			nodes = max(nodes, b.DeepNodes)
		}
		if err := pause(ctx); err != nil {
			return err
		}
		c, capped, err := others(ctx, e, before(g, i), in.Positions[i][0], nodes)
		if err != nil {
			return err
		}
		r.Capped += capped
		after.Positions[i] = c
		broken = append(broken, i)
	}
	now := review.Run(after)

	drills := func(res review.Result) map[int]bool {
		out := map[int]bool{}
		if d.MyColor != nil {
			me := chess.White
			if *d.MyColor == "black" {
				me = chess.Black
			}
			for _, m := range coach.Mistakes(g, res, me) {
				out[m.Ply] = m.Drill
			}
		}
		return out
	}
	on, wasOn := drills(now), drills(was)
	var fixes []store.ChoicesFix
	counts := false
	for _, i := range broken {
		p, m := d.Plies[i], now.Moves[i]
		f := store.ChoicesFix{Ply: i + 1, Old: p.Choices, Choices: m.Choices, SecondUCI: m.SecondUCI, SecondLoss: m.SecondLoss,
			Label: p.Label, Comment: p.Comment}
		if string(was.Moves[i].Label) != p.Label || was.Moves[i].Comment != p.Comment || math.Abs(was.Moves[i].Loss-p.Loss) > 0.01 {
			r.Kept++
		} else {
			f.Label, f.Comment = string(m.Label), m.Comment
			if f.Label != p.Label {
				counts = true
				r.Labels = append(r.Labels, fmt.Sprintf("%d/%d: %s to %s", id, i+1, p.Label, f.Label))
			}
			if v, ok := on[i+1]; ok && v != wasOn[i+1] {
				f.Drill = &v
				if v {
					r.DrillsOn++
				} else {
					r.DrillsOff++
				}
			}
		}
		fixes = append(fixes, f)
	}
	ok, err := s.FixChoices(ctx, id, fixes, counts)
	if err != nil {
		return err
	}
	if !ok {
		r.Skipped += len(fixes)
		return nil
	}
	r.Games++
	r.Moves += len(fixes)
	return nil
}

func repeats(c []review.Candidate) bool {
	for i := range c {
		for j := range i {
			if c[i].Line[0] == c[j].Line[0] {
				return true
			}
		}
	}
	return false
}

func before(g *chess.Game, i int) *chess.Position {
	if i == 0 {
		return &g.Start
	}
	return &g.Moves[i-1].After
}

// others puts the best other moves behind the stored best one.
func others(ctx context.Context, e Engine, p *chess.Position, best review.Candidate, nodes int) (out []review.Candidate, capped int, err error) {
	var moves []string
	for _, m := range p.LegalMoves() {
		if m != best.Line[0] {
			moves = append(moves, m.UCI())
		}
	}
	out = []review.Candidate{best}
	if len(moves) == 0 {
		return out, 0, nil
	}
	lines, err := e.AnalyseMoves(ctx, p.FEN(), moves, nodes, review.Lines-1)
	if err != nil {
		return nil, 0, err
	}
	for _, l := range lines {
		c, ok := review.FromLine(p, l)
		if !ok {
			continue
		}
		// Two searches differ a little: another move can come out above the
		// best one. The list says that it is not better.
		if better(c.Eval, best.Eval, p.Turn()) {
			c.Eval = best.Eval
			capped++
		}
		out = append(out, c)
	}
	return out, capped, nil
}

// better reports whether a is more than b for a color.
func better(a, b review.Eval, us chess.Color) bool {
	value := func(e review.Eval) int {
		v := e.CP
		switch {
		case e.IsMate && e.Mate > 0:
			v = 1_000_000 - e.Mate
		case e.IsMate:
			v = -1_000_000 - e.Mate
		}
		if us == chess.Black {
			return -v
		}
		return v
	}
	return value(a) > value(b)
}

type choice struct {
	UCI  string
	CP   int
	Mate *int
}

// rebuild makes the engine's view of a game again from the stored review.
func rebuild(g *chess.Game, plies []store.Ply) (review.Input, error) {
	in := review.Input{Game: g, Positions: make([][]review.Candidate, len(g.Moves)+1)}
	for i, p := range plies {
		if p.Label == "" {
			return in, fmt.Errorf("ply %d has no review", i+1)
		}
		var cs []choice
		if err := json.Unmarshal(p.Choices, &cs); err != nil {
			return in, fmt.Errorf("ply %d: %w", i+1, err)
		}
		pos := before(g, i)
		for n, c := range cs {
			e := review.Eval{CP: c.CP}
			if c.Mate != nil {
				e = review.Eval{Mate: *c.Mate, IsMate: true}
			}
			m, err := pos.ParseUCI(c.UCI)
			if err != nil {
				return in, fmt.Errorf("ply %d: %w", i+1, err)
			}
			line := []chess.Move{m}
			if n == 0 {
				line = sans(pos, p.Line)
			}
			in.Positions[i] = append(in.Positions[i], review.Candidate{Eval: e, Line: line})
		}
		if len(in.Positions[i]) == 0 || len(in.Positions[i][0].Line) == 0 {
			return in, fmt.Errorf("ply %d has no list of moves", i+1)
		}
	}
	// The last position has no move after it: its line is the reply.
	n := len(plies)
	last := before(g, n)
	if _, over := review.EvalOver(last); !over {
		p := plies[n-1]
		e := review.Eval{}
		if p.Eval.CP != nil {
			e.CP = *p.Eval.CP
		} else if p.Eval.Mate != nil {
			e.Mate, e.IsMate = *p.Eval.Mate, true
		}
		if line := sans(last, p.Reply); len(line) > 0 {
			in.Positions[n] = []review.Candidate{{Eval: e, Line: line}}
		}
	}
	return in, nil
}

func sans(p *chess.Position, line []string) []chess.Move {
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
