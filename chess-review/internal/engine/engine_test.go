package engine

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestParseInfo(t *testing.T) {
	n, l, ok := parseInfo("info depth 20 seldepth 31 multipv 2 score mate -3 nodes 5 nps 6 hashfull 1 time 9 pv e2e4 e7e5")
	if !ok || n != 2 || !l.Score.IsMate || l.Score.Mate != -3 || l.Depth != 20 || len(l.PV) != 2 {
		t.Errorf("got %d %+v %v", n, l, ok)
	}
	for _, bad := range []string{"", "bestmove e2e4", "info string score cp 3 pv x", "info depth 3 score cp 12 lowerbound nodes 4 pv e2e4", "info depth 3 currmove e2e4"} {
		if _, _, ok := parseInfo(bad); ok {
			t.Errorf("%q is a line", bad)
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
}
