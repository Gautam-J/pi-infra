package review

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Gautam-J/chess-review/internal/chess"
)

func game(t *testing.T, pgn string) *chess.Game {
	t.Helper()
	g, err := chess.ParsePGN(pgn)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestDivideMatchesLichess(t *testing.T) {
	f, err := os.Open("../../testdata/lichess-games.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<22)
	for s.Scan() {
		var g struct {
			ID, Pgn  string
			Division struct{ Middle, End int }
		}
		if err := json.Unmarshal(s.Bytes(), &g); err != nil {
			t.Fatal(err)
		}
		in := Input{Game: game(t, g.Pgn)}
		middle, end := divide(&in)
		if g.Division.End == 0 {
			g.Division.End = len(in.Game.Moves) + 1
		}
		if middle != g.Division.Middle || end != g.Division.End {
			t.Errorf("%s: got %d %d, Lichess has %+v", g.ID, middle, end, g.Division)
		}
	}
}

// input builds the engine's view by hand: for each position, "cp move" or
// "#n move" of the two best lines, from White's side.
func input(t *testing.T, pgn string, positions ...[]string) Input {
	t.Helper()
	in := Input{Game: game(t, pgn)}
	if len(positions) != len(in.Game.Moves)+1 {
		t.Fatalf("%d positions for %d moves", len(positions), len(in.Game.Moves))
	}
	for i, lines := range positions {
		var c []Candidate
		for _, l := range lines {
			f := strings.Fields(l)
			var e Eval
			if v, ok := strings.CutPrefix(f[0], "#"); ok {
				json.Unmarshal([]byte(v), &e.Mate)
				e.IsMate = true
			} else {
				json.Unmarshal([]byte(f[0]), &e.CP)
			}
			pos, line := *in.before(i), []chess.Move{}
			for _, san := range f[1:] {
				m, err := pos.ParseSAN(san)
				if err != nil {
					t.Fatal(err)
				}
				line = append(line, m)
				pos, _ = pos.Play(m)
			}
			c = append(c, Candidate{Eval: e, Line: line})
		}
		in.Positions = append(in.Positions, c)
	}
	return in
}

func TestLabels(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Input
		want []Label
		says string // a part of the last comment
	}{
		{"book, then a blunder that allows mate", input(t, "1. f3 e5 2. g4 Qh4#",
			[]string{"30 e4", "20 d4"}, []string{"-40 e5", "-30 d5"}, []string{"-40 e4", "-60 d3"},
			[]string{"#-1 Qh4", "-90 d5"}, nil),
			[]Label{Book, Book, Blunder, Best}, "Checkmate"},
		{"a miss after a blunder", input(t, "[FEN \"3qk3/8/8/8/8/8/3R4/3RK3 b - - 0 1\"]\n\n1... Qh4+ 2. Kf1 *",
			[]string{"0 Qxd2+ Rxd2", "900 Ke7"}, []string{"0 Rf2", "0 Ke2"}, []string{"0 Qh1+"}),
			[]Label{Excellent, Excellent}, "engine's choice"},
		{"an only move is great", input(t, "[FEN \"4k3/8/8/8/8/2p5/8/K7 w - - 0 1\"]\n\n1. Kb1 *",
			[]string{"0 Kb1", "-900 Ka2"}, []string{"0 Kd7"}),
			[]Label{Great}, "holds"},
		{"a free piece is not great", input(t, "[FEN \"4k3/8/8/3q4/4P3/8/8/2K5 w - - 0 1\"]\n\n1. exd5 *",
			[]string{"500 exd5", "-900 Kb1"}, []string{"500 Kd7"}),
			[]Label{Best}, "first choice"},
	} {
		res := Run(c.in)
		var got []Label
		for _, m := range res.Moves {
			got = append(got, m.Label)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		if last := res.Moves[len(res.Moves)-1].Comment; !strings.Contains(last, c.says) {
			t.Errorf("%s: the comment is %q", c.name, last)
		}
	}
}

func TestBrilliant(t *testing.T) {
	// The end of Morphy's opera game: the queen goes, and it is mate.
	fen := "[FEN \"4kb1r/p2n1ppp/4q3/4p1B1/4P3/1Q6/PPP2PPP/2KR4 w k - 0 16\"]\n[Result \"1-0\"]\n\n"
	in := input(t, fen+"16. Qb8+ Nxb8 17. Rd8# 1-0",
		[]string{"#2 Qb8+ Nxb8 Rd8#", "150 Qxe6+"}, []string{"#1 Nxb8 Rd8#"}, []string{"#1 Rd8#", "-300 h3"}, nil)
	res := Run(in)
	if res.Moves[0].Label != Brilliant || !strings.Contains(res.Moves[0].Comment, "queen") {
		t.Errorf("got %s, %q", res.Moves[0].Label, res.Moves[0].Comment)
	}
	if res.Moves[1].Label != Forced {
		t.Errorf("the reply is %s", res.Moves[1].Label)
	}
	// Just leaving the queen there is no sacrifice when it loses.
	in = input(t, fen+"16. Qb8+ *", []string{"150 Qxe6+", "-900 Qb8+"}, []string{"-900 Nxb8"})
	if l := Run(in).Moves[0].Label; l != Blunder {
		t.Errorf("got %s", l)
	}
}

func TestTurning(t *testing.T) {
	in := input(t, "[Result \"0-1\"]\n\n1. a3 a6 2. b3 b6 3. c3 c6 0-1",
		[]string{"30 e4"}, []string{"0 e5"}, []string{"0 e4"}, []string{"-300 e5"},
		[]string{"-300 e4"}, []string{"-900 e5"}, []string{"-900 e4"})
	if got := Run(in).Turning; got != 3 {
		t.Errorf("got ply %d, want 3", got)
	}
}

func TestChoices(t *testing.T) {
	// Three lines in, three choices out, best first; a third line leaves the label alone.
	in := input(t, "1. e4 *", []string{"30 e4", "20 d4", "#3 Nf3"}, []string{"-30 e5"})
	m := Run(in).Moves[0]
	want := []Choice{{"e4", "e2e4", Eval{CP: 30}}, {"d4", "d2d4", Eval{CP: 20}}, {"Nf3", "g1f3", Eval{Mate: 3, IsMate: true}}}
	if !slices.Equal(m.Choices, want) {
		t.Errorf("got %+v", m.Choices)
	}
	two := input(t, "1. e4 *", []string{"30 e4", "20 d4"}, []string{"-30 e5"})
	if l := Run(two).Moves[0].Label; l != m.Label {
		t.Errorf("label %s with three lines, %s with two", m.Label, l)
	}
}
