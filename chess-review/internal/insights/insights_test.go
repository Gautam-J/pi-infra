package insights

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

var zone = time.FixedZone("IST", 5*3600+1800)

func at(day, hour, minute int) time.Time { return time.Date(2026, 1, day, hour, minute, 0, 0, zone) }

// mk makes a game from a text: for each half-move "san label win", where win
// is his chance after it. He has White, so he plays the even ones from 0.
func mk(id int64, when time.Time, outcome, ended string, moves ...string) *Game {
	g := &Game{ID: id, Source: "chesscom", PlayedAt: when, Color: "white", Outcome: outcome, EndedBy: ended, Opponent: "Rival", Opening: "Italian Game",
		BaseMS: 600000, Plies: len(moves), Reviewed: len(moves) > 0}
	before := startWin
	for i, t := range moves {
		var m Move
		var spent, clock int64 = -1, -1
		n, _ := fmt.Sscan(t, &m.SAN, &m.Label, &m.Win, &spent, &clock)
		m.Ply, m.Mine = i+1, i%2 == 0
		if m.Mine {
			m.Loss = max(0, before-m.Win)
		} else {
			m.Loss = max(0, m.Win-before)
		}
		if n > 3 {
			m.SpentMS, m.ClockMS = &spent, &clock
		}
		before = m.Win
		g.Moves = append(g.Moves, m)
	}
	if len(moves) > 0 {
		g.Phases = []Phase{{Name: "opening", From: 1, To: 4}, {Name: "middlegame", From: 5, To: len(moves)}}
	}
	return g
}

func TestCompute(t *testing.T) {
	games := []*Game{
		// Won position, thrown away by stalemate.
		mk(1, at(1, 9, 0), "draw", "stalemate",
			"e4 book 52 3000 597000", "e5 book 52", "O-O best 53 20000 577000", "Nc6 blunder 85", "Nxe5 best 85 4000 573000", "a6 excellent 86",
			"Qh5 mistake 72 2000 40000", "g6 best 72", "Qg7 blunder 50 1000 39000"),
		// Lost position, saved: a blunder, right after it one more, then a gift.
		mk(2, at(1, 9, 30), "win", "mate",
			"e4 book 52", "e5 book 52", "Nf3 blunder 30", "d5 best 30", "Bc4 mistake 15", "Qd1 blunder 70", "Qxd1 best 71", "a6 best 71", "Qd8# best 97.5"),
		mk(3, at(1, 10, 15), "loss", "time"),
		mk(4, at(1, 10, 50), "loss", "mate"),
		mk(5, at(2, 20, 0), "win", "resign"),
	}
	r := Compute(games, Filter{}, zone)
	if r.Games != 5 || r.Reviewed != 2 || r.Total != (Score{"total", 5, 2, 1, 2}) {
		t.Errorf("got %d games, %d reviewed, %+v", r.Games, r.Reviewed, r.Total)
	}
	a := r.Advantage
	if a.Won != 2 || a.Converted != 1 || len(a.Slips) != 1 || a.Slips[0].SAN != "Qg7" || a.Slips[0].Ply != 9 || a.Slips[0].Peak != 85 {
		t.Errorf("won positions: %+v", a)
	}
	if a.Lost != 1 || a.Saved != 1 || a.Saves[0].GameID != 2 || a.Saves[0].SAN != "Qd1" {
		t.Errorf("lost positions: %+v", a)
	}
	// Gifts: Nc6 and Qd1, both taken.
	if r.Gifts != (Pair{2, 2}) {
		t.Errorf("gifts: %+v", r.Gifts)
	}
	// Right after a big mistake: Qg7 after Qh5, Bc4 after Nf3, Qxd1 after Bc4.
	if r.After.Moves != 3 || r.After.Big != 2 || r.Others.Big != 2 {
		t.Errorf("after %+v, others %+v", r.After, r.Others)
	}
	if r.Trouble.Moves != 2 || r.Trouble.Big != 2 || r.Calm.Moves != 2 || r.Timed != 1 {
		t.Errorf("trouble %+v, calm %+v, timed %d", r.Trouble, r.Calm, r.Timed)
	}
	if r.Castled[0].Games != 1 || r.Castled[2].Games != 1 {
		t.Errorf("castled: %+v", r.Castled)
	}
	for i, want := range []int{2, 1, 1, 1} { // day 1: four games in one sitting; day 2: one
		if r.Session[i].Games != want {
			t.Errorf("sitting place %d: %d games, want %d", i+1, r.Session[i].Games, want)
		}
	}
	if r.Rebound.Games != 1 || r.Rebound.Losses != 1 {
		t.Errorf("rebound: %+v", r.Rebound)
	}
	if r.Hours[1].Games != 4 || r.Hours[3].Games != 1 {
		t.Errorf("hours: %+v", r.Hours)
	}
	sum := 0
	for _, p := range r.Pieces {
		sum += p.Moves
	}
	if sum != r.After.Moves+r.Others.Moves {
		t.Errorf("pieces count %d moves, the others %d", sum, r.After.Moves+r.Others.Moves)
	}
	if last := Compute(games, Filter{Last: 2}, zone); last.Games != 2 || last.Total.Wins != 1 || last.Session[3].Games != 1 {
		t.Errorf("the last two: %+v", last.Total)
	}
	if none := Compute(games, Filter{Color: "black"}, zone); none.Games != 0 || len(none.Findings) != 0 || none.Accuracy != nil {
		t.Errorf("no games: %+v", none)
	}
	if empty := Compute(nil, Filter{}, zone); empty.Games != 0 {
		t.Error("no games at all")
	}
}

