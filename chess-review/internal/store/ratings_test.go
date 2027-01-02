package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/insights"
	"github.com/Gautam-J/chess-review/internal/store"
)

func TestRatings(t *testing.T) {
	ctx := context.Background()
	b := newBench(t)
	if r, err := b.db.Ratings(ctx); err != nil || r == nil || len(r) != 0 {
		t.Errorf("%v, %v", r, err)
	}
	last := time.Date(2027, 1, 2, 9, 28, 40, 0, time.UTC)
	for _, v := range []int{520, 533} {
		if err := b.db.SaveRatings(ctx, "chesscom", []insights.Rating{{Speed: "rapid", Value: v, Games: 131, Last: &last}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.db.SyncDone(ctx, "chesscom", "2027/01", 2, nil); err != nil {
		t.Fatal(err)
	}
	r, err := b.db.Ratings(ctx)
	if err != nil || len(r) != 1 || r[0].Value != 533 || r[0].Source != "chesscom" || !r[0].Last.Equal(last) || time.Since(r[0].AsOf) > time.Minute {
		t.Errorf("%+v, %v", r, err)
	}
	// Lichess: the rating before the game and the change.
	yes, before, other := true, 1132, 1150
	b.add(store.NewGameInput{Source: "lichess", SourceID: "a", PGN: "[White \"Viola\"]\n[Black \"Me\"]\n[Result \"0-1\"]\n[WhiteRatingDiff \"-7\"]\n[BlackRatingDiff \"+67\"]\n\n1. e4 e5 0-1",
		Speed: "rapid", Rated: &yes, PlayedAt: last, White: "Viola", Black: "Me", WhiteRating: &other, BlackRating: &before})
	g, err := store.New(b.pool, map[string]string{"lichess": "me"}).InsightGames(ctx)
	if err != nil || len(g) != 0 {
		t.Errorf("a game of nobody: %v, %v", g, err)
	}
	if err := b.exec(`update chess.games set my_color = 'black'`); err != nil {
		t.Fatal(err)
	}
	if g, err = b.db.InsightGames(ctx); err != nil || len(g) != 1 || g[0].After == nil || *g[0].After != 1199 || *g[0].MyRating != 1132 || !g[0].Rated || g[0].Speed != "rapid" {
		t.Errorf("%+v, %v", g, err)
	}
}
