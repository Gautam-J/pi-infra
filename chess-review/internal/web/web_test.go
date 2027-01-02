package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Gautam-J/chess-review/internal/access"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/repertoire"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testaccess"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

type fakeWorker struct {
	synced, woken int
	looking       store.Looking
}

func (f *fakeWorker) SyncNow()               { f.synced++ }
func (f *fakeWorker) Look()                  { f.synced++ }
func (f *fakeWorker) Looking() store.Looking { return f.looking }
func (f *fakeWorker) Wake()                  { f.woken++ }

type env struct {
	t      *testing.T
	url    string
	access *testaccess.Access
	worker *fakeWorker
	store  *store.Store
	pool   *pgxpool.Pool
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

// addMine stores a game of his, as the import does.
func (e *env) addMine(moves string) int64 {
	e.t.Helper()
	id, _, err := e.store.AddGame(context.Background(), store.NewGameInput{Source: "lichess", SourceID: moves, PGN: moves, White: "gautamj02", Black: "x", PlayedAt: time.Now()}, store.NewGame)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func setup(t *testing.T) *env {
	t.Helper()
	// Lichess gives the real fork puzzles of testdata for each theme.
	puzzles, err := os.ReadFile("../../testdata/puzzles-fork.json")
	if err != nil {
		t.Fatal(err)
	}
	li := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(puzzles) }))
	t.Cleanup(li.Close)
	pool := testdb.New(t)
	e := &env{t: t, pool: pool, access: testaccess.New(t), worker: &fakeWorker{}, store: store.New(pool, map[string]string{"lichess": "gautamj02"})}
	s := httptest.NewServer(NewRouter(Deps{
		Check:  access.NewCheck(e.access.Issuer, e.access.Audience),
		Static: fstest.MapFS{"index.html": {Data: []byte("the app")}, "assets/a.js": {Data: []byte("js")}},
		Store:  e.store, Worker: e.worker,
		Coach: &coach.Coach{Store: e.store, Lichess: &lichess.Client{BaseURL: li.URL, HTTP: li.Client()}, Now: time.Now, Zone: time.UTC},
		Lines: &repertoire.Service{Store: e.store, Lichess: studies(t), User: "gautamj02", Now: time.Now, Zone: time.UTC, Pause: time.Millisecond},
	}))
	t.Cleanup(s.Close)
	e.url = s.URL
	return e
}

func (e *env) do(method, path, body string, header ...string) (int, map[string]any) {
	e.t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), method, e.url+path, strings.NewReader(body))
	req.Header.Set(testaccess.Header, e.access.Token())
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestGuards(t *testing.T) {
	e := setup(t)
	for _, path := range []string{"/", "/api/status", "/assets/a.js"} {
		if code, _ := e.do("GET", path, "", testaccess.Header, ""); code != http.StatusForbidden {
			t.Errorf("%s without a token: %d", path, code)
		}
	}
	if code, _ := e.do("POST", "/api/sync", "{}", "Sec-Fetch-Site", "cross-site"); code != http.StatusForbidden || e.worker.synced != 0 {
		t.Errorf("a post of a different site: %d", code)
	}
	if code, _ := e.do("POST", "/api/sync", "{}", "Sec-Fetch-Site", "same-origin"); code != http.StatusAccepted || e.worker.synced != 1 {
		t.Errorf("a post of the app: %d", code)
	}
	for path, want := range map[string]int{"/coach": 200, "/assets/none.js": 404, "/api/none": 404, "/api/games/7": 404, "/api/games/x": 404, "/api/practice?theme=none": 400, "/api/insights?last=x": 400, "/api/insights?last=-1": 400, "/api/repertoire/drill?side=red": 400} {
		if code, _ := e.do("GET", path, ""); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}
}

