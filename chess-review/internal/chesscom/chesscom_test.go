package chesscom

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/store"
)

func TestGamesWhenTheListIsBehind(t *testing.T) {
	type answers map[string]string // a month, and the ids of its games or a status
	for _, x := range []struct {
		name, now, cursor, list string
		months                  answers
		asked, got, next        string
	}{
		{"a list that ends in February", "2027-01-02T06:00:00Z", "2026/02", "2026/01 2026/02", answers{"2026/02": "a", "2027/01": "new"},
			"2026/02 2026/12 2027/01", "a new", "2026/02"},
		{"it has caught up, also with a month between", "2027-01-03T06:00:00Z", "2026/02", "2026/01 2026/02 2026/08 2027/01", answers{"2026/02": "a", "2026/08": "b", "2027/01": "new"},
			"2026/02 2026/08 2026/12 2027/01", "a b new", "2027/01"},
		{"the last evening of a year", "2026-12-31T23:59:00Z", "2026/12", "2026/12", answers{"2026/12": "a"}, "2026/11 2026/12", "a", "2026/12"},
		// In India it is February, and in UTC still January.
		{"midnight in India", "2027-02-01T01:00:00+05:30", "2027/01", "2027/01", answers{"2027/01": "late"}, "2026/12 2027/01", "late", "2027/01"},
		{"a late game of the month before", "2027-02-01T09:00:00Z", "2027/02", "2027/01 2027/02", answers{"2027/01": "late", "2027/02": "b"}, "2027/01 2027/02", "late b", "2027/02"},
		{"months that it does not know", "2027-01-31T06:00:00Z", "", "2026/02", answers{"2026/02": "a", "2026/12": "404", "2027/01": "404"}, "2026/02 2026/12 2027/01", "a", "2026/02"},
		{"nothing at all", "2027-03-31T06:00:00Z", "", "", answers{}, "2027/02 2027/03", "", ""},
		{"a month that the list has and the site does not", "2027-01-02T06:00:00Z", "", "2026/02", answers{"2026/02": "404"}, "2026/02", "", "error"},
		{"it refuses", "2027-01-02T06:00:00Z", "", "2026/02", answers{"2026/02": "a", "2026/12": "403"}, "2026/02 2026/12", "a", "error"},
	} {
		t.Run(x.name, func(t *testing.T) {
			var asked, got []string
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p := strings.TrimPrefix(r.URL.Path, "/pub/player/me/games/")
				if p == "archives" {
					var list []string
					for _, m := range strings.Fields(x.list) {
						list = append(list, fmt.Sprintf("%q", "https://api.chess.com/pub/player/me/games/"+m))
					}
					fmt.Fprintf(w, `{"archives":[%s]}`, strings.Join(list, ","))
					return
				}
				asked = append(asked, p)
				var code int
				if _, err := fmt.Sscanf(x.months[p], "%d", &code); err == nil {
					w.WriteHeader(code)
					return
				}
				var games []string
				for _, id := range strings.Fields(x.months[p]) {
					games = append(games, fmt.Sprintf(`{"uuid":%q,"rules":"chess","pgn":"1. e4 *"}`, id))
				}
				fmt.Fprintf(w, `{"games":[%s]}`, strings.Join(games, ","))
			}))
			defer s.Close()
			now, err := time.Parse(time.RFC3339, x.now)
			if err != nil {
				t.Fatal(err)
			}
			c := &Client{BaseURL: s.URL, HTTP: s.Client(), Now: func() time.Time { return now }}
			next, err := c.Games(context.Background(), "Me", x.cursor, func(g store.NewGameInput) error { got = append(got, g.SourceID); return nil })
			if err != nil {
				next = "error"
			}
			if want := strings.Fields(x.asked); !reflect.DeepEqual(asked, want) || strings.Join(got, " ") != x.got || next != x.next {
				t.Errorf("asked %v, got %v, next %q, %v; want %v, %q, %q", asked, got, next, err, want, x.got, x.next)
			}
		})
	}
}
