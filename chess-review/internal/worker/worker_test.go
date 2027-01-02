package worker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/chesscom"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

const me = "gautamj02"

// sites answers as Lichess and Chess.com did on 29 Dec 2026, with the real
// answers for his account in testdata. months counts the archive requests.
func sites(t *testing.T) (li *lichess.Client, cc *chesscom.Client, months *atomic.Int32, since *atomic.Value) {
	t.Helper()
	months, since = new(atomic.Int32), new(atomic.Value)
	file := func(w http.ResponseWriter, name string) {
		raw, err := os.ReadFile(filepath.Join("../../testdata", name))
		if err != nil {
			w.Write([]byte(`{"games":[]}`))
			return
		}
		w.Write(raw)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.UserAgent(), "chess-game-review/") {
			http.NotFound(w, r)
			return
		}
		p := r.URL.Path
		switch {
		case p == "/api/games/user/"+me:
			since.Store(r.URL.Query().Get("since"))
			file(w, "lichess-games.ndjson")
		case p == "/pub/player/"+me+"/games/archives":
			file(w, "chesscom/archives.json")
		case strings.HasPrefix(p, "/pub/player/"+me+"/games/"):
			months.Add(1)
			file(w, "chesscom/"+strings.ReplaceAll(strings.TrimPrefix(p, "/pub/player/"+me+"/games/"), "/", "-")+".json")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return &lichess.Client{BaseURL: s.URL, HTTP: s.Client()}, &chesscom.Client{BaseURL: s.URL, HTTP: s.Client(), Now: func() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) }}, months, since
}

