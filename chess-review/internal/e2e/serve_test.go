//go:build e2e

// Package e2e serves the app with a stand-in for Cloudflare Access, for the
// browser tests and for looking at it on a development machine.
package e2e

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Gautam-J/chess-review/internal/access"
	"github.com/Gautam-J/chess-review/internal/chesscom"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/repertoire"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testaccess"
	"github.com/Gautam-J/chess-review/internal/web"
	"github.com/Gautam-J/chess-review/internal/worker"
	webui "github.com/Gautam-J/chess-review/web"
)

func TestServe(t *testing.T) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, os.Getenv("CHESS_E2E_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users := map[string]string{"lichess": os.Getenv("CHESS_LICHESS_USER"), "chesscom": os.Getenv("CHESS_CHESSCOM_USER")}
	db := store.New(pool, users)
	num := func(name string, def int) int {
		if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
			return n
		}
		return def
	}
	li := lichess.New()
	zone, _ := time.LoadLocation("Asia/Kolkata")
	lines := &repertoire.Service{Store: db, Lichess: li, User: users["lichess"], Now: time.Now, Zone: zone}
	w := &worker.Worker{Store: db, Studies: lines, Engine: engine.Config{Path: "/usr/games/stockfish", Threads: 1, HashMB: 32},
		Budget: review.Budget{Nodes: num("CHESS_NODES", 20000), DeepNodes: num("CHESS_DEEP_NODES", 80000)}, Every: time.Hour}
	if u := users["lichess"]; u != "" {
		w.Accounts = append(w.Accounts, worker.Account{Source: "lichess", User: u, Client: li})
	}
	if u := users["chesscom"]; u != "" {
		w.Accounts = append(w.Accounts, worker.Account{Source: "chesscom", User: u, Client: chesscom.New()})
	}
	w.Init()
	go w.Run(ctx)
	a := testaccess.New(t)
	router := web.NewRouter(web.Deps{Check: access.NewCheck(a.Issuer, a.Audience), Static: webui.Dist(), Store: db, Worker: w,
		Coach: &coach.Coach{Store: db, Lichess: li, Now: time.Now, Zone: zone}, Lines: lines})
	// The token goes in here, as Access does it for a signed-in browser.
	s := &http.Server{Addr: "127.0.0.1:8701", Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		r.Header.Set(testaccess.Header, a.Token())
		router.ServeHTTP(rw, r)
	})}
	go func() { <-ctx.Done(); s.Close() }()
	t.Logf("http://%s", s.Addr)
	s.ListenAndServe()
}
