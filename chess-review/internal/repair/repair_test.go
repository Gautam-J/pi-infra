package repair

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

// memory keeps the newest lines of each position in each game. As the engine
// of the repair, it answers with the ones that were asked for.
type memory struct {
	*engine.Engine
	lines []map[string][]engine.Line
	game  int
	asked int
}

// The games come in the same order again: by their id.
func (m *memory) NewGame(context.Context) error { m.game++; return nil }

func (m *memory) Analyse(ctx context.Context, fen string, nodes, multi int) ([]engine.Line, error) {
	l, err := m.Engine.Analyse(ctx, fen, nodes, multi)
	m.lines[m.game][fen] = l
	return l, err
}

func (m *memory) AnalyseMoves(_ context.Context, fen string, moves []string, _, multi int) (out []engine.Line, _ error) {
	m.asked++
	for _, l := range m.lines[m.game][fen] {
		if slices.Contains(moves, l.PV[0]) && len(out) < multi {
			out = append(out, l)
		}
	}
	return out, nil
}

// A review is stored as the engine gave it, and again with moves repeated as
// the old version did. After the repair, the second is the first again.
func TestChoices(t *testing.T) {
	path, err := exec.LookPath("stockfish")
	if err != nil {
		if path, err = exec.LookPath("/usr/games/stockfish"); err != nil {
			t.Skip("Stockfish is not installed")
		}
	}
	raw, err := os.Open("../../testdata/lichess-games.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	pool := testdb.New(t)
	db := store.New(pool, map[string]string{"lichess": "gautamj02"})
	ctx := context.Background()
	e, err := engine.Start(ctx, engine.Config{Path: path, Threads: 1, HashMB: 16})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	mem := &memory{Engine: e, game: -1}
	b := review.Budget{Nodes: 5000, DeepNodes: 20000}
	none := func(context.Context) error { return nil }
	dump := func() string {
		var out string
		if err := pool.QueryRow(ctx, `select concat(
			(select string_agg(to_jsonb(m)::text, E'\n' order by game_id, ply) from chess.moves m),
			(select string_agg(to_jsonb(m)::text, E'\n' order by game_id, ply) from chess.mistakes m),
			(select string_agg(counts::text || white_accuracy || black_accuracy, E'\n' order by game_id) from chess.reviews),
			(select string_agg(to_jsonb(a)::text, E'\n' order by id) from chess.attempts a))`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	type saved struct {
		id int64
		g  *chess.Game
		in review.Input
	}
	var games []saved
	save := func(s saved, in review.Input) {
		res := review.Run(in)
		me := chess.White
		if s.g.Tags["Black"] == "gautamj02" {
			me = chess.Black
		}
		if err := db.SaveReview(ctx, s.id, s.g, nil, res, "test", b, coach.Mistakes(s.g, res, me)); err != nil {
			t.Fatal(err)
		}
	}
	lines := bufio.NewScanner(raw)
	lines.Buffer(nil, 1<<22)
	for lines.Scan() {
		var j struct{ ID, Pgn string }
		if err := json.Unmarshal(lines.Bytes(), &j); err != nil {
			t.Fatal(err)
		}
		g, err := chess.ParsePGN(j.Pgn)
		if err != nil {
			t.Fatal(err)
		}
		id, _, err := db.AddGame(ctx, store.NewGameInput{Source: "lichess", SourceID: j.ID, PGN: j.Pgn, White: g.Tags["White"], Black: g.Tags["Black"], PlayedAt: time.Now()}, store.Backlog)
		if err != nil {
			t.Fatal(err)
		}
		mem.NewGame(ctx)
		mem.lines = append(mem.lines, map[string][]engine.Line{})
		if _, err := review.Analyse(ctx, mem, g, b, none, func(int) {}); err != nil {
			t.Fatal(err)
		}
		s := saved{id: id, g: g, in: review.Input{Game: g, Positions: make([][]review.Candidate, len(g.Moves)+1)}}
		for i := range s.in.Positions {
			p := before(g, i)
			for _, l := range mem.lines[mem.game][p.FEN()] {
				if c, ok := review.FromLine(p, l); ok {
					s.in.Positions[i] = append(s.in.Positions[i], c)
				}
			}
		}
		games = append(games, s)
		save(s, s.in)
	}
	var id int64
	var ply int
	if err := pool.QueryRow(ctx, `select game_id, ply from chess.mistakes where drill order by 1, 2 limit 1`).Scan(&id, &ply); err != nil {
		t.Fatal(err)
	}
	if err := db.Attempt(ctx, "", "", id, ply, true, 4000, time.Now()); err != nil {
		t.Fatal(err)
	}
	want := dump()

	broken := 0
	for _, s := range games {
		in := s.in
		in.Positions = slices.Clone(s.in.Positions)
		for i, c := range in.Positions[:len(in.Positions)-1] {
			if len(c) < 3 || i%4 == 3 {
				continue
			}
			broken++
			in.Positions[i] = [][]review.Candidate{{c[0], c[0], c[1]}, {c[0], c[1], c[1]}, {c[0], c[2], c[0]}}[i%4]
		}
		save(s, in)
	}
	if dump() == want {
		t.Fatal("the repeats change nothing")
	}
	mem.game = -1
	r, err := Choices(ctx, db, mem, b, none, func(int, int, Report) {})
	if err != nil {
		t.Fatal(err)
	}
	if r.Moves != broken || r.Games != len(games) || r.Kept != 0 || r.Skipped != 0 || len(r.Labels) == 0 || r.DrillsOn == 0 {
		t.Errorf("%d moves were wrong; got %+v", broken, r)
	}
	if got := dump(); got != want {
		g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
		for i := range min(len(g), len(w)) {
			if g[i] != w[i] {
				t.Fatalf("line %d of the dump:\ngot  %s\nwant %s", i, g[i], w[i])
			}
		}
		t.Fatal("the repair left something else")
	}
	// A second run finds nothing, and a game with a new review is left alone.
	mem.asked = 0
	if r, err := Choices(ctx, db, mem, b, none, func(int, int, Report) {}); err != nil || r.Moves != 0 || mem.asked != 0 {
		t.Errorf("the second run: %+v, %v", r, err)
	}
	fix := store.ChoicesFix{Ply: 1, Old: json.RawMessage(`[]`), Label: "best"}
	if ok, err := db.FixChoices(ctx, id, []store.ChoicesFix{fix}, false); ok || err != nil {
		t.Errorf("a fix for an older list: %v, %v", ok, err)
	}
	if _, err := pool.Exec(ctx, `update chess.reviews set status = 'queued'`); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.FixChoices(ctx, id, nil, false); ok || err != nil {
		t.Errorf("a fix in the queue: %v, %v", ok, err)
	}
	if dump() != want {
		t.Error("a fix that was refused changed something")
	}
}