func TestFindingsNeedEnough(t *testing.T) {
	throw := func(id int64) *Game {
		return mk(id, at(1, 9, 0).AddDate(0, 0, int(id)), "draw", "stalemate", "e4 book 52", "e5 blunder 90", "Nf3 best 90", "a6 best 90", "Qg7 blunder 50")
	}
	hold := func(id int64) *Game {
		return mk(id, at(1, 9, 0).AddDate(0, 0, int(id)), "win", "resign", "e4 book 52", "e5 blunder 90", "Nf3 best 90", "a6 best 90")
	}
	var games []*Game
	for i := range int64(7) {
		games = append(games, throw(i+1))
	}
	has := func(r *Report, key string) *Finding {
		for i := range r.Findings {
			if r.Findings[i].Key == key {
				return &r.Findings[i]
			}
		}
		return nil
	}
	if f := has(Compute(games, Filter{}, zone), "convert"); f != nil {
		t.Errorf("seven games are too few: %+v", f)
	}
	for i := range int64(5) {
		games = append(games, hold(i+20))
	}
	f := has(Compute(games, Filter{}, zone), "convert")
	if f == nil || f.Good || !strings.Contains(f.Text, "12 games and won 5") || !strings.Contains(f.Text, "7 of the others ended in stalemate") {
		t.Errorf("got %+v", f)
	}
	if clear(5, 10, 4, 10) || !clear(30, 100, 10, 100) || clear(3, 3, 0, 100) {
		t.Error("the test of two shares is wrong")
	}
}

func TestLook(t *testing.T) {
	cp := func(n int) *int { return &n }
	moves := []GameMove{
		{Ply: 1, White: true, SAN: "e4", Label: "book", Win: 52, CP: cp(20)},
		{Ply: 2, SAN: "e5", Label: "blunder", Loss: 30, Win: 82, CP: cp(400)},
		{Ply: 3, White: true, SAN: "Qh5", Label: "miss", Loss: 60, Win: 22, CP: cp(-350)},
		{Ply: 4, SAN: "Nf6", Label: "best", Win: 22, CP: cp(-350)},
		{Ply: 5, White: true, SAN: "a3", Label: "good", Loss: 3, Win: 19, CP: cp(-390)},
	}
	n := Look(moves, GameInfo{WhiteName: "You", BlackName: "Rival", Result: "0-1", EndedBy: "resign", Turning: 3, Phases: []Phase{{Name: "opening", From: 1, To: 1}}})
	text := strings.Join(n.Story, " ")
	for _, want := range []string{"level at move 1", "changed hands once", "your 2. Qh5: the chance to win went from 82% to 22%", "Rival won by resignation."} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in %q", want, text)
		}
	}
	if *n.White.ACPL != 263 || *n.Black.ACPL != 190 || n.White.Gifts != (Pair{0, 1}) || n.Black.Gifts != (Pair{1, 1}) || fmt.Sprint(n.Moments) != "[2 3]" {
		t.Errorf("got %+v", n)
	}
	if n := Look(nil, GameInfo{}); len(n.Story) != 0 {
		t.Error("a game without moves has a story")
	}
}

// The mean loss in centipawns must be the one that Lichess gave the three
// games that it analysed.
func TestACPLMatchesLichess(t *testing.T) {
	f, err := os.Open("../../testdata/lichess-games.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type side struct{ Analysis *struct{ Acpl float64 } }
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<22)
	checked := 0
	for s.Scan() {
		var g struct {
			ID       string
			Players  struct{ White, Black side }
			Analysis []struct{ Eval, Mate *int }
		}
		if err := json.Unmarshal(s.Bytes(), &g); err != nil {
			t.Fatal(err)
		}
		if g.Players.White.Analysis == nil {
			continue
		}
		var moves []GameMove
		for i, a := range g.Analysis {
			moves = append(moves, GameMove{Ply: i + 1, White: i%2 == 0, SAN: "x", CP: a.Eval, Mate: a.Mate})
		}
		n := Look(moves, GameInfo{})
		for i, got := range []float64{*n.White.ACPL, *n.Black.ACPL} {
			if want := []float64{g.Players.White.Analysis.Acpl, g.Players.Black.Analysis.Acpl}[i]; math.Abs(got-want) > 1 {
				t.Errorf("%s side %d: got %.0f, Lichess has %.0f", g.ID, i, got, want)
			}
		}
		checked++
	}
	if checked != 3 {
		t.Errorf("checked %d games", checked)
	}
}
