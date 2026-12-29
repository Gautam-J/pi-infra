package coach

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/Gautam-J/chess-review/internal/chess"
)

func motif(t *testing.T, fen string, mate int, line ...string) string {
	t.Helper()
	p, err := chess.ParseFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	moves := parse(&p, line)
	if len(moves) != len(line) {
		t.Fatalf("%s: %v is not legal", fen, line)
	}
	return Motif(&p, moves, mate)
}

func TestMotif(t *testing.T) {
	for _, c := range []struct {
		fen, want string
		mate      int
		line      []string
	}{
		{"r3k3/8/8/1N6/8/8/8/4K3 w - - 0 1", "fork", 0, []string{"Nc7+", "Kd7", "Nxa8"}},
		{"4k3/8/8/3n4/8/8/8/3RK3 w - - 0 1", "hangingPiece", 0, []string{"Rxd5"}},
		{"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", "backRankMate", 1, []string{"Ra8#"}},
		{"4k3/8/2n5/8/8/8/8/4KB2 w - - 0 1", "pin", 0, []string{"Bb5"}},
		{"3qk3/8/8/8/3r4/8/8/3BK2R w K - 0 1", "", 0, []string{"O-O"}},
		{"8/P6k/8/8/8/8/8/K7 w - - 0 1", "promotion", 0, []string{"a8=Q"}},
		{"q7/8/8/3k4/8/8/6B1/4K3 b - - 0 1", "", 0, []string{"Ke5"}},
		{"4q2k/8/8/8/4B3/8/8/K3R3 w - - 0 1", "discoveredAttack", 0, []string{"Bd3", "Qxe1+"}},
	} {
		if got := motif(t, c.fen, c.mate, c.line...); got != c.want {
			t.Errorf("%s %v: got %q, want %q", c.fen, c.line, got, c.want)
		}
	}
}

// The puzzles of testdata are real ones of Lichess about forks and hanging
// pieces. The motif of most of them must agree with the tags that Lichess gave.
func TestMotifAgreesWithLichess(t *testing.T) {
	for _, theme := range []string{"fork", "hangingPiece"} {
		raw, err := os.ReadFile("../../testdata/puzzles-" + theme + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Puzzles []struct {
				Game   struct{ PGN string }
				Puzzle struct {
					ID               string
					Solution, Themes []string
				}
			}
		}
		if err := json.Unmarshal(raw, &batch); err != nil {
			t.Fatal(err)
		}
		agree, named := 0, 0
		for _, z := range batch.Puzzles {
			g, err := chess.ParsePGN(z.Game.PGN)
			if err != nil {
				t.Fatal(err)
			}
			pos := g.Moves[len(g.Moves)-1].After
			// A fork can come with any of his moves.
			var found []string
			for i := 0; i < len(z.Puzzle.Solution); i++ {
				if i%2 == 0 {
					var line []chess.Move
					q := pos
					for _, u := range z.Puzzle.Solution[i:] {
						m, err := q.ParseUCI(u)
						if err != nil {
							t.Fatal(err)
						}
						line = append(line, m)
						q, _ = q.Play(m)
					}
					if m := Motif(&pos, line, 0); m != "" {
						found = append(found, m)
					}
				}
				m, _ := pos.ParseUCI(z.Puzzle.Solution[i])
				pos, _ = pos.Play(m)
			}
			if len(found) > 0 {
				named++
			}
			if slices.Contains(found, theme) {
				agree++
			} else {
				t.Logf("%s %v: %v, Lichess has %v", z.Puzzle.ID, z.Puzzle.Solution, found, z.Puzzle.Themes)
			}
		}
		t.Logf("%s: %d of %d agree, %d have a motif", theme, agree, len(batch.Puzzles), named)
		if agree*10 < len(batch.Puzzles)*7 {
			t.Errorf("%s: only %d of %d agree", theme, agree, len(batch.Puzzles))
		}
	}
}
