// Package review turns engine evaluations into a game review: accuracy,
// move labels, the turning point and short explanations.
//
// The accuracy is the one of Lichess (lichess.org/page/accuracy). The labels
// are rules of this app: Lichess has the limits for inaccuracy, mistake and
// blunder, and has no brilliant or great.
package review

import (
	"math"

	"github.com/Gautam-J/chess-review/internal/chess"
)

// Eval is an evaluation from White's side. Mate is the number of moves to
// mate, positive when White mates. Over is set on a finished game: White is
// 1 when White won, -1 when Black won, 0 for a draw.
type Eval struct {
	CP     int
	Mate   int
	IsMate bool
	Over   bool
	White  int
}

const cpCeiling = 1000

// centipawns squeezes an evaluation into -1000 to 1000, mates at the ends.
func (e Eval) centipawns() int {
	switch {
	case e.Over:
		return e.White * cpCeiling
	case e.IsMate && e.Mate > 0:
		return cpCeiling
	case e.IsMate:
		return -cpCeiling
	}
	return max(-cpCeiling, min(cpCeiling, e.CP))
}

// Win is White's chance to win in percent, by the formula of Lichess.
func (e Eval) Win() float64 {
	return 50 + 50*(2/(1+math.Exp(-0.00368208*float64(e.centipawns())))-1)
}

// WinFor is the chance of a color to win.
func (e Eval) WinFor(c chess.Color) float64 {
	if c == chess.White {
		return e.Win()
	}
	return 100 - e.Win()
}

// MoveAccuracy is the accuracy of a move that changes the chance to win of
// the side that plays it from before to after.
func MoveAccuracy(before, after float64) float64 {
	if after >= before {
		return 100
	}
	raw := 103.1668100711649*math.Exp(-0.04354415386753951*(before-after)) - 3.166924740191411
	return max(0, min(100, raw+1))
}

// GameAccuracy returns the accuracy of White and Black, by the method of
// Lichess: the mean of a volatility-weighted mean and a harmonic mean.
// evals starts with the position before the first move. A nil is a position
// without an evaluation: its moves do not count. A color without a move
// that counts gets NaN.
func GameAccuracy(first chess.Color, evals []*Eval) [2]float64 {
	nan := math.NaN()
	out := [2]float64{nan, nan}
	if len(evals) < 2 {
		return out
	}
	size := max(2, min(8, (len(evals)-1)/10))
	windows := make([][]*Eval, 0, len(evals))
	for i := 0; i < min(size, len(evals))-2; i++ {
		windows = append(windows, evals[:min(size, len(evals))])
	}
	for i := 0; i+size <= len(evals); i++ {
		windows = append(windows, evals[i:i+size])
	}
	var weighted, weights, inverse, count [2]float64
	for i := 0; i+1 < len(evals) && i < len(windows); i++ {
		w, ok := volatility(windows[i])
		if !ok || evals[i] == nil || evals[i+1] == nil {
			continue
		}
		c := first
		if i%2 == 1 {
			c = first.Other()
		}
		a := MoveAccuracy(evals[i].WinFor(c), evals[i+1].WinFor(c))
		weighted[c] += a * w
		weights[c] += w
		inverse[c] += 1 / max(1, a)
		count[c]++
	}
	for c := range out {
		if count[c] > 0 {
			out[c] = (weighted[c]/weights[c] + count[c]/inverse[c]) / 2
		}
	}
	return out
}

func volatility(evals []*Eval) (float64, bool) {
	var sum, squares float64
	for _, e := range evals {
		if e == nil {
			return 0, false
		}
		sum += e.Win()
	}
	mean := sum / float64(len(evals))
	for _, e := range evals {
		squares += (e.Win() - mean) * (e.Win() - mean)
	}
	return max(0.5, min(12, math.Sqrt(squares/float64(len(evals))))), true
}
