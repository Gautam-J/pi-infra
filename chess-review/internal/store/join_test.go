package store_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

// The tags that the page of Chess.com gives, and those of its API, for one game.
const (
	pageTags = "[Event \"Live Chess\"]\n[Site \"Chess.com\"]\n[Date \"2027.01.02\"]\n[White \"Viola\"]\n[Black \"Me\"]\n[Result \"0-1\"]\n[TimeControl \"600+5\"]\n[WhiteElo \"503\"]\n[BlackElo \"533\"]\n[EndTime \"%s\"]\n[Link \"https://www.chess.com/game/live/1916\"]\n\n1. e4 e5 2. Nf3 Nc6 0-1"
	apiTags  = "[Event \"Live Chess\"]\n[Site \"Chess.com\"]\n[Date \"2027.01.02\"]\n[White \"Viola\"]\n[Black \"Me\"]\n[Result \"0-1\"]\n[UTCDate \"2027.01.02\"]\n[UTCTime \"%s\"]\n[TimeControl \"600+5\"]\n[EndTime \"%s\"]\n[Link \"https://www.chess.com/game/live/175b-uuid\"]\n\n1. e4 {[%%clk 0:09:58]} 1... e5 {[%%clk 0:09:50]} 2. Nf3 {[%%clk 0:09:55]} 2... Nc6 {[%%clk 0:09:45]} 0-1"
)

func site(id, start, end string) store.NewGameInput {
	t, _ := time.Parse("2006-01-02 15:04:05", "2027-01-02 "+start)
	yes, w, b, acc := true, 503, 533, 81.5
	return store.NewGameInput{Source: "chesscom", SourceID: id, URL: "https://www.chess.com/game/live/" + id, PGN: fmt.Sprintf(apiTags, start, end), Speed: "rapid", Rated: &yes,
		TimeControl: "600+5", PlayedAt: t, White: "Viola", Black: "Me", WhiteRating: &w, BlackRating: &b, EndedBy: "resign", SiteAccuracy: [2]*float64{nil, &acc}}
}

func paste(pgn string) store.NewGameInput {
	return store.NewGameInput{Source: "pgn", PGN: pgn, White: "Viola", Black: "Me", PlayedAt: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), TimeControl: "600+5"}
}

type bench struct {
	t    *testing.T
	pool *pgxpool.Pool
	db   *store.Store
}

func newBench(t *testing.T) bench {
	pool := testdb.New(t)
	return bench{t, pool, store.New(pool, map[string]string{"chesscom": "me"})}
}

func (b bench) add(in store.NewGameInput) (int64, bool) {
	b.t.Helper()
	id, added, err := b.db.AddGame(context.Background(), in, store.Asked)
	if err != nil {
		b.t.Fatal(err)
	}
	return id, added
}

func (b bench) review(j *store.Job) {
	b.t.Helper()
	g, err := chess.ParsePGN(j.PGN)
	if err != nil {
		b.t.Fatal(err)
	}
	res := review.Result{Moves: make([]review.Move, len(g.Moves))}
	for i := range res.Moves {
		res.Moves[i].Label = "blunder"
	}
	if err := b.db.SaveReview(context.Background(), j.GameID, g, j.TimeControl, res, "test", review.Budget{},
		[]store.Mistake{{Ply: 2, Label: "blunder", Theme: "fork", Side: "missed", Phase: "opening", Loss: 20, Drill: true}}); err != nil {
		b.t.Fatal(err)
	}
}

func (b bench) next() *store.Job {
	b.t.Helper()
	j, err := b.db.Next(context.Background())
	if err != nil {
		b.t.Fatal(err)
	}
	return j
}

func (b bench) one(q string, args ...any) (v string) {
	b.t.Helper()
	if err := b.pool.QueryRow(context.Background(), q, args...).Scan(&v); err != nil {
		b.t.Fatalf("%s: %v", q, err)
	}
	return v
}

const all = `select coalesce(string_agg(g.id || ' ' || source || ' ' || coalesce(r.status, '-'), ', ' order by g.id), '') from chess.games g left join chess.reviews r on r.game_id = g.id`

