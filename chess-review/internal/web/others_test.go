package web

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
)

// A game between others gets a review like his own, and changes nothing else.
func TestGamesOfOthers(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	add := func(pgn string) map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"pgn": pgn})
		code, out := e.do("POST", "/api/games", string(body))
		if code != 201 {
			t.Fatalf("add: %d %v", code, out)
		}
		return out
	}
	const mine = "[White \"GautamJ02\"]\n[Black \"x\"]\n[Result \"1-0\"]\n[Date \"2026.01.01\"]\n\n1. e4 e5 2. Qh5 Ke7 3. Qxe5# 1-0"
	const opera = "[Event \"Paris \\\"Opera\\\"\"]\n[Site \"Paris\"]\n[Date \"1858.??.??\"]\n[White \"Morphy, Paul\"]\n[Black \"Duke Karl\"]\n[ECO \"C41\"]\n[Result \"1-0\"]\n\n1. e4 e5 2. Nf3 d6 1-0"
	if out := add(mine); out["mine"] != 1.0 {
		t.Errorf("his own: %v", out)
	}
	// What the engine would say: all that matters here is that it is stored.
	reviewed := func(j *store.Job) {
		t.Helper()
		g, err := chess.ParsePGN(j.PGN)
		if err != nil {
			t.Fatal(err)
		}
		res := review.Result{Moves: make([]review.Move, len(g.Moves))}
		var wrong []store.Mistake
		for i := range res.Moves {
			res.Moves[i].Label, res.Moves[i].Loss = "blunder", 20
			if j.MyColor != nil && i%2 == 0 {
				wrong = append(wrong, store.Mistake{Ply: i + 1, Label: "blunder", Theme: "fork", Side: "missed", Phase: "opening", Loss: 20, Drill: true})
			}
		}
		if err := e.store.SaveReview(ctx, j.GameID, g, nil, res, "test", review.Budget{}, wrong); err != nil {
			t.Fatal(err)
		}
	}
	next := func() *store.Job {
		t.Helper()
		j, err := e.store.Next(ctx)
		if err != nil || j == nil {
			t.Fatalf("no review waits: %v", err)
		}
		return j
	}
	reviewed(next())
	pages := []string{"/api/status", "/api/games", "/api/games?outcome=draw", "/api/games?q=paris", "/api/insights", "/api/insights?source=pgn", "/api/coach", "/api/repertoire", "/api/repertoire/drill", "/api/practice"}
	look := func() map[string]any {
		out := map[string]any{}
		for _, p := range pages {
			code, v := e.do("GET", p, "")
			if code != 200 {
				t.Fatalf("%s: %d %v", p, code, v)
			}
			if p == "/api/practice" { // the puzzles are mixed each time
				own := []string{}
				for _, i := range v["items"].([]any) {
					if i := i.(map[string]any); i["kind"] == "own" {
						own = append(own, fmt.Sprint(i["gameId"], "/", i["ply"]))
					}
				}
				v = map[string]any{"own": own}
			}
			out[p] = v
		}
		return out
	}
	before := look()
	if n := before["/api/insights"].(map[string]any)["games"]; n != 1.0 {
		t.Fatalf("his game is not in the insights: %v", n)
	}

	out := add(opera + "\n\n" + strings.Replace(opera, "Morphy, Paul", "Anderssen", 1) + "\n\n" + strings.NewReplacer("1858.??.??", "1859.01.01", "Duke Karl", "gautamj02").Replace(opera))
	if out["added"] != 3.0 || out["mine"] != 1.0 {
		t.Errorf("one of the three is his: %v", out)
	}
	ids := out["ids"].([]any)
	// His own goes first, though it came last.
	j := next()
	if j.MyColor == nil || float64(j.GameID) != ids[2] {
		t.Errorf("first came %+v", j)
	}
	if code, out := e.do("DELETE", fmt.Sprintf("/api/games/%d", j.GameID), ""); code != 409 || out["error"] == "" {
		t.Errorf("delete of his own game: %d %v", code, out)
	}
	// Take his second game away again, so that the pages can be compared.
	if err := e.store.Requeue(ctx, j.GameID); err != nil {
		t.Fatal(err)
	}
	e.exec(`delete from chess.games where id = $1`, j.GameID)

	// The one that he asks for goes before the other, and still after his own.
	first := next()
	if first.MyColor != nil || first.Priority != store.Others {
		t.Errorf("then came %+v", first)
	}
	if code, _ := e.do("POST", fmt.Sprintf("/api/games/%v/review", ids[0]), "{}"); code != 202 {
		t.Errorf("ask: %d", code)
	}
	if first.GameID == int64(ids[0].(float64)) {
		if err := e.store.Requeue(ctx, first.GameID); err != nil {
			t.Fatal(err)
		}
		if first = next(); first == nil {
			t.Fatal("nothing waits")
		}
	}
	id := e.addMine("1. d4 d5 2. c4 *")
	if yes, err := e.store.MoreUrgent(ctx, first); !yes || err != nil {
		t.Errorf("his new game does not go before one of others: %v %v", yes, err)
	}
	e.exec(`delete from chess.games where id = $1`, id)
	reviewed(first)
	second := next()
	reviewed(second)

	if after := look(); !reflect.DeepEqual(before, after) {
		for _, p := range pages {
			if !reflect.DeepEqual(before[p], after[p]) {
				t.Errorf("%s changed:\n%v\n%v", p, before[p], after[p])
			}
		}
	}
	code, list := e.do("GET", "/api/games/others", "")
	games := list["games"].([]any)
	if code != 200 || len(games) != 2 {
		t.Fatalf("the list: %d %v", code, list)
	}
	g := games[1].(map[string]any)
	if g["id"] != ids[0] || g["myColor"] != nil || g["status"] != "done" || fmt.Sprint(g["tags"]) != `map[Black:Duke Karl Date:1858.??.?? Event:Paris "Opera" Result:1-0 Site:Paris White:Morphy, Paul]` {
		t.Errorf("the game: %v", g)
	}
	if out := add(opera); out["added"] != 0.0 || out["ids"].([]any)[0] != ids[0] {
		t.Errorf("the same game again: %v", out)
	}

	// A new review after the first is behind his games too.
	e.do("POST", fmt.Sprintf("/api/games/%v/review", ids[0]), "{}")
	if j := next(); j.Priority != store.OthersAsked {
		t.Errorf("a second review has the priority %d", j.Priority)
	} else {
		// He deletes it while the engine reads it.
		if code, _ := e.do("DELETE", fmt.Sprintf("/api/games/%d", j.GameID), "", "Sec-Fetch-Site", "cross-site"); code != 403 {
			t.Errorf("a delete of a different site: %d", code)
		}
		if code, _ := e.do("DELETE", fmt.Sprintf("/api/games/%d", j.GameID), ""); code != 200 {
			t.Errorf("delete: %d", code)
		}
		if _, err := e.store.MoreUrgent(ctx, j); err != store.ErrNotFound {
			t.Errorf("the review of a deleted game goes on: %v", err)
		}
		g, _ := chess.ParsePGN(j.PGN)
		if err := e.store.SaveReview(ctx, j.GameID, g, nil, review.Result{Moves: make([]review.Move, len(g.Moves))}, "test", review.Budget{}, nil); err != store.ErrNotFound {
			t.Errorf("a review of a deleted game: %v", err)
		}
	}
	a, _ := e.do("DELETE", fmt.Sprintf("/api/games/%v", ids[0]), "")
	b, _ := e.do("GET", fmt.Sprintf("/api/games/%v", ids[0]), "")
	_, list = e.do("GET", "/api/games/others", "")
	if a != 404 || b != 404 || len(list["games"].([]any)) != 1 {
		t.Errorf("after the delete: %d %d %v", a, b, list)
	}
	if after := look(); !reflect.DeepEqual(before, after) {
		t.Errorf("the delete changed his pages")
	}
}