func TestPasteAndReview(t *testing.T) {
	e := setup(t)
	send := func(pgn string) (int, map[string]any) {
		body, _ := json.Marshal(map[string]string{"pgn": pgn})
		return e.do("POST", "/api/games", string(body))
	}
	for _, bad := range []string{"", "hello there", "4k3/8/8/8/8/8/4R3/4K3 b - - 0 1", "1. e4 e5 2. Ke3", "[White \"a\"]\n\n1. e4 *\n\n[White \"b\"]\n\n1. e5 *"} {
		if code, out := send(bad); code != http.StatusBadRequest || out["error"] == "" {
			t.Errorf("%q: %d %v", bad, code, out)
		}
	}
	if st, _ := e.store.Status(context.Background()); st.Total != 0 {
		t.Errorf("a broken text stored %d games", st.Total)
	}
	const pgn = "[White \"Someone\"]\n[Black \"GautamJ02\"]\n[Date \"2025.03.04\"]\n[Result \"0-1\"]\n\n1. f3 e5 2. g4 Qh4# 0-1"
	code, out := send(pgn)
	if code != http.StatusCreated || out["added"] != 1.0 || e.worker.woken != 1 {
		t.Fatalf("got %d %v", code, out)
	}
	if code, out = send(pgn); code != http.StatusCreated || out["added"] != 0.0 {
		t.Errorf("the same game again: %d %v", code, out)
	}
	code, g := e.do("GET", "/api/games/1", "")
	if code != 200 || g["myColor"] != "black" || g["endedBy"] != "mate" || g["status"] != "queued" || len(g["plies"].([]any)) != 4 {
		t.Errorf("got %d %v", code, g)
	}
	if code, list := e.do("GET", "/api/games?outcome=win&q=some", ""); code != 200 || list["total"] != 1.0 {
		t.Errorf("the list: %d %v", code, list)
	}
	if code, list := e.do("GET", "/api/games?outcome=loss", ""); code != 200 || list["total"] != 0.0 {
		t.Errorf("the lost ones: %d %v", code, list)
	}
	if g["notes"] != nil {
		t.Errorf("notes before the review: %v", g["notes"])
	}
	// The results count at once, the figures of the moves come with the review.
	code, in := e.do("GET", "/api/insights", "")
	if code != 200 || in["games"] != 1.0 || in["reviewed"] != 0.0 || in["accuracy"] != nil || in["total"].(map[string]any)["wins"] != 1.0 {
		t.Errorf("insights: %d %v", code, in)
	}
	send(strings.NewReplacer("2025.03.04", "2025.03.05", "0-1", "1-0", "2. g4 Qh4#", "2. g4 d5").Replace(pgn))
	if _, in = e.do("GET", "/api/insights?color=black", ""); in["games"] != 2.0 {
		t.Errorf("a new game is not in the insights: %v", in["games"])
	}
	for _, none := range []string{"?color=white", "?source=lichess"} {
		if code, in = e.do("GET", "/api/insights"+none, ""); code != 200 || in["games"] != 0.0 {
			t.Errorf("%s: %d %v", none, code, in["games"])
		}
	}
	if code, _ := e.do("POST", "/api/games/1/review", "{}"); code != http.StatusAccepted {
		t.Errorf("review: %d", code)
	}
	if code, _ := e.do("POST", "/api/games/99/review", "{}"); code != http.StatusNotFound {
		t.Errorf("review of no game: %d", code)
	}
}

func TestPractice(t *testing.T) {
	e := setup(t)
	if code, o := e.do("GET", "/api/coach", ""); code != 200 || len(o["focus"].([]any)) != 0 {
		t.Fatalf("an empty coach: %d %v", code, o)
	}
	code, out := e.do("GET", "/api/practice?theme=fork", "")
	items := out["items"].([]any)
	if code != 200 || len(items) != 10 {
		t.Fatalf("got %d with %d items", code, len(items))
	}
	first := items[0].(map[string]any)
	id := first["puzzle"].(string)
	if first["last"] == "" || len(first["moves"].([]any)) == 0 {
		t.Errorf("got %v", first)
	}
	if code, _ := e.do("POST", "/api/practice/attempts", `{"puzzle":"`+id+`","theme":"endgame","solved":true,"spentMs":1200}`); code != http.StatusCreated {
		t.Fatalf("attempt: %d", code)
	}
	if r, err := e.store.PuzzleResults(context.Background(), "endgame"); len(r) != 1 || err != nil {
		t.Errorf("the try does not count for what the puzzle was shown for: %v, %v", r, err)
	}
	_, out = e.do("GET", "/api/practice?theme=fork", "")
	for _, i := range out["items"].([]any) {
		if i.(map[string]any)["puzzle"] == id {
			t.Error("a solved puzzle came back")
		}
	}
	for body, want := range map[string]int{`{}`: 400, `{"puzzle":"nope","solved":true}`: 404, `{"gameId":1,"ply":2,"solved":true}`: 404, `{`: 400} {
		if code, _ := e.do("POST", "/api/practice/attempts", body); code != want {
			t.Errorf("%s: %d, want %d", body, code, want)
		}
	}
}

