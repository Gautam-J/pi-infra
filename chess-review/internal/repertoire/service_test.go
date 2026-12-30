package repertoire

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

// site is a Lichess that the test can change.
type site struct {
	list  atomic.Value // the ndjson
	pgns  map[string]string
	gets  atomic.Int32
	evals atomic.Int32
	down  atomic.Bool
}

func newService(t *testing.T) (*Service, *site) {
	t.Helper()
	x := &site{pgns: map[string]string{}}
	for _, id := range []string{"x21uSXb8", "ZNuMMYGT", "ckSwcMJP"} {
		x.pgns[id] = study(t, id, "").PGN
	}
	raw, err := os.ReadFile("../../testdata/studies/list.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	x.list.Store(string(raw))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/study/by/me", func(w http.ResponseWriter, r *http.Request) {
		if x.down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, x.list.Load())
	})
	mux.HandleFunc("GET /api/study/{file}", func(w http.ResponseWriter, r *http.Request) {
		x.gets.Add(1)
		if r.URL.Query().Get("orientation") != "true" {
			t.Error("the side of the board is not asked for")
		}
		fmt.Fprint(w, x.pgns[strings.TrimSuffix(r.PathValue("file"), ".pgn")])
	})
	mux.HandleFunc("GET /api/cloud-eval", func(w http.ResponseWriter, r *http.Request) {
		x.evals.Add(1)
		if !strings.HasPrefix(r.URL.Query().Get("fen"), "rnbqkbnr/pp1ppppp/8/2p5/4P3") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, `{"depth":60,"pvs":[{"moves":"g1f3 d7d6 f1b5 b8d7 e1h1","cp":32},{"moves":"b1c3","cp":27},{"moves":"h2h4","cp":-20}]}`)
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	return &Service{Store: store.New(testdb.New(t), map[string]string{"lichess": "me"}), Lichess: &lichess.Client{BaseURL: s.URL, HTTP: s.Client()},
		User: "me", Now: func() time.Time { return now }, Zone: time.UTC, Pause: time.Millisecond}, x
}

