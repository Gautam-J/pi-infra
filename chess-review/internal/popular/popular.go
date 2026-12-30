// Package popular knows what players near his rating play in the opening. The
// counts come from a month of rated blitz, rapid and classical games of the
// Lichess database (database.lichess.org, CC0); cmd/popular-moves makes the
// file. The opening explorer of Lichess would need his account.
package popular

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/Gautam-J/chess-review/internal/chess"
)

//go:embed moves.tsv.gz
var file []byte

// Reply is a move and how many games had it.
type Reply struct {
	UCI   string
	Games int
}

// Sample says what was counted.
type Sample struct {
	Games int `json:"games"`
	Low   int `json:"low"`
	High  int `json:"high"`
}

type table struct {
	sample Sample
	rows   map[string]string // position: "total\tuci n\tuci n"
	err    error
}

var load = sync.OnceValue(func() table {
	t := table{rows: map[string]string{}}
	z, err := gzip.NewReader(bytes.NewReader(file))
	if err != nil {
		t.err = err
		return t
	}
	s := bufio.NewScanner(z)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		if len(t.rows) == 0 && strings.HasPrefix(s.Text(), "#") {
			_, t.err = fmt.Sscanf(s.Text(), "# %d games, mean rating %d to %d", &t.sample.Games, &t.sample.Low, &t.sample.High)
			continue
		}
		if key, rest, ok := strings.Cut(s.Text(), "\t"); ok {
			t.rows[key] = rest
		}
	}
	if err := s.Err(); err != nil {
		t.err = err
	}
	return t
})

// About returns what was counted.
func About() (Sample, error) { t := load(); return t.sample, t.err }

// Replies returns the moves from a position, the most common first, and the
// number of games in it: 0 when it is too rare to say.
func Replies(p *chess.Position) (total int, moves []Reply) {
	f := strings.Split(load().rows[p.Key()], "\t")
	total, _ = strconv.Atoi(f[0])
	for _, m := range f[1:] {
		uci, n, _ := strings.Cut(m, " ")
		games, _ := strconv.Atoi(n)
		moves = append(moves, Reply{uci, games})
	}
	return total, moves
}