// studies is a Lichess with his real studies.
func studies(t *testing.T) *lichess.Client {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/study/by/gautamj02", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../testdata/studies/list.ndjson")
	})
	mux.HandleFunc("GET /api/study/{file}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../testdata/studies/"+r.PathValue("file"))
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return &lichess.Client{BaseURL: s.URL, HTTP: s.Client()}
}

func TestRepertoire(t *testing.T) {
	e := setup(t)
	code, r := e.do("GET", "/api/repertoire", "")
	if code != 200 || len(r["studies"].([]any)) != 0 {
		t.Fatalf("before the import: %d %v", code, r)
	}
	if code, d := e.do("GET", "/api/repertoire/drill", ""); code != 200 || len(d["lines"].([]any)) != 0 {
		t.Errorf("a drill of nothing: %d %v", code, d)
	}
	code, r = e.do("POST", "/api/repertoire/sync", "{}")
	if code != 200 || len(r["studies"].([]any)) != 3 || e.worker.synced != 1 {
		t.Fatalf("the import: %d %v", code, r)
	}
	white := r["sides"].(map[string]any)["white"].(map[string]any)
	if white["cards"] != 10.0 || white["new"] != 10.0 || len(white["gaps"].([]any)) < 5 {
		t.Errorf("white: %v", white)
	}

	// A game shows where it left the studies.
	body, _ := json.Marshal(map[string]string{"pgn": "[White \"gautamj02\"]\n[Black \"x\"]\n[Date \"2026.12.01\"]\n[Result \"1-0\"]\n\n1. e4 e5 2. Nf3 d6 1-0"})
	e.do("POST", "/api/games", string(body))
	_, g := e.do("GET", "/api/games/1", "")
	if l, ok := g["lines"].(map[string]any); !ok || l["by"] != "opponent" || l["ply"] != 4.0 {
		t.Errorf("the lines of the game: %v", g["lines"])
	}
	_, r = e.do("GET", "/api/repertoire", "")
	met := false
	for _, x := range r["sides"].(map[string]any)["white"].(map[string]any)["gaps"].([]any) {
		x := x.(map[string]any)
		met = met || x["reply"] == "d6" && x["met"] == 1.0 && x["points"] == 100.0
	}
	if !met {
		t.Error("the gap does not know the game")
	}

	_, d := e.do("GET", "/api/repertoire/drill?side=black", "")
	line := d["lines"].([]any)[0].(map[string]any)
	first := line["moves"].([]any)[1].(map[string]any)
	if line["side"] != "black" || first["ask"] != true {
		t.Fatalf("the drill: %v", line)
	}
	try := func(position string) int {
		b, _ := json.Marshal(map[string]any{"side": "black", "position": position, "solved": true})
		code, _ := e.do("POST", "/api/repertoire/attempts", string(b))
		return code
	}
	if a, b := try(first["position"].(string)), try("8/8/8/8/8/8/8/8 w - -"); a != 201 || b != 404 {
		t.Errorf("answers: %d %d", a, b)
	}
	if _, r = e.do("GET", "/api/repertoire", ""); r["solvedToday"] != 1.0 {
		t.Errorf("solved today: %v", r["solvedToday"])
	}

	for body, want := range map[string]int{`{"choice":"off"}`: 200, `{"choice":"red"}`: 400} {
		if code, _ := e.do("POST", "/api/repertoire/studies/x21uSXb8", body); code != want {
			t.Errorf("%s: %d", body, code)
		}
	}
	if code, _ := e.do("POST", "/api/repertoire/studies/none", `{"choice":"off"}`); code != 404 {
		t.Errorf("a study that is not there: %d", code)
	}
	if _, r = e.do("GET", "/api/repertoire", ""); r["sides"].(map[string]any)["white"].(map[string]any)["cards"] != 0.0 {
		t.Error("the study is off, but in use")
	}
	if _, g = e.do("GET", "/api/games/1", ""); g["lines"] != nil {
		t.Errorf("lines without a study: %v", g["lines"])
	}
}

