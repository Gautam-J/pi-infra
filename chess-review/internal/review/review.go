package review

import (
	"math"
	"sort"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/openings"
)

// Label is the verdict on one move.
type Label string

const (
	Brilliant  Label = "brilliant"
	Great      Label = "great"
	Best       Label = "best"
	Excellent  Label = "excellent"
	Good       Label = "good"
	Book       Label = "book"
	Forced     Label = "forced"
	Inaccuracy Label = "inaccuracy"
	Mistake    Label = "mistake"
	Miss       Label = "miss"
	Blunder    Label = "blunder"
)

// Limits on the chance to win that a move gives away, in percentage points.
// The last three are the ones of Lichess (0.1, 0.2 and 0.3 on its scale from
// -1 to 1, which is twice as wide).
const (
	excellentLoss  = 2
	inaccuracyLoss = 5
	mistakeLoss    = 10
	blunderLoss    = 15
)

// Candidate is one move that the engine looked at, and what follows.
type Candidate struct {
	Eval Eval
	Line []chess.Move
}

// Input is a game with the engine's view of each position: Positions[0] is
// the position before the first move, Positions[i] the one after move i.
type Input struct {
	Game      *chess.Game
	Positions [][]Candidate // best first; empty for a finished game
}

// Move is the review of one move.
type Move struct {
	Label    Label
	Eval     Eval // after the move
	BestEval Eval // before the move, with best play
	Accuracy float64
	// Loss is the chance to win that the move gave away, in points.
	Loss    float64
	Best    chess.Move
	BestSAN string
	// Line is the best line from the position before the move, in SAN.
	Line []string
	// Reply is what the engine expects after the move, in SAN.
	Reply   []string
	Comment string
	// SecondUCI and SecondLoss describe the engine's second choice.
	SecondUCI  string
	SecondLoss float64
	// Choices are the engine's best moves before the move, best first.
	Choices []Choice
}

// Choice is one of the engine's best moves, with its evaluation from White's side.
type Choice struct {
	SAN  string
	UCI  string
	Eval Eval
}

// Phase is a part of a game.
type Phase struct {
	Name     string      `json:"name"`
	FromPly  int         `json:"fromPly"`
	ToPly    int         `json:"toPly"`
	Accuracy [2]*float64 `json:"accuracy"`
}

// Result is the review of a game.
type Result struct {
	Moves    []Move
	Accuracy [2]*float64
	Phases   []Phase
	Counts   [2]map[Label]int
	Opening  openings.Opening
	// Turning is the ply (from 1) of the move that decided the game, or 0.
	Turning int
}

// EvalOver returns the evaluation of a finished position. ok is false when
// the game can go on.
func EvalOver(p *chess.Position) (e Eval, ok bool) {
	if len(p.LegalMoves()) > 0 {
		return Eval{}, false
	}
	e.Over = true
	if p.InCheck() {
		e.White = 1
		if p.Turn() == chess.White {
			e.White = -1
		}
	}
	return e, true
}

func (in *Input) before(i int) *chess.Position {
	if i == 0 {
		return &in.Game.Start
	}
	return &in.Game.Moves[i-1].After
}

func (in *Input) eval(i int) Eval {
	if len(in.Positions[i]) > 0 {
		return in.Positions[i][0].Eval
	}
	e, _ := EvalOver(in.before(i))
	return e
}