func TestPasteThenImport(t *testing.T) {
	for _, when := range []string{"queued", "running", "done"} {
		t.Run(when, func(t *testing.T) {
			b := newBench(t)
			id, _ := b.add(paste(fmt.Sprintf(pageTags, "9:28:40 GMT+0000")))
			var j *store.Job
			if when != "queued" {
				j = b.next()
			}
			if when == "done" {
				b.review(j)
				if err := b.exec(`insert into chess.attempts (game_id, ply, theme, solved) values ($1, 2, 'fork', true)`, id); err != nil {
					t.Fatal(err)
				}
			}
			got, added := b.add(site("u1", "09:01:26", "09:28:40"))
			if got != id || !added {
				t.Fatalf("id %d, added %v; want %d", got, added, id)
			}
			if when == "running" {
				b.review(j)
			}
			if when == "queued" {
				b.review(b.next())
			}
			if s := b.one(all); s != fmt.Sprintf("%d chesscom done", id) {
				t.Errorf("games: %s", s)
			}
			if s := b.one(`select concat_ws('|', source_id, url, speed, rated, played_at at time zone 'utc', white_rating, black_rating, ended_by, my_color, site_black_accuracy, result) from chess.games`); s !=
				"u1|https://www.chess.com/game/live/u1|rapid|t|2027-01-02 09:01:26|503|533|resign|black|81.50|0-1" {
				t.Errorf("details: %s", s)
			}
			if s := b.one(`select string_agg(clock_ms || '/' || spent_ms, ' ' order by ply) from chess.moves`); s != "598000/2000 590000/10000 595000/8000 585000/10000" {
				t.Errorf("clocks: %s", s)
			}
			if when == "done" && b.one(`select count(*)::text from chess.attempts`) != "1" {
				t.Error("what he practised is gone")
			}
			// The same import again, and the same text pasted again.
			if got, added := b.add(site("u1", "09:01:26", "09:28:40")); got != id || added {
				t.Errorf("again: %d %v", got, added)
			}
			if got, added := b.add(paste(fmt.Sprintf(pageTags, "9:28:40 GMT+0000"))); got != id || added {
				t.Errorf("pasted again: %d %v", got, added)
			}
			if j := b.next(); j != nil {
				t.Errorf("a review waits: %+v", j)
			}
		})
	}
}

func (b bench) exec(q string, args ...any) error {
	_, err := b.pool.Exec(context.Background(), q, args...)
	return err
}

func TestTwoGamesWithTheSameMoves(t *testing.T) {
	b := newBench(t)
	a1, _ := b.add(site("u1", "09:01:26", "09:28:40"))
	a2, added := b.add(site("u2", "11:00:00", "11:05:00"))
	if a1 == a2 || !added {
		t.Error("two games of the site became one")
	}
	for _, x := range []struct {
		name, pgn string
		same      bool
	}{
		{"the end of this one", fmt.Sprintf(pageTags, "9:28:40 GMT+0000"), true},
		{"in the time of India", fmt.Sprintf(pageTags, "14:58:40 GMT+0530"), true},
		{"the end of another one", fmt.Sprintf(pageTags, "7:10:00 GMT+0000"), false},
		{"another day", "[White \"Viola\"]\n[Black \"Me\"]\n[Date \"2026.12.25\"]\n\n1. e4 e5 2. Nf3 Nc6 *", false},
		{"a day off, as in another zone", "[White \"Viola\"]\n[Black \"Me\"]\n[Date \"2027.01.03\"]\n\n1. e4 e5 2. Nf3 Nc6 *", true},
		{"no date", "[White \"Viola\"]\n[Black \"Me\"]\n\n1. e4 e5 2. Nf3 Nc6 *", true},
		{"another result", "[White \"Viola\"]\n[Black \"Me\"]\n[Result \"1-0\"]\n\n1. e4 e5 2. Nf3 Nc6 1-0", false},
		{"its start", "[White \"Viola\"]\n[Black \"Me\"]\n[UTCDate \"2027.01.02\"]\n[UTCTime \"09:01:26\"]\n\n1. e4 e5 2. Nf3 Nc6 *", true},
		{"another start", "[White \"Viola\"]\n[Black \"Me\"]\n[UTCDate \"2027.01.02\"]\n[UTCTime \"08:01:26\"]\n\n1. e4 e5 2. Nf3 Nc6 *", false},
		{"its address", "[White \"Viola\"]\n[Black \"Me\"]\n[UTCDate \"2027.01.01\"]\n[UTCTime \"08:01:26\"]\n[Link \"https://www.chess.com/game/live/u1\"]\n\n1. e4 e5 2. Nf3 Nc6 *", true},
	} {
		t.Run(x.name, func(t *testing.T) {
			b := newBench(t)
			p, _ := b.add(paste(x.pgn))
			if id, _ := b.add(site("u1", "09:01:26", "09:28:40")); (id == p) != x.same {
				t.Errorf("joined: %v, want %v", id == p, x.same)
			}
			// The other way round.
			b = newBench(t)
			p, _ = b.add(site("u1", "09:01:26", "09:28:40"))
			if id, added := b.add(paste(x.pgn)); (id == p) != x.same || added == x.same {
				t.Errorf("pasted after the import: same %v, added %v, want %v", id == p, added, x.same)
			}
		})
	}
}

