// Package openings names opening positions. The list is openings.tsv of
// github.com/lichess-org/chess-openings (public domain, CC0).
package openings

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/Gautam-J/chess-review/internal/chess"
)

//go:embed openings.tsv
var list string

// Opening is a named opening.
type Opening struct {
	ECO  string
	Name string
}

type book struct {
	named map[string]Opening
	// known holds each position on the way to a named one too.
	known map[string]bool
}

var load = sync.OnceValue(func() book {
	b := book{named: map[string]Opening{}, known: map[string]bool{}}
	for _, line := range strings.Split(list, "\n")[1:] {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 3 {
			continue
		}
		g, err := chess.ParsePGN(f[2])
		if err != nil {
			continue // TestList fails on such a line
		}
		var key string
		for _, m := range g.Moves {
			key = m.After.Key()
			b.known[key] = true
		}
		b.named[key] = Opening{ECO: f[0], Name: f[1]}
	}
	return b
})

// Known reports whether a position is on the way of a named opening.
func Known(p *chess.Position) bool { return load().known[p.Key()] }

// Find returns the name of a position.
func Find(p *chess.Position) (Opening, bool) {
	o, ok := load().named[p.Key()]
	return o, ok
}

// OfGame returns the last named opening that a game passes, and the number
// of half-moves at its start that are all in the book.
func OfGame(g *chess.Game) (o Opening, bookPlies int) {
	if g.Start.Key() != startKey {
		return Opening{}, 0
	}
	inBook := true
	for i := range g.Moves {
		p := &g.Moves[i].After
		if found, ok := Find(p); ok {
			o = found
		}
		if inBook = inBook && Known(p); inBook {
			bookPlies = i + 1
		}
	}
	return o, bookPlies
}

var startKey = func() string { p := chess.Start(); return p.Key() }()
