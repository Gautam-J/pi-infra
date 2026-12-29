// Command review-pgn reviews the games of a PGN file and prints the labels.
// It needs no database: it is for trying the rules on a game.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/review"
)

func main() {
	path := flag.String("engine", "stockfish", "the engine")
	nodes := flag.Int("nodes", 250000, "nodes for each position")
	deep := flag.Int("deep", 1000000, "nodes for a critical position")
	flag.Parse()
	if err := run(*path, *nodes, *deep, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "review-pgn:", err)
		os.Exit(1)
	}
}

func run(path string, nodes, deep int, files []string) error {
	ctx := context.Background()
	e, err := engine.Start(ctx, engine.Config{Path: path, Threads: 1, HashMB: 64})
	if err != nil {
		return err
	}
	defer e.Close()
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for _, text := range chess.SplitPGN(string(raw)) {
			g, err := chess.ParsePGN(text)
			if err != nil {
				return err
			}
			start := time.Now()
			e.NewGame(ctx)
			res, err := review.Analyse(ctx, e, g, review.Budget{Nodes: nodes, DeepNodes: deep},
				func(context.Context) error { return nil }, func(int) {})
			if err != nil {
				return err
			}
			fmt.Printf("\n%s - %s %s  %s %s\n", g.Tags["White"], g.Tags["Black"], g.Result, res.Opening.ECO, res.Opening.Name)
			for c, a := range res.Accuracy {
				if a != nil {
					fmt.Printf("%s %.1f  %v\n", chess.Color(c), *a, res.Counts[c])
				}
			}
			for _, p := range res.Phases {
				fmt.Printf("%s %d-%d  ", p.Name, p.FromPly, p.ToPly)
			}
			fmt.Printf("\n%d half-moves in %s, turning point: ply %d\n", len(g.Moves), time.Since(start).Round(time.Millisecond), res.Turning)
			for i, m := range res.Moves {
				fmt.Printf("%3d %-8s %-10s win %5.1f loss %4.1f  %s\n", i+1, g.Moves[i].SAN, m.Label, m.Eval.Win(), m.Loss, m.Comment)
			}
		}
	}
	return nil
}
