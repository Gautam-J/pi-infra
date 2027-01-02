package worker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/chesscom"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

// The ratings come with the import, and never stand in its way.
func TestRatingsComeWithTheImport(t *testing.T) {
	stats := `{"chess_rapid":{"last":{"rating":533,"date":1798882120,"rd":120},"best":{"rating":595},"record":{"win":77,"loss":42,"draw":12}},"tactics":{"highest":{"rating":1601}},"puzzle_rush":{}}`
	perfs := `{"id":"me","perfs":{"blitz":{"games":0,"rating":1500,"prov":true},"rapid":{"games":6,"rating":1199,"prov":true},"correspondence":{"games":0,"rating":1500,"prov":true},"puzzle":{"games":152,"rating":1443}}}`
	down := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/api/user/"+me || strings.HasSuffix(p, "/stats"):
			if down {
				w.WriteHeader(http.StatusBadGateway)
			} else if p == "/api/user/"+me {
				fmt.Fprint(w, perfs)
			} else {
				fmt.Fprint(w, stats)
			}
		case strings.HasSuffix(p, "/archives"):
			fmt.Fprint(w, `{"archives":[]}`)
		case strings.HasPrefix(p, "/pub/"):
			fmt.Fprint(w, `{"games":[]}`)
		}
	}))
	t.Cleanup(s.Close)
	db := store.New(testdb.New(t), map[string]string{"lichess": me, "chesscom": me})
	w := &Worker{Store: db, Every: time.Hour, Accounts: []Account{{"lichess", me, &lichess.Client{BaseURL: s.URL, HTTP: s.Client()}}, {"chesscom", me, &chesscom.Client{BaseURL: s.URL, HTTP: s.Client()}}}}
	w.Init()
	for _, off := range []bool{false, true} {
		down = off
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); w.syncLoop(ctx) }()
		time.Sleep(400 * time.Millisecond)
		stop()
		<-done
		got := ""
		r, err := db.Ratings(context.Background())
		for _, x := range r {
			got += fmt.Sprintf("%s %s %d %d %v;", x.Source, x.Speed, x.Value, x.Games, x.Provisional)
		}
		if err != nil || !strings.Contains(got, "lichess rapid 1199 6 true;") || !strings.Contains(got, "chesscom rapid 533 131 false;") || len(r) != 2 {
			t.Errorf("site down %v: %s %v", off, got, err)
		}
		st, err := db.Status(context.Background())
		if err != nil || len(st.Sync) != 2 || st.Sync[0].LastError != nil || st.Sync[1].LastError != nil {
			t.Errorf("site down %v: the import has an error: %+v %v", off, st.Sync, err)
		}
	}
}
