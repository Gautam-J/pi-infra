package review

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Gautam-J/chess-review/internal/chess"
)

// The games of testdata that Lichess analysed carry its evaluations and its
// accuracy, so the formula must give the same numbers from the same input.
func TestAccuracyMatchesLichess(t *testing.T) {
	f, err := os.Open("../../testdata/lichess-games.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type side struct {
		Analysis *struct{ Accuracy int }
	}
	checked := 0
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<22)
	for s.Scan() {
		var g struct {
			ID       string
			Players  struct{ White, Black side }
			Analysis []struct{ Eval, Mate *int }
		}
		if err := json.Unmarshal(s.Bytes(), &g); err != nil {
			t.Fatal(err)
		}
		if g.Players.White.Analysis == nil {
			continue
		}
		evals := []*Eval{{CP: 15}}
		for _, a := range g.Analysis {
			switch {
			case a.Mate != nil:
				evals = append(evals, &Eval{IsMate: true, Mate: *a.Mate})
			case a.Eval != nil:
				evals = append(evals, &Eval{CP: *a.Eval})
			default:
				evals = append(evals, nil)
			}
		}
		got := GameAccuracy(chess.White, evals)
		for c, want := range [2]int{g.Players.White.Analysis.Accuracy, g.Players.Black.Analysis.Accuracy} {
			t.Logf("%s color %d: %.2f, Lichess has %d", g.ID, c, got[c], want)
			if math.Abs(got[c]-float64(want)) >= 1 {
				t.Errorf("%s color %d: got %.2f, Lichess has %d", g.ID, c, got[c], want)
			}
		}
		checked++
	}
	if checked != 3 {
		t.Errorf("checked %d games, want 3", checked)
	}
}

func TestWin(t *testing.T) {
	for _, c := range []struct {
		e    Eval
		want float64
	}{{Eval{}, 50}, {Eval{CP: 100}, 59.1}, {Eval{CP: 5000}, 97.55}, {Eval{IsMate: true, Mate: -2}, 2.45}, {Eval{Over: true}, 50}} {
		if got := c.e.Win(); math.Abs(got-c.want) > 0.05 {
			t.Errorf("%+v: got %.2f, want %.2f", c.e, got, c.want)
		}
	}
}