func TestImport(t *testing.T) {
	li, cc, months, since := sites(t)
	db := store.New(testdb.New(t), map[string]string{"lichess": me, "chesscom": me})
	ctx := context.Background()
	w := &Worker{Store: db}
	w.Init()
	accounts := []Account{{"lichess", me, li}, {"chesscom", me, cc}}
	for _, a := range accounts {
		if err := w.importFrom(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	st, err := db.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Sync[0].Games != 8 || st.Sync[1].Games < 10 || st.Queued != st.Total {
		t.Fatalf("got %+v", st)
	}
	if months.Load() != 14 {
		t.Errorf("asked for %d months, want the 12 of the list and the last two", months.Load())
	}
	games, total, err := db.Games(ctx, store.Filter{Limit: 100})
	if err != nil || total != st.Total {
		t.Fatalf("%d games, %v", total, err)
	}
	for _, g := range games {
		if g.MyColor == nil {
			t.Errorf("game %d has no color of his: %s - %s", g.ID, g.White, g.Black)
		}
		if g.PlayedAt.Year() < 2023 || g.PlayedAt.Year() > 2026 {
			t.Errorf("game %d was played at %v", g.ID, g.PlayedAt)
		}
	}
	wins, n, err := db.Games(ctx, store.Filter{Source: "lichess", Outcome: "win", Limit: 100})
	if err != nil || n != 5 || len(wins) != 5 {
		t.Errorf("%d wins on Lichess, %v; want 5", n, err)
	}

	// A second import adds nothing and asks for the newest month of the list and the last two.
	months.Store(0)
	for _, a := range accounts {
		if err := w.importFrom(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	again, _ := db.Status(ctx)
	if again.Total != st.Total || months.Load() != 3 || since.Load() == "" {
		t.Errorf("second import: %d games, %d months, since %q", again.Total, months.Load(), since.Load())
	}

	// A pasted copy of a game that is here finds it.
	full, err := db.Game(ctx, wins[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	id, added, err := db.AddGame(ctx, store.NewGameInput{Source: "pgn", PGN: full.PGN, White: full.White, Black: full.Black, PlayedAt: time.Now()}, store.Asked)
	if err != nil || added || id != full.ID {
		t.Errorf("a pasted copy: id %d, added %v, %v; want id %d", id, added, err, full.ID)
	}
}

func TestImportErrorIsKept(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer s.Close()
	db := store.New(testdb.New(t), map[string]string{"lichess": me})
	w := &Worker{Store: db}
	w.Init()
	if err := w.importFrom(context.Background(), Account{"lichess", me, &lichess.Client{BaseURL: s.URL, HTTP: s.Client()}}); err == nil {
		t.Fatal("no error")
	}
	st, _ := db.SyncState(context.Background(), "lichess")
	if st.LastError == nil || st.LastOKAt != nil || st.Cursor != "" {
		t.Errorf("got %+v", st)
	}
}

func stockfish(t *testing.T) string {
	for _, p := range []string{"stockfish", "/usr/games/stockfish"} {
		if path, err := exec.LookPath(p); err == nil {
			return path
		}
	}
	t.Skip("Stockfish is not installed")
	return ""
}

// The whole way: import, review with Stockfish, mistakes and practice.
func TestReview(t *testing.T) {
	path := stockfish(t)
	li, _, _, _ := sites(t)
	pool := testdb.New(t)
	db := store.New(pool, map[string]string{"lichess": me})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &Worker{Store: db, Accounts: []Account{{"lichess", me, li}}, Engine: engine.Config{Path: path, Threads: 1, HashMB: 16},
		Budget: review.Budget{Nodes: 5000, DeepNodes: 20000}, Every: time.Hour}
	w.Init()
	stopped := make(chan struct{})
	go func() { defer close(stopped); w.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		st, err := db.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st.Total == 8 && st.Done == 8 {
			break
		}
		if st.Failed > 0 || time.Now().After(deadline) {
			t.Fatalf("got %+v", st)
		}
		time.Sleep(200 * time.Millisecond)
	}
	games, _, _ := db.Games(ctx, store.Filter{Limit: 10})
	for _, s := range games {
		g, err := db.Game(ctx, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range g.Plies {
			if p.Label == "" || p.Win == nil || p.Comment == "" {
				t.Fatalf("game %d ply %d has no review: %+v", s.ID, p.Ply, p)
			}
		}
		if g.WhiteAccuracy == nil || g.BlackAccuracy == nil || len(g.Plies) != g.PlyCount {
			t.Errorf("game %d: %+v", s.ID, g.Summary)
		}
	}
	read, err := db.InsightGames(ctx)
	if err != nil || len(read) != 8 {
		t.Fatalf("%d games for the insights, %v", len(read), err)
	}
	for i, g := range read {
		if !g.Reviewed || g.Accuracy == nil || len(g.Moves) != g.Plies || len(g.Phases) == 0 || g.BaseMS == 0 || (i > 0 && g.PlayedAt.Before(read[i-1].PlayedAt)) {
			t.Errorf("insight game %d: %+v", g.ID, g)
		}
		// The chance is his own, whatever his color: a won game ends high.
		if end := g.Moves[len(g.Moves)-1].Win; g.EndedBy == "mate" && (end > 50) != (g.Outcome == "win") {
			t.Errorf("game %d: %s by mate with a chance of %.0f", g.ID, g.Outcome, end)
		}
	}
	before, _ := db.InsightsVersion(ctx)
	weak, err := db.Weaknesses(ctx, 60)
	if err != nil || len(weak) == 0 || len(weak[0].Examples) == 0 {
		t.Fatalf("weaknesses: %v, %v", weak, err)
	}
	now := time.Now()
	drills, err := db.Drills(ctx, "", now, 100)
	if err != nil || len(drills) < 5 {
		t.Fatalf("%d drills, %v", len(drills), err)
	}
	d := drills[0]
	due, err := db.Practice(ctx, now)
	if err != nil || due.Due != len(drills) {
		t.Errorf("%d due, %d drills, %v", due.Due, len(drills), err)
	}
	if err := db.Attempt(ctx, "", "", d.GameID, d.Ply, true, 4000, now); err != nil {
		t.Fatal(err)
	}
	if left, _ := db.Drills(ctx, "", now, 100); len(left) != len(drills)-1 {
		t.Errorf("%d drills are left, want %d", len(left), len(drills)-1)
	}
	back, _ := db.Drills(ctx, "", now.AddDate(0, 0, 1), 100)
	if len(back) != len(drills) || back[0].Stage != 1 || back[0].GameID != d.GameID {
		t.Errorf("the solved one is not first the next day: %+v", back[0])
	}
	// A new review keeps the progress of the practice.
	if err := db.Queue(ctx, d.GameID, store.Asked); err != nil {
		t.Fatal(err)
	}
	w.Wake()
	for {
		st, _ := db.Status(ctx)
		if st.Done == 8 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second review did not end")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if after, _ := db.InsightsVersion(ctx); after == before {
		t.Error("the insights do not see the new review")
	}
	if back, _ := db.Drills(ctx, "", now.AddDate(0, 0, 1), 100); len(back) == 0 || back[0].Stage != 1 {
		t.Error("the practice was lost with the new review")
	}
	cancel()
	<-stopped
}

func TestPreemptAndStop(t *testing.T) {
	path := stockfish(t)
	li, _, _, _ := sites(t)
	db := store.New(testdb.New(t), map[string]string{"lichess": me})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &Worker{Store: db, Accounts: []Account{{"lichess", me, li}}, Engine: engine.Config{Path: path, Threads: 1, HashMB: 16},
		Budget: review.Budget{Nodes: 300000}, Every: time.Hour}
	w.Init()
	stopped := make(chan struct{})
	go func() { defer close(stopped); w.Run(ctx) }()
	running := func(want func(int64) bool) int64 {
		for range 300 {
			if st, _ := db.Status(ctx); st.Running != nil && want(*st.Running) {
				return *st.Running
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the review does not run")
		return 0
	}
	first := running(func(int64) bool { return true })
	games, _, _ := db.Games(ctx, store.Filter{Limit: 10})
	asked := games[len(games)-1].ID
	if asked == first {
		t.Fatal("the oldest game went first")
	}
	if err := db.Queue(ctx, asked, store.Asked); err != nil {
		t.Fatal(err)
	}
	running(func(id int64) bool { return id == asked })
	cancel()
	<-stopped
	st, err := db.Status(context.Background())
	if err != nil || st.Running != nil || st.Queued+st.Done != 8 || st.Failed != 0 {
		t.Errorf("after the stop: %+v, %v", st, err)
	}
}

func TestLimits(t *testing.T) {
	dir := t.TempDir()
	temp, mem := filepath.Join(dir, "temp"), filepath.Join(dir, "mem")
	os.WriteFile(temp, []byte("50000\n"), 0o600)
	os.WriteFile(mem, []byte("MemTotal: 4000000 kB\nMemAvailable:  2000000 kB\n"), 0o600)
	l := Limits{MaxTemp: 68, ResumeTemp: 62, MinFreeMB: 400, TempFile: temp, MemFile: mem}
	try := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		return l.Wait(ctx)
	}
	if err := try(); err != nil {
		t.Error("it waits although all is well")
	}
	os.WriteFile(temp, []byte("71000\n"), 0o600)
	if try() == nil {
		t.Error("it goes on at 71 degrees")
	}
	os.WriteFile(temp, []byte("50000\n"), 0o600)
	os.WriteFile(mem, []byte("MemAvailable: 200000 kB\n"), 0o600)
	if try() == nil {
		t.Error("it goes on with 195 MB")
	}
	l.TempFile, l.MemFile = "/none", "/none"
	if err := try(); err != nil {
		t.Error("it waits where nothing can be read")
	}
}

func TestNoEngineKeepsTheQueue(t *testing.T) {
	li, _, _, _ := sites(t)
	db := store.New(testdb.New(t), map[string]string{"lichess": me})
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	w := &Worker{Store: db, Accounts: []Account{{"lichess", me, li}}, Engine: engine.Config{Path: "/no/engine"}, Every: time.Hour, EngineRetry: 10 * time.Millisecond}
	w.Init()
	w.Run(ctx)
	if st, err := db.Status(context.Background()); err != nil || st.Queued != 8 || st.Failed != 0 {
		t.Errorf("got %+v, %v", st, err)
	}
}
