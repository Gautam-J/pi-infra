package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

func TestPuzzlesForHim(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	db := store.New(pool, nil)
	if r, err := db.PuzzleRating(ctx); r != 0 || err != nil {
		t.Errorf("a rating without a game: %d, %v", r, err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// The newest first: one against the computer, Chess.com, and then Lichess.
	for i, g := range []struct {
		source string
		rated  bool
		rating int
	}{{"lichess", false, 1500}, {"chesscom", true, 450}, {"lichess", true, 1132}, {"lichess", true, 1196}, {"lichess", true, 1100}, {"lichess", true, 1045}, {"lichess", true, 1149}, {"lichess", true, 1500}, {"lichess", true, 2000}} {
		exec(`insert into chess.games (source, source_id, pgn, moves_hash, white, black, white_rating, my_color, rated, played_at, result, ply_count)
			values ($1, $2, $2, $2, 'me', 'x', $3, 'white', $4, now() - make_interval(days => $5), '1-0', 2)`, g.source, fmt.Sprint(i), g.rating, g.rated, i)
	}
	if r, err := db.PuzzleRating(ctx); r != 1124 || err != nil {
		t.Errorf("his rating is %d, %v", r, err)
	}

	pin := store.Puzzle{FEN: "x", Last: "e2e4", Moves: []string{"e7e5"}, Themes: []string{"middlegame", "pin"}, Theme: "pin", Level: "easier"}
	var list []store.Puzzle
	for i, r := range []int{1020, 1350, 1130, 1200} {
		p := pin
		p.ID, p.Rating = fmt.Sprint("p", i), r
		list = append(list, p)
	}
	if n, err := db.AddPuzzles(ctx, list); n != 4 || err != nil {
		t.Fatal(n, err)
	}
	fresh, err := db.FreshPuzzles(ctx, "middlegame", "easier", 1124, 10)
	if err != nil || len(fresh) != 4 || fresh[0].Rating != 1130 || fresh[3].Rating != 1350 {
		t.Errorf("not the closest first: %+v, %v", fresh, err)
	}
	// A pin puzzle that came for the middlegame counts there, and an unknown
	// theme changes nothing.
	for _, theme := range []string{"middlegame", "middlegame", "fork", ""} {
		if err := db.Attempt(ctx, "p2", theme, 0, 0, true, 1000, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for theme, want := range map[string]int{"middlegame": 2, "pin": 2, "fork": 0} {
		if got, err := db.PuzzleResults(ctx, theme); len(got) != want || err != nil {
			t.Errorf("%s: %d tries, want %d, %v", theme, len(got), want, err)
		}
	}
}

func TestNewMistakesCountMore(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	db := store.New(pool, nil)
	// Forty old games lost a lot to pins, the five newest something to forks.
	for i := range 45 {
		theme, loss := "pin", 8
		if i == 44 {
			loss = 45 // the worst of all, and the oldest
		}
		if i < 5 {
			theme, loss = "fork", 40
		}
		var id int64
		if err := pool.QueryRow(ctx, `insert into chess.games (source, source_id, pgn, moves_hash, white, black, my_color, played_at, result, ply_count)
			values ('pgn', $1, $1, $1, 'me', 'x', 'white', now() - make_interval(days => $2), '0-1', 1) returning id`, fmt.Sprint(i), i*10).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, sql := range []string{
			`insert into chess.reviews (game_id, status, finished_at) values ($1, 'done', now()) on conflict (game_id) do update set status = 'done', finished_at = now()`,
			`insert into chess.moves (game_id, ply, color, san, uci, best_uci, fen_before, white_win, label, accuracy, loss) values ($1, 1, 'white', 'e4', 'e2e4', 'd2d4', 'x', 50, 'blunder', 10, 20)`,
		} {
			if _, err := pool.Exec(ctx, sql, id); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := pool.Exec(ctx, `insert into chess.mistakes (game_id, ply, label, theme, side, phase, loss, drill) values ($1, 1, 'blunder', $2, 'missed', 'opening', $3, true)`, id, theme, loss); err != nil {
			t.Fatal(err)
		}
	}
	weak, err := db.Weaknesses(ctx, 60)
	if err != nil || len(weak) != 2 {
		t.Fatal(weak, err)
	}
	if weak[0].Theme != "fork" || weak[0].Cost != 200 || weak[1].Cost != 357 || weak[1].Count != 40 || weak[0].Weight < weak[1].Weight {
		t.Errorf("got %+v", weak)
	}
	// His own positions too: the new ones, and not the worst one of long ago.
	// One that is due goes before them all.
	drills, err := db.Drills(ctx, "", time.Now(), 4)
	if err != nil || len(drills) != 4 || drills[0].Theme != "fork" || drills[3].Theme != "fork" {
		t.Errorf("drills %+v, %v", drills, err)
	}
	old := drills[0].GameID + 40
	if err := db.Attempt(ctx, "", "", old, 1, false, 1000, time.Now().AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}
	if drills, err = db.Drills(ctx, "", time.Now(), 4); err != nil || drills[0].GameID != old {
		t.Errorf("the due one is not first: %+v, %v", drills, err)
	}
	// Its examples start with the newest too.
	if e := weak[1].Examples; len(e) != 5 || e[0].PlayedAt.Before(e[4].PlayedAt) {
		t.Errorf("examples %+v", e)
	}
}
