package chess

import (
	"strings"
	"testing"
)

func perft(p *Position, depth int) int {
	moves := p.LegalMoves()
	if depth == 1 {
		return len(moves)
	}
	n := 0
	for _, m := range moves {
		q := p.play(m)
		n += perft(&q, depth-1)
	}
	return n
}

// The counts are the published ones of the Chess Programming Wiki.
func TestPerft(t *testing.T) {
	for _, c := range []struct {
		fen   string
		nodes []int
	}{
		{StartFEN, []int{20, 400, 8902, 197281}},
		{"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", []int{48, 2039, 97862}},
		{"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", []int{14, 191, 2812, 43238}},
		{"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", []int{6, 264, 9467}},
		{"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", []int{44, 1486, 62379}},
	} {
		p, err := ParseFEN(c.fen)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range c.nodes {
			if got := perft(&p, i+1); got != want {
				t.Errorf("%s depth %d: got %d, want %d", c.fen, i+1, got, want)
			}
		}
	}
}

func TestSANRoundTrip(t *testing.T) {
	for _, fen := range []string{
		StartFEN,
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
		"7k/8/8/3Q1Q2/8/3Q1Q2/8/K7 w - - 0 1",
	} {
		p, err := ParseFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, m := range p.LegalMoves() {
			san := p.SAN(m)
			if seen[san] {
				t.Errorf("%s: two moves are %s", fen, san)
			}
			seen[san] = true
			back, err := p.ParseSAN(san)
			if err != nil || back != m {
				t.Errorf("%s: %s parses to %v, %v", fen, san, back, err)
			}
			if u, err := p.ParseUCI(m.UCI()); err != nil || u != m {
				t.Errorf("%s: %s parses to %v, %v", fen, m.UCI(), u, err)
			}
		}
	}
}

func TestBadFEN(t *testing.T) {
	for _, fen := range []string{"", "8/8/8/8/8/8/8/8 w - - 0 1", "rnbqkbnr/ppppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"P6k/8/8/8/8/8/8/K7 w - - 0 1", "k7/8/8/8/8/8/8/KQQQQQQQQ w - - 0 1", "4k3/8/8/8/8/8/4Q3/4K3 w - - 0 1"} {
		if _, err := ParseFEN(fen); err == nil {
			t.Errorf("%q: no error", fen)
		}
	}
}

func TestParsePGN(t *testing.T) {
	g, err := ParsePGN(`[White "A \"x\""]
[Result "1-0"]

1. e4 {[%clk 0:09:58.5] fine} e5 $1 2.Nf3 (2. f4 exf4 (2... d5) 3. Nf3) 2... Nc6!? ; rest
3. Bb5 a6 4. Ba4 Nf6 5. 0-0 Nxe4 1-0`)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Moves) != 10 || g.Tags["White"] != `A "x"` || g.Moves[0].ClockMS != 598500 || g.Moves[1].ClockMS != -1 {
		t.Fatalf("got %d moves, tags %v, clock %d", len(g.Moves), g.Tags, g.Moves[0].ClockMS)
	}
	if g.Moves[8].SAN != "O-O" || g.Result != "1-0" {
		t.Errorf("got %s %s", g.Moves[8].SAN, g.Result)
	}
	for _, bad := range []string{"", "hello", "1. e4 e5 2. Ke3", "1. e4 {never ends", "[Variant \"Atomic\"]\n\n1. e4"} {
		if _, err := ParsePGN(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestSplitPGN(t *testing.T) {
	two := "[White \"A\"]\r\n\r\n1. e4 e5 *\r\n\r\n[White \"B\"]\r\n\r\n1. d4 *\r\n"
	if got := SplitPGN(two); len(got) != 2 || !strings.Contains(got[1], "d4") {
		t.Errorf("got %q", got)
	}
	if got := SplitPGN("1. e4 e5"); len(got) != 1 {
		t.Errorf("got %q", got)
	}
}

func TestExchange(t *testing.T) {
	for _, c := range []struct {
		fen, move string
		want      int
	}{
		{"4k3/8/3p4/4p3/8/5N2/8/4K3 w - - 0 1", "f3e5", 1 - 3}, // knight for pawn
		{"4k3/8/8/4p3/8/5N2/8/4K3 w - - 0 1", "f3e5", 1},
		{"4k3/8/3p4/4r3/8/5N2/8/4K3 w - - 0 1", "f3e5", 5 - 3},
		{"3rk3/8/8/3r4/8/8/3R4/3RK3 w - - 0 1", "d2d5", 5},
	} {
		p, _ := ParseFEN(c.fen)
		m, err := p.ParseUCI(c.move)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Exchange(m); got != c.want {
			t.Errorf("%s %s: got %d, want %d", c.fen, c.move, got, c.want)
		}
	}
}