// Critical returns the positions that decide a label and deserve a deeper
// search: a move that gives something away, a possible only move, and a
// possible sacrifice. The positions before and after such a move are in it.
func Critical(in Input) []int {
	res := Run(in)
	want := map[int]bool{}
	for i, m := range res.Moves {
		if m.Label == Book {
			continue
		}
		p := in.before(i)
		sharp := m.Loss >= inaccuracyLoss-1.5 || m.Label == Great || m.Label == Brilliant
		if !sharp && m.Loss < 2*excellentLoss {
			sharp = sacrifice(p, in.Game.Moves[i].Move) >= 2
		}
		if sharp {
			want[i], want[i+1] = true, true
		}
	}
	var out []int
	for i := range want {
		if len(in.Positions[i]) > 0 {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// Run reviews a game. It needs one entry of Positions for each position.
func Run(in Input) Result {
	g := in.Game
	res := Result{Moves: make([]Move, len(g.Moves)), Counts: [2]map[Label]int{{}, {}}}
	var book int
	res.Opening, book = openings.OfGame(g)

	evals := make([]*Eval, len(g.Moves)+1)
	for i := range evals {
		e := in.eval(i)
		evals[i] = &e
	}
	for i := range g.Moves {
		m := in.move(i, evals, i < book, res.Moves)
		res.Moves[i] = m
		res.Counts[in.before(i).Turn()][m.Label]++
	}
	// As Lichess: the last position has no evaluation when the game is over.
	forAccuracy := append([]*Eval{}, evals...)
	if evals[len(evals)-1].Over {
		forAccuracy[len(evals)-1] = nil
	}
	first := g.Start.Turn()
	res.Accuracy = rounded(GameAccuracy(first, forAccuracy))
	res.Phases = phases(in, forAccuracy)
	res.Turning = turning(in, evals, res.Moves)
	for i := range res.Moves {
		res.Moves[i].Comment = in.comment(i, &res.Moves[i], evals, res.Opening, book)
	}
	return res
}

func rounded(a [2]float64) (out [2]*float64) {
	for c, v := range a {
		if !math.IsNaN(v) {
			r := math.Round(v*10) / 10
			out[c] = &r
		}
	}
	return out
}

func (in *Input) move(i int, evals []*Eval, inBook bool, done []Move) Move {
	p := in.before(i)
	played := in.Game.Moves[i]
	us := p.Turn()
	before, after := evals[i].WinFor(us), evals[i+1].WinFor(us)
	m := Move{Eval: *evals[i+1], BestEval: *evals[i], Loss: max(0, before-after)}
	cands := in.Positions[i]
	if len(cands) > 0 && len(cands[0].Line) > 0 {
		m.Best = cands[0].Line[0]
		m.Line = sanLine(p, cands[0].Line, 10)
		m.BestSAN = m.Line[0]
	}
	for _, c := range cands {
		if san := sanLine(p, c.Line, 1); len(san) > 0 {
			m.Choices = append(m.Choices, Choice{SAN: san[0], UCI: c.Line[0].UCI(), Eval: c.Eval})
		}
	}
	if len(in.Positions[i+1]) > 0 {
		m.Reply = sanLine(&played.After, in.Positions[i+1][0].Line, 10)
	}
	gap := 0.0
	if len(cands) > 1 {
		gap = max(0, before-cands[1].Eval.WinFor(us))
		m.SecondUCI, m.SecondLoss = cands[1].Line[0].UCI(), gap
	}
	isBest := played.Move == m.Best
	mates := evals[i+1].Over && evals[i+1].White != 0
	if isBest || mates {
		// The search after the move can differ a little from the one before.
		m.Loss = 0
	}
	m.Accuracy = MoveAccuracy(m.Loss, 0)

	legal := len(p.LegalMoves())
	hadMate := evals[i].IsMate && (evals[i].Mate > 0) == (us == chess.White)
	hasMate := mates || (evals[i+1].IsMate && (evals[i+1].Mate > 0) == (us == chess.White))
	switch {
	case legal == 1:
		m.Label = Forced
	case inBook && !mates && m.Loss < mistakeLoss:
		m.Label = Book
	case hadMate && !hasMate && m.Loss < mistakeLoss && abs(evals[i].Mate) <= 5:
		// Lichess counts a mate as +10, so a missed mate can cost nothing.
		m.Label = Miss
	case m.Loss >= inaccuracyLoss:
		m.Label = Inaccuracy
		if m.Loss >= mistakeLoss {
			m.Label = Mistake
		}
		if m.Loss >= blunderLoss {
			m.Label = Blunder
		}
		// A miss: the opponent just went wrong, and this move gives the gift
		// back without making things worse than before it.
		if m.Loss >= mistakeLoss && i > 0 && done[i-1].Loss >= mistakeLoss &&
			after >= evals[i-1].WinFor(us)-inaccuracyLoss {
			m.Label = Miss
		}
	case m.Loss < excellentLoss && in.brilliant(i, after, gap, isBest, mates):
		m.Label = Brilliant
	case isBest && !mates && gap >= mistakeLoss && after >= 40 && !obvious(p, in.lastTarget(i), played.Move, legal):
		m.Label = Great
	case isBest || mates:
		m.Label = Best
	case m.Loss < excellentLoss:
		m.Label = Excellent
	default:
		m.Label = Good
	}
	return m
}

// lastTarget is the square where the opponent just took something.
func (in *Input) lastTarget(i int) chess.Square {
	if i == 0 {
		return chess.NoSquare
	}
	last := in.Game.Moves[i-1].Move
	if in.before(i-1).Captured(last) == 0 {
		return chess.NoSquare
	}
	return last.To
}

// obvious reports whether a best move is one that anybody finds: taking
// back, taking something for free, or one of few ways out of a check.
func obvious(p *chess.Position, lastTarget chess.Square, m chess.Move, legal int) bool {
	if m.To == lastTarget || (p.InCheck() && legal <= 3) {
		return true
	}
	return p.Captured(m) != 0 && p.Exchange(m) >= 1
}

// sacrifice returns the material in pawns that a move lets the opponent win
// at once, less what the move takes. It is 0 when the pieces are safe.
func sacrifice(p *chess.Position, m chess.Move) int {
	q, err := p.Play(m)
	if err != nil {
		return 0
	}
	_, loses := q.BestCapture()
	return max(0, loses-p.Captured(m).Kind().Value())
}

// offered returns the piece that the opponent wins by a move.
func offered(p *chess.Position, m chess.Move) chess.Kind {
	q, err := p.Play(m)
	if err != nil {
		return chess.None
	}
	take, gain := q.BestCapture()
	if gain == 0 {
		return chess.None
	}
	return q.Captured(take).Kind()
}

func offersPiece(p *chess.Position, m chess.Move) bool { return offered(p, m) > chess.Pawn }

// brilliant is a sound sacrifice: the move leaves at least a piece for a
// pawn to be taken, safe moves were there, the position stays good, and it
// was not won anyway.
func (in *Input) brilliant(i int, after, gap float64, isBest, mates bool) bool {
	p, m := in.before(i), in.Game.Moves[i].Move
	if after < 50 || mates || m.Promo != chess.None || in.lastTarget(i) == m.To {
		return false
	}
	// A piece for two pawns counts too when nothing else comes near it.
	if s := sacrifice(p, m); s < 1 || (s == 1 && (!isBest || gap < inaccuracyLoss || !offersPiece(p, m))) {
		return false
	}
	// Winning by a mile without the sacrifice: showy, not brilliant.
	if c := in.Positions[i]; len(c) > 1 {
		other := c[1].Eval.WinFor(p.Turn())
		if !isBest {
			other = c[0].Eval.WinFor(p.Turn())
		}
		if other >= 95 && !in.Positions[i][0].Eval.IsMate {
			return false
		}
		if other >= 97 && gap < 1 {
			return false
		}
	}
	safe := 0
	for _, o := range p.LegalMoves() {
		if sacrifice(p, o) < 1 {
			if safe++; safe >= 3 {
				return true
			}
		}
	}
	return false
}

func sanLine(p *chess.Position, line []chess.Move, limit int) []string {
	pos := *p
	var out []string
	for _, m := range line {
		if len(out) == limit {
			break
		}
		next, err := pos.Play(m)
		if err != nil {
			break
		}
		out = append(out, pos.SAN(m))
		pos = next
	}
	return out
}

// turning finds the move that decided the game. In a game with a winner it
// is the first big mistake of the loser after which the winner was never
// worse again. Without one, it is the biggest swing of the game.
func turning(in Input, evals []*Eval, moves []Move) int {
	biggest := func(from int, of func(i int) bool) int {
		best, loss := 0, float64(inaccuracyLoss)
		for i := from; i < len(moves); i++ {
			if of(i) && moves[i].Loss >= loss+0.01 {
				best, loss = i+1, moves[i].Loss
			}
		}
		return best
	}
	any := func(int) bool { return true }
	var winner chess.Color
	switch in.Game.Result {
	case "1-0":
		winner = chess.White
	case "0-1":
		winner = chess.Black
	default:
		return biggest(0, any)
	}
	if evals[len(evals)-1].WinFor(winner) < 55 {
		return biggest(0, any) // lost on time, or gave up a good position
	}
	from := 0
	for i := range evals {
		if evals[i].WinFor(winner) < 55 {
			from = i
		}
	}
	loser := func(i int) bool { return in.before(i).Turn() != winner }
	for i := from; i < len(moves); i++ {
		if loser(i) && moves[i].Loss >= mistakeLoss {
			return i + 1
		}
	}
	if t := biggest(from, loser); t > 0 {
		return t
	}
	return biggest(0, loser)
}

// divide returns the ply where the middlegame and the endgame start, by the
// rules of Lichess (Divider.scala of scalachess). A phase that the game does
// not reach starts after its last ply.
func divide(in *Input) (middle, end int) {
	n := len(in.Game.Moves)
	middle, end = n+1, n+1
	for i := 0; i <= n; i++ {
		p := in.before(i)
		pieces, back := 0, [2]int{}
		p.Pieces(func(s chess.Square, pc chess.Piece) {
			if pc.Kind() != chess.Pawn && pc.Kind() != chess.King {
				pieces++
			}
			if (pc.Color() == chess.White && s.Rank() == 0) || (pc.Color() == chess.Black && s.Rank() == 7) {
				back[pc.Color()]++
			}
		})
		if middle > n && (pieces <= 10 || back[0] < 4 || back[1] < 4 || mixedness(p) > 150) {
			middle = i
		}
		if pieces <= 6 {
			end = i
			break
		}
	}
	return min(middle, end), end
}

// mixedness says how much the two armies are among each other: a sum over
// each block of 2 by 2 squares.
func mixedness(p *chess.Position) int {
	sum := 0
	for y := 1; y <= 7; y++ {
		for x := 0; x < 7; x++ {
			var n [2]int
			for _, d := range [4]int{0, 1, 8, 9} {
				if pc := p.At(chess.Square((y-1)*8 + x + d)); pc != 0 {
					n[pc.Color()]++
				}
			}
			sum += blockScore(y, n[0], n[1])
		}
	}
	return sum
}

func blockScore(y, white, black int) int {
	when := func(ok bool, v int) int {
		if ok {
			return v
		}
		return 0
	}
	switch [2]int{white, black} {
	case [2]int{1, 0}:
		return 1 + (8 - y)
	case [2]int{2, 0}:
		return when(y > 2, 2+(y-2))
	case [2]int{3, 0}, [2]int{4, 0}:
		return when(y > 1, 3+(y-1))
	case [2]int{0, 1}:
		return 1 + y
	case [2]int{1, 1}:
		return 5 + abs(3-y)
	case [2]int{2, 1}:
		return 4 + y
	case [2]int{3, 1}:
		return 5 + y
	case [2]int{0, 2}:
		return when(y < 6, 2+(6-y))
	case [2]int{1, 2}:
		return 4 + (6 - y)
	case [2]int{2, 2}:
		return 7
	case [2]int{0, 3}, [2]int{0, 4}:
		return when(y < 7, 3+(7-y))
	case [2]int{1, 3}:
		return 5 + (6 - y)
	}
	return 0
}

func phases(in Input, evals []*Eval) []Phase {
	n := len(in.Game.Moves)
	middle, end := divide(&in)
	var out []Phase
	add := func(name string, from, to int) {
		if to <= from {
			return
		}
		first := in.before(from).Turn()
		out = append(out, Phase{Name: name, FromPly: from + 1, ToPly: to,
			Accuracy: rounded(GameAccuracy(first, evals[from:to+1]))})
	}
	add("opening", 0, min(middle, n))
	add("middlegame", middle, min(end, n))
	add("endgame", end, n)
	return out
}

func abs(n int) int { return max(n, -n) }