func TestImport(t *testing.T) {
	s, x := newService(t)
	ctx := context.Background()
	if err := s.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	o, err := s.Overview(ctx)
	if err != nil || len(o.Studies) != 3 || o.Sync.LastOKAt == nil || o.Sides["white"].Cards != 10 || o.Sides["black"].New != 5 {
		t.Fatalf("got %+v, %v", o, err)
	}
	// The engine's words are there for the Sicilian; the third move is too weak to name.
	g := find(o.Sides["white"].Gaps, "e4 c5")
	if g == nil || len(g.Ideas) != 2 || g.Ideas[0].SAN != "Nf3" || strings.Join(g.Ideas[0].Line, " ") != "Nf3 d6 Bb5+ Nd7 O-O" {
		t.Errorf("the ideas: %+v", g)
	}
	gets, evals := x.gets.Load(), x.evals.Load()
	if gets != 3 || evals == 0 {
		t.Errorf("%d studies, %d positions", gets, evals)
	}
	// The next run asks for the list, and for the gaps that are left over.
	for range 3 {
		if err := s.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	all := x.evals.Load()
	if s.Sync(ctx); x.gets.Load() != gets || x.evals.Load() != all {
		t.Errorf("nothing changed, but %d studies and %d positions more", x.gets.Load()-gets, x.evals.Load()-all)
	}

	// A new line comes, another study goes private, and one stays.
	x.pgns["ZNuMMYGT"] = strings.Replace(x.pgns["ZNuMMYGT"], "1. e4 e5 *", "1. e4 e5 2. Nf3 Nc6 *", 1)
	lines := strings.Split(strings.TrimSpace(x.list.Load().(string)), "\n")
	x.list.Store(strings.Replace(lines[0], `"updatedAt":1798635490443`, `"updatedAt":1798999999999`, 1) + "\n" + lines[2])
	if err := s.Choose(ctx, "ckSwcMJP", "white"); err != nil {
		t.Fatal(err)
	}
	if err := s.Fetch(ctx, false); err != nil {
		t.Fatal(err)
	}
	if o, _ = s.Overview(ctx); len(o.Studies) != 2 || o.Sides["black"].Cards != 2 || x.gets.Load() != gets+1 {
		t.Errorf("after the change: %+v", o.Sides["black"])
	}

	// Lichess is away: the lines stay.
	x.down.Store(true)
	if s.Fetch(ctx, true) == nil {
		t.Error("no error")
	}
	if o, _ = s.Overview(ctx); len(o.Studies) != 2 || o.Sync.LastError == nil || o.Sync.LastOKAt == nil {
		t.Errorf("after a failure: %+v", o)
	}
	// The private one comes back with his choice.
	x.down.Store(false)
	x.list.Store(strings.Join(lines, "\n"))
	if err := s.Fetch(ctx, true); err != nil {
		t.Fatal(err)
	}
	o, _ = s.Overview(ctx)
	if len(o.Studies) != 3 || o.Sync.LastError != nil || o.Studies[1].Choice != "white" && o.Studies[2].Choice != "white" {
		t.Errorf("the study is back: %+v", o.Studies)
	}
}

func TestDrill(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	if err := s.Fetch(ctx, true); err != nil {
		t.Fatal(err)
	}
	day := func(n int) {
		now := time.Date(2026, 12, 30+n, 12, 0, 0, 0, time.UTC)
		s.Now = func() time.Time { return now }
	}
	due := func() (n, fresh int) {
		o, err := s.Overview(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return o.Sides["white"].Due, o.Sides["white"].New
	}
	asked := func(d []Drill) (out []string) {
		for _, x := range d {
			for _, m := range x.Moves {
				if m.Ask {
					out = append(out, m.SAN)
				}
				if m.Ask && (!m.Mine || m.Position == "") {
					t.Errorf("asks %+v", m)
				}
			}
		}
		return out
	}
	d, err := s.Drills(ctx, "white")
	if err != nil || len(d) != 3 {
		t.Fatalf("%d lines, %v", len(d), err)
	}
	// Each position is asked once: the second line starts where it is new.
	if got := strings.Join(asked(d), " "); got != "e4 Nf3 Bc4 c3 d4 e5 Bb5 dxc5 Ng5 Kxf2" && got != "e4 Nf3 Bc4 c3 d4 e5 Bb5 dxc5 Kxf2 Ng5" {
		t.Errorf("asks for %s", got)
	}
	if both, _ := s.Drills(ctx, ""); len(asked(both)) != 15 {
		t.Errorf("%d moves in all", len(asked(both)))
	}
	// He knows everything but 4. c3.
	for _, x := range d {
		for _, m := range x.Moves {
			if m.Ask {
				if err := s.Try(ctx, "white", m.Position, m.SAN != "c3"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if n, fresh := due(); n != 0 || fresh != 0 {
		t.Errorf("right after it %d are due, %d new", n, fresh)
	}
	if more, _ := s.Drills(ctx, "white"); len(asked(more)) != 10 {
		t.Errorf("more practice on the same day asks for %v", asked(more))
	}
	day(1)
	if n, _ := due(); n != 1 {
		t.Errorf("the next day %d are due", n)
	}
	d, _ = s.Drills(ctx, "white")
	if len(d) != 1 || asked(d)[0] != "c3" || d[0].Moves[0].Ask {
		t.Errorf("the next day: %v", asked(d))
	}
	// Knowing moves that are not due does not push them away.
	for _, m := range d[0].Moves {
		if m.Ask {
			s.Try(ctx, "white", m.Position, true)
		}
	}
	day(3)
	if n, _ := due(); n != 9 {
		t.Errorf("after three days %d are due", n)
	}
	day(4)
	if n, _ := due(); n != 10 {
		t.Errorf("after four days %d are due", n)
	}
	if err := s.Try(ctx, "white", "nowhere", true); err == nil {
		t.Error("a try at a position that is not in the lines")
	}

	// A new move in the study makes the position new.
	if err := s.Store.SaveStudy(ctx, store.Study{ID: "x21uSXb8", Name: "White Repertoire 1.e4", CreatedAt: s.Now(), UpdatedAt: s.Now(), PGN: "1. d4 d5 2. c4 *"}); err != nil {
		t.Fatal(err)
	}
	s.forget()
	if n, fresh := due(); n != 0 || fresh != 2 {
		t.Errorf("after the change %d due, %d new", n, fresh)
	}
}