func TestAnalyses(t *testing.T) {
	e := setup(t)
	if resp, err := http.Get(e.url + "/"); err != nil || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self' 'wasm-unsafe-eval';") {
		t.Errorf("the page cannot start the engine: %v", err)
	}
	send := func(method, path string, body any) (int, map[string]any) {
		raw, _ := json.Marshal(body)
		return e.do(method, path, string(raw))
	}
	code, out := send("POST", "/api/analyses/read", map[string]string{"text": "[White \"a\"]\n[Opening \"x\"]\n[Black \"b\"]\n[Result \"1-0\"]\n\n1. e4 $1 (1. d4 { or so }) 1... e5 1-0\n\n[White \"c\"]\n\n1. c4 *"})
	if code != 200 || len(out["found"].([]any)) != 2 {
		t.Fatalf("read: %d %v", code, out)
	}
	first := out["found"].([]any)[0].(map[string]any)
	if code, out := send("POST", "/api/analyses/read", map[string]string{"text": "1. e5"}); code != 400 || out["error"] == "" {
		t.Errorf("a broken text: %d %v", code, out)
	}
	if code, out = send("POST", "/api/analyses", first); code != 201 || out["id"] != 1.0 {
		t.Fatalf("save: %d %v", code, out)
	}
	code, x := e.do("GET", "/api/analyses/1", "")
	if code != 200 || x["name"] != "a vs b" || x["version"] != 1.0 {
		t.Fatalf("load: %d %v", code, x)
	}
	want, _ := json.Marshal(first["doc"])
	if got, _ := json.Marshal(x["doc"]); string(got) != string(want) {
		t.Errorf("it came back changed:\n%s\n%s", want, got)
	}
	// The second device saves over an old version only when he says so.
	x["name"] = "Mine"
	if code, out = send("PUT", "/api/analyses/1", x); code != 200 || out["version"] != 2.0 {
		t.Errorf("save again: %d %v", code, out)
	}
	if code, _ = send("PUT", "/api/analyses/1", x); code != 409 {
		t.Errorf("an old version: %d", code)
	}
	x["version"] = 0
	if code, out = send("PUT", "/api/analyses/1", x); code != 200 || out["version"] != 3.0 {
		t.Errorf("overwrite: %d %v", code, out)
	}
	_, list := e.do("GET", "/api/analyses", "")
	if rows := list["analyses"].([]any); len(rows) != 1 || rows[0].(map[string]any)["name"] != "Mine" || fmt.Sprint(rows[0].(map[string]any)["tags"]) != "map[Black:b Result:1-0 White:a]" {
		t.Errorf("the list: %v", list)
	}
	for body, want := range map[string]int{`{"name":" ","doc":{}}`: 400, `{"name":"x"}`: 400, `{"name":"x","doc":{"fen":"8/8/8/8/8/8/8/8 w - - 0 1"}}`: 400} {
		if code, _ := e.do("POST", "/api/analyses", body); code != want {
			t.Errorf("%s: %d, want %d", body, code, want)
		}
	}
	if code, _ = send("PUT", "/api/analyses/9", x); code != 404 {
		t.Errorf("no such analysis: %d", code)
	}
	if code, _ = e.do("DELETE", "/api/analyses/1", "", "Sec-Fetch-Site", "cross-site"); code != 403 {
		t.Errorf("a delete of a different site: %d", code)
	}
	a, _ := e.do("DELETE", "/api/analyses/1", "")
	b, _ := e.do("GET", "/api/analyses/1", "")
	if c, _ := e.do("DELETE", "/api/analyses/1", ""); a != 200 || b != 404 || c != 404 {
		t.Errorf("delete: %d %d %d", a, b, c)
	}
}
