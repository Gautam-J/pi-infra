package insights

import (
	"fmt"
	"testing"
	"time"
)

func TestNowAndLines(t *testing.T) {
	day := func(d, h int) time.Time { return time.Date(2027, 1, d, h, 0, 0, 0, time.UTC) }
	n := func(v int) *int { return &v }
	game := func(id int64, source, speed string, rated bool, at time.Time, after *int) *Game {
		return &Game{ID: id, Source: source, Speed: speed, Rated: rated, PlayedAt: at, Color: "white", Outcome: "win", EndedBy: "mate", MyRating: n(1), After: after}
	}
	all := []*Game{
		game(1, "chesscom", "rapid", true, day(1, 9), n(520)),
		game(2, "chesscom", "blitz", false, day(1, 10), n(800)), // unrated
		game(3, "lichess", "rapid", true, day(1, 11), n(1199)),
		game(4, "lichess", "correspondence", false, day(1, 12), n(1500)), // against the computer
		game(5, "chesscom", "rapid", true, day(2, 9), n(533)),
		game(6, "lichess", "rapid", true, day(2, 9), nil), // no change known
	}
	last, old := day(2, 10), day(1, 10)
	show := func(l []Rating) (s string) {
		for _, r := range l {
			s += fmt.Sprintf("%s %s %d %s %v;", r.Source, r.Speed, r.Value, r.AsOf.Format("2T15"), r.Provisional)
		}
		return s
	}
	for _, x := range []struct {
		name  string
		known []Rating
		want  string
	}{
		{"both sites answered", []Rating{{Source: "lichess", Speed: "rapid", Value: 1199, Provisional: true, AsOf: day(2, 12)}, {Source: "chesscom", Speed: "rapid", Value: 540, Last: &last, AsOf: day(2, 12)}},
			"chesscom rapid 540 2T12 false;lichess rapid 1199 2T12 true;"},
		{"an old copy of Chess.com", []Rating{{Source: "chesscom", Speed: "rapid", Value: 520, Last: &old, AsOf: day(2, 12)}},
			"chesscom rapid 533 2T09 false;lichess rapid 1199 1T11 false;"},
		{"no answer yet", nil, "chesscom rapid 533 2T09 false;lichess rapid 1199 1T11 false;"},
		{"Lichess was silent since", []Rating{{Source: "lichess", Speed: "rapid", Value: 1100, Provisional: true, AsOf: day(1, 10)}, {Source: "lichess", Speed: "blitz", Value: 1000, AsOf: day(1, 10)}},
			"chesscom rapid 533 2T09 false;lichess blitz 1000 1T10 false;lichess rapid 1199 1T11 true;"},
	} {
		if got := show(Now(all, x.known)); got != x.want {
			t.Errorf("%s:\n got %s\nwant %s", x.name, got, x.want)
		}
	}
	if got := Now(nil, nil); got == nil || len(got) != 0 {
		t.Error("no list for a new player")
	}
	lines := ""
	for _, l := range Compute(all, Filter{}, time.UTC).Ratings {
		lines += l.Key + " " + l.Speed
		for _, p := range l.Points {
			lines += fmt.Sprintf(" %.0f", p.Value)
		}
		lines += ";"
	}
	if lines != "chesscom rapid 520 533;lichess rapid 1199;" {
		t.Errorf("lines: %s", lines)
	}
}
