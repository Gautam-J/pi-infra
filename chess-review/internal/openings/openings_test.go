package openings

import (
	"strings"
	"testing"

	"github.com/Gautam-J/chess-review/internal/chess"
)

func TestList(t *testing.T) {
	for i, line := range strings.Split(strings.TrimSpace(list), "\n")[1:] {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("line %d has %d fields", i+2, len(f))
		}
		if _, err := chess.ParsePGN(f[2]); err != nil {
			t.Errorf("line %d: %v", i+2, err)
		}
	}
	if n := len(load().named); n < 3500 {
		t.Errorf("only %d openings", n)
	}
}

func TestOfGame(t *testing.T) {
	g, err := chess.ParsePGN("1. e4 e5 2. Nf3 Nc6 3. Bc4 h6 4. Nc3 a5 5. a4")
	if err != nil {
		t.Fatal(err)
	}
	o, n := OfGame(g)
	if o.ECO != "C50" || !strings.HasPrefix(o.Name, "Italian Game") || n < 6 || n > 7 {
		t.Errorf("got %+v, %d book moves", o, n)
	}
}