// Pairs from before this version.
func TestJoinDoubles(t *testing.T) {
	for _, x := range []struct {
		name      string
		practised string // the source of the game that he practised on
		reviewed  string
		keeps     string
	}{
		{"nothing done yet", "", "", "pgn"},
		{"the pasted one has its review", "", "pgn", "pgn"},
		{"the other one has its review", "", "chesscom", "chesscom"},
		{"both, and he practised on the other one", "chesscom", "both", "chesscom"},
		{"both, and he practised on the pasted one", "pgn", "both", "pgn"},
	} {
		t.Run(x.name, func(t *testing.T) {
			ctx := context.Background()
			b := newBench(t)
			ids := map[string]int64{}
			ids["pgn"], _ = b.add(paste(fmt.Sprintf(pageTags, "9:28:40 GMT+0000")))
			// As the version before stored it.
			b.exec(`update chess.games set moves_hash = 'x' where id = $1`, ids["pgn"])
			ids["chesscom"], _ = b.add(site("u1", "09:01:26", "09:28:40"))
			b.exec(`update chess.games set moves_hash = (select moves_hash from chess.games where id = $2) where id = $1`, ids["pgn"], ids["chesscom"])
			for {
				j := b.next()
				if j == nil {
					break
				}
				if x.reviewed == "both" || ids[x.reviewed] == j.GameID {
					b.review(j)
				}
			}
			if x.practised != "" {
				b.exec(`insert into chess.attempts (game_id, ply, theme, solved) values ($1, 2, 'fork', true)`, ids[x.practised])
				b.exec(`update chess.mistakes set stage = 1, due_on = '2027-01-05' where game_id = $1`, ids[x.practised])
			}
			if n, err := b.db.JoinDoubles(ctx); err != nil || n != 1 {
				t.Fatalf("joined %d, %v", n, err)
			}
			if s := b.one(`select string_agg(id || ' ' || source || ' ' || source_id || ' ' || ended_by, ',') from chess.games`); s != fmt.Sprintf("%d chesscom u1 resign", ids[x.keeps]) {
				t.Errorf("games: %s", s)
			}
			if x.practised != "" && b.one(`select (select count(*) from chess.attempts) || ' ' || (select stage || ' ' || due_on from chess.mistakes)`) != "1 1 2027-01-05" {
				t.Error("what he practised is gone")
			}
			if n, err := b.db.JoinDoubles(ctx); err != nil || n != 0 {
				t.Errorf("again: %d, %v", n, err)
			}
			if id, added := b.add(site("u1", "09:01:26", "09:28:40")); id != ids[x.keeps] || added {
				t.Error("an import brings it back")
			}
		})
	}
}

// A game with notes of his own keeps them, and the numbers of Insights and
// Coach count a joined game once.
func TestJoinedGameCountsOnce(t *testing.T) {
	b := newBench(t)
	noted := strings.Replace(fmt.Sprintf(pageTags, "9:28:40 GMT+0000"), "1. e4 e5", "1. e4 {my own note} 1... e5", 1)
	id, _ := b.add(paste(noted))
	b.review(b.next())
	b.add(site("u1", "09:01:26", "09:28:40"))
	if s := b.one(`select pgn from chess.games where id = $1`, id); !strings.Contains(s, "my own note") {
		t.Error("his note is gone")
	}
	st, err := b.db.Status(context.Background())
	if err != nil || st.Total != 1 || st.Done != 1 {
		t.Errorf("%+v, %v", st, err)
	}
	if s := b.one(`select (select count(*) from chess.moves) || ' ' || (select count(*) from chess.mistakes) || ' ' || (select count(*) from chess.reviews)`); s != "4 1 1" {
		t.Errorf("rows: %s", s)
	}
}
