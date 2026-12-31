package engine

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestParseInfo(t *testing.T) {
	n, l, ok := parseInfo("info depth 20 seldepth 31 multipv 2 score mate -3 nodes 5 nps 6 hashfull 1 time 9 pv e2e4 e7e5")
	if !ok || n != 2 || !l.Score.IsMate || l.Score.Mate != -3 || l.Depth != 20 || len(l.PV) != 2 {
		t.Errorf("got %d %+v %v", n, l, ok)
	}
	for _, bad := range []string{"", "bestmove e2e4", "info string score cp 3 pv x", "info depth 3 currmove e2e4"} {
		if _, _, ok := parseInfo(bad); ok {
			t.Errorf("%q is a line", bad)
		}
	}
}

// What Stockfish wrote when the node limit stopped it at depth 14, in a game
// of his: the second line was still in search.
func TestStoppedMidway(t *testing.T) {
	var r reports
	for _, l := range strings.Split(`info depth 13 seldepth 20 multipv 1 score cp 67 nodes 150000 pv d1g4 g7g6
info depth 13 seldepth 20 multipv 2 score cp 65 nodes 150000 pv f1d3 g7g6
info depth 13 seldepth 20 multipv 3 score cp 53 nodes 150000 pv c3c4 d6b4
info depth 14 seldepth 21 multipv 1 score cp 75 nodes 200000 pv f1d3 g7g6
info depth 14 seldepth 21 multipv 2 score cp 66 upperbound nodes 200000 pv d1g4 g7g6
info depth 13 seldepth 20 multipv 3 score cp 53 nodes 200000 pv c3c4 d6b4`, "\n") {
		n, line, ok := parseInfo(l)
		if !ok {
			t.Fatalf("%q is no line", l)
		}
		r.add(n, line)
	}
	got := ""
	for _, l := range r.best() {
		got += fmt.Sprintf("%s %d, ", l.PV[0], l.Score.CP)
	}
	if want := "d1g4 67, f1d3 65, c3c4 53, "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReports(t *testing.T) {
	// f1 stands for a line at depth 1 that starts with the move f; ! marks a limit,
	// and + a high score.
	for in, want := range map[string]string{
		"a1 b1 c1 / a2 b2 c2":      "a2 b2 c2",
		"a1 b1 c1 / a2":            "a1 b1 c1", // the stop came between two lines
		"a1 b1 c1 / b2 a1 c1":      "a1 b1 c1", // two depths do not compare
		"a1 b1 c1 / b2! a2 c2":     "a1 b1 c1",
		"a1 b1":                    "a1 b1", // two legal moves
		"a1 b1!":                   "a1 b1", // better than nothing
		"a1 / a2 / a3!":            "a2",
		"a1 b1 c1 / a2 b2+ c2":     "a1 b1 c1", // the second is above the first
		"a1 b1 c1 / b1 a1 c1 / a2": "b1 a1 c1",
	} {
		var r reports
		for _, report := range strings.Split(in, " / ") {
			for i, l := range strings.Fields(report) {
				r.add(i+1, Line{Depth: int(l[1] - '0'), PV: []string{l[:1]}, bound: strings.HasSuffix(l, "!"), Score: Score{CP: strings.Count(l, "+")}})
			}
		}
		var got []string
		for _, l := range r.best() {
			got = append(got, fmt.Sprint(l.PV[0], l.Depth))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestStockfish(t *testing.T) {
	path, err := exec.LookPath("stockfish")
	if err != nil {
		path = "/usr/games/stockfish"
		if _, err := exec.LookPath(path); err != nil {
			t.Skip("Stockfish is not installed")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	e, err := Start(ctx, Config{Path: path, Threads: 1, HashMB: 16})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	// A back-rank mate in one.
	lines, err := e.Analyse(ctx, "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", 20000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || !lines[0].Score.IsMate || lines[0].Score.Mate != 1 || lines[0].PV[0] != "a1a8" {
		t.Errorf("got %+v", lines)
	}
	// Without the mate, the other moves of the rook and the king.
	lines, err = e.AnalyseMoves(ctx, "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", []string{"a1b1", "g1f1"}, 5000, 2)
	if err != nil || len(lines) != 2 || lines[0].PV[0] == "a1a8" || lines[1].PV[0] == "a1a8" {
		t.Errorf("got %+v, %v", lines, err)
	}
	// No node limit makes a move appear twice, nor a list out of order.
	for nodes := 2000; nodes < 60000; nodes += 1500 {
		lines, err := e.Analyse(ctx, "r1bqk1nr/pppp1ppp/3b4/8/3P4/2P5/PP3PPP/RNBQKB1R w KQkq - 1 7", nodes, 3)
		if err != nil || len(lines) != 3 {
			t.Fatalf("%d nodes: %+v, %v", nodes, lines, err)
		}
		a, b, c := lines[0], lines[1], lines[2]
		if a.PV[0] == b.PV[0] || b.PV[0] == c.PV[0] || a.PV[0] == c.PV[0] || a.Score.CP < b.Score.CP || b.Score.CP < c.Score.CP {
			t.Errorf("%d nodes: %+v", nodes, lines)
		}
	}
}
