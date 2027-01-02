// Package web serves the app: the JSON API and the built React files.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Gautam-J/chess-review/internal/access"
	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/insights"
	"github.com/Gautam-J/chess-review/internal/repertoire"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Worker is the background work as the API needs it.
type Worker interface {
	SyncNow()
	// Look is SyncNow for a game that he waits for, which can be late.
	Look()
	Looking() store.Looking
	Wake()
}

// Deps holds what the router needs.
type Deps struct {
	Check  *access.Check
	Static fs.FS
	Store  *store.Store
	Coach  *coach.Coach
	Lines  *repertoire.Service
	Worker Worker
}

const (
	maxBody  = 2 << 20 // a PGN file with a few hundred games
	maxGames = 500
	pageSize = 30
)

type api struct {
	Deps
	cache insightCache
}

// insightCache keeps the games in memory until a new game or review comes.
type insightCache struct {
	mu      sync.Mutex
	version string
	games   []*insights.Game
}

func (a *api) insightGames(ctx context.Context) ([]*insights.Game, error) {
	a.cache.mu.Lock()
	defer a.cache.mu.Unlock()
	v, err := a.Store.InsightsVersion(ctx)
	if err != nil {
		return nil, err
	}
	if a.cache.games == nil || v != a.cache.version {
		games, err := a.Store.InsightGames(ctx)
		if err != nil {
			return nil, err
		}
		a.cache.games, a.cache.version = games, v
	}
	return a.cache.games, nil
}

// NewRouter returns the handler of the service. Cloudflare Access guards
// every route, and a write must come from a page of the app itself.
func NewRouter(d Deps) http.Handler {
	a := &api{Deps: d}
	r := chi.NewRouter()
	r.Get("/api/status", a.status)
	r.Post("/api/sync", a.sync)
	r.Get("/api/games", a.games)
	r.Post("/api/games", a.addGames)
	r.Get("/api/games/others", a.others)
	r.Get("/api/games/{id}", a.game)
	r.Delete("/api/games/{id}", a.deleteGame)
	r.Post("/api/games/{id}/review", a.review)
	r.Get("/api/insights", a.insights)
	r.Get("/api/coach", a.overview)
	r.Get("/api/practice", a.practice)
	r.Post("/api/practice/attempts", a.attempt)
	r.Get("/api/repertoire", a.repertoire)
	r.Post("/api/repertoire/sync", a.fetchStudies)
	r.Post("/api/repertoire/studies/{id}", a.chooseStudy)
	r.Get("/api/repertoire/drill", a.drill)
	r.Post("/api/repertoire/attempts", a.lineAttempt)
	r.Get("/api/analyses", a.analyses)
	r.Post("/api/analyses", a.addAnalysis)
	r.Post("/api/analyses/read", a.readAnalysis)
	r.Get("/api/analyses/{id}", a.analysis)
	r.Put("/api/analyses/{id}", a.saveAnalysis)
	r.Delete("/api/analyses/{id}", a.deleteAnalysis)
	r.Handle("/api/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	}))
	r.Handle("/*", static(d.Static))
	return headers(d.Check.Require(http.NewCrossOriginProtection().Handler(r)))
}

// headers sets the rules for the browser. The engine of the analysis board is
// WebAssembly, which needs a word of its own in the policy.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("api: write answer", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if !errors.Is(err, context.Canceled) {
		slog.Error("api: request failed", "err", err)
	}
	writeError(w, http.StatusInternalServerError, "internal error")
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "send JSON")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(into); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			writeError(w, http.StatusRequestEntityTooLarge, "that is too much at once: 2 MB is the limit")
			return false
		}
		writeError(w, http.StatusBadRequest, "the JSON is not valid")
		return false
	}
	return true
}

func gameID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
	}
	return id, err == nil
}

func (a *api) status(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.Status(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	st.Looking = a.Worker.Looking()
	writeJSON(w, http.StatusOK, st)
}

func (a *api) sync(w http.ResponseWriter, r *http.Request) {
	a.Worker.Look()
	writeJSON(w, http.StatusAccepted, struct{}{})
}

func (a *api) games(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	games, total, err := a.Store.Games(r.Context(), store.Filter{Source: q.Get("source"), Outcome: q.Get("outcome"), Query: strings.TrimSpace(q.Get("q")),
		Offset: max(0, offset), Limit: pageSize})
	if err != nil {
		fail(w, err)
		return
	}
	if games == nil {
		games = []store.Summary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"games": games, "total": total})
}

func (a *api) game(w http.ResponseWriter, r *http.Request) {
	id, ok := gameID(w, r)
	if !ok {
		return
	}
	g, err := a.Store.Game(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	var trace *repertoire.Trace
	if g.MyColor != nil {
		if trace, err = a.Lines.Follow(r.Context(), *g.MyColor, g.PGN, g.PlayedAt); err != nil {
			fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, struct {
		*store.Detail
		Notes *insights.Notes   `json:"notes"`
		Lines *repertoire.Trace `json:"lines"`
	}{g, look(g), trace})
}

// look counts a reviewed game; it is nil before the review.
func look(g *store.Detail) *insights.Notes {
	if len(g.Plies) == 0 || g.WhiteAccuracy == nil && g.BlackAccuracy == nil {
		return nil
	}
	info := insights.GameInfo{WhiteName: g.White, BlackName: g.Black, Result: g.Result, EndedBy: g.EndedBy, BlackFirst: g.Plies[0].Color == "black"}
	if g.MyColor != nil && *g.MyColor == "white" {
		info.WhiteName = "You"
	} else if g.MyColor != nil {
		info.BlackName = "You"
	}
	if g.TurningPly != nil {
		info.Turning = *g.TurningPly
	}
	var phases []struct {
		Name           string
		FromPly, ToPly int
	}
	if err := json.Unmarshal(g.Phases, &phases); err != nil {
		slog.Warn("api: phases", "game", g.ID, "err", err)
	}
	for _, p := range phases {
		info.Phases = append(info.Phases, insights.Phase{Name: p.Name, From: p.FromPly, To: p.ToPly})
	}
	moves := make([]insights.GameMove, len(g.Plies))
	for i, p := range g.Plies {
		if p.Win == nil {
			return nil
		}
		moves[i] = insights.GameMove{Ply: p.Ply, White: p.Color == "white", SAN: p.SAN, Label: p.Label, Loss: p.Loss, Win: *p.Win,
			CP: p.Eval.CP, Mate: p.Eval.Mate, SpentMS: p.SpentMS}
	}
	return insights.Look(moves, info)
}

func (a *api) insights(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := insights.Filter{Color: q.Get("color"), Source: q.Get("source")}
	if v := q.Get("last"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "last is not a number")
			return
		}
		f.Last = n
	}
	games, err := a.insightGames(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	known, err := a.Store.Ratings(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	report := insights.Compute(games, f, a.Coach.Zone)
	report.Now = insights.Now(games, known)
	writeJSON(w, http.StatusOK, report)
}

func (a *api) review(w http.ResponseWriter, r *http.Request) {
	id, ok := gameID(w, r)
	if !ok {
		return
	}
	if err := a.Store.Ask(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	a.Worker.Wake()
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// others lists the games in which he is no player.
func (a *api) others(w http.ResponseWriter, r *http.Request) {
	games, err := a.Store.Others(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if games == nil {
		games = []store.Other{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"games": games})
}

// deleteGame removes a game between others, and never one of his own.
func (a *api) deleteGame(w http.ResponseWriter, r *http.Request) {
	id, ok := gameID(w, r)
	if !ok {
		return
	}
	switch err := a.Store.DeleteOther(r.Context(), id); {
	case errors.Is(err, store.ErrHis):
		writeError(w, http.StatusConflict, "this is one of your own games, and they stay")
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusOK, struct{}{})
	}
}

// addGames takes a text with one or more games in PGN. It says how many of
// them have him as a player.
func (a *api) addGames(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PGN string `json:"pgn"`
	}
	if !decode(w, r, &body) {
		return
	}
	if _, err := chess.ParseFEN(strings.TrimSpace(body.PGN)); err == nil {
		writeError(w, http.StatusBadRequest, "that is a position, and a review needs the moves of a game: paste its PGN")
		return
	}
	texts := chess.SplitPGN(body.PGN)
	if len(texts) == 0 {
		writeError(w, http.StatusBadRequest, "there is no game in it")
		return
	}
	if len(texts) > maxGames {
		writeError(w, http.StatusBadRequest, "500 games at once is the limit")
		return
	}
	// Read them all first, so that a broken one stores nothing.
	games := make([]store.NewGameInput, len(texts))
	for i, t := range texts {
		g, err := chess.ParsePGN(t)
		if err != nil {
			message := err.Error()
			if len(texts) > 1 {
				message = "game " + strconv.Itoa(i+1) + ": " + message
			}
			writeError(w, http.StatusBadRequest, message)
			return
		}
		games[i] = pasted(g, t)
	}
	ids := []int64{}
	added, mine := 0, 0
	for _, in := range games {
		if a.Store.Plays(in) {
			mine++
		}
		id, isNew, err := a.Store.AddGame(r.Context(), in, store.Asked)
		if err != nil {
			fail(w, err)
			return
		}
		ids = append(ids, id)
		if isNew {
			added++
		}
	}
	a.Worker.Wake()
	writeJSON(w, http.StatusCreated, map[string]any{"ids": ids, "added": added, "mine": mine})
}

func pasted(g *chess.Game, text string) store.NewGameInput {
	name := func(tag, other string) string {
		if v := strings.TrimSpace(g.Tags[tag]); v != "" && v != "?" {
			return v
		}
		return other
	}
	rating := func(tag string) *int {
		if n, err := strconv.Atoi(g.Tags[tag]); err == nil && n > 0 {
			return &n
		}
		return nil
	}
	in := store.NewGameInput{Source: "pgn", PGN: text, White: name("White", "White"), Black: name("Black", "Black"),
		WhiteRating: rating("WhiteElo"), BlackRating: rating("BlackElo"), PlayedAt: time.Now()}
	if tc := g.Tags["TimeControl"]; tc != "-" && tc != "?" {
		in.TimeControl = tc
	}
	for _, try := range [][2]string{{"UTCDate", "UTCTime"}, {"Date", "UTCTime"}, {"Date", ""}} {
		layout, value := "2006.01.02", g.Tags[try[0]]
		if try[1] != "" {
			layout, value = layout+" 15:04:05", value+" "+g.Tags[try[1]]
		}
		if t, err := time.Parse(layout, value); err == nil {
			in.PlayedAt = t
			break
		}
	}
	if last := g.Moves[len(g.Moves)-1].After; last.InCheck() && len(last.LegalMoves()) == 0 {
		in.EndedBy = "mate"
	}
	return in
}

func (a *api) overview(w http.ResponseWriter, r *http.Request) {
	o, err := a.Coach.Overview(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (a *api) practice(w http.ResponseWriter, r *http.Request) {
	theme := r.URL.Query().Get("theme")
	if theme != "" && coach.ThemeOf(theme).Name == theme {
		writeError(w, http.StatusBadRequest, "unknown theme")
		return
	}
	items, err := a.Coach.Session(r.Context(), theme)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *api) attempt(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Puzzle  string `json:"puzzle"`
		Theme   string `json:"theme"`
		GameID  int64  `json:"gameId"`
		Ply     int    `json:"ply"`
		Solved  bool   `json:"solved"`
		SpentMS int64  `json:"spentMs"`
	}
	if !decode(w, r, &b) {
		return
	}
	if (b.Puzzle == "") == (b.GameID == 0) {
		writeError(w, http.StatusBadRequest, "name a puzzle or a position")
		return
	}
	if err := a.Coach.Attempt(r.Context(), b.Puzzle, b.Theme, b.GameID, b.Ply, b.Solved, max(0, b.SpentMS)); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct{}{})
}

func (a *api) repertoire(w http.ResponseWriter, r *http.Request) {
	o, err := a.Lines.Overview(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// fetchStudies gets the studies while he waits, since he just wrote a line.
// The ideas for new gaps come in the background after it.
func (a *api) fetchStudies(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if err := a.Lines.Fetch(ctx, true); err != nil {
		slog.Warn("api: studies", "err", err)
		writeError(w, http.StatusBadGateway, "Lichess did not answer. Your lines stay as they are, so try again in a minute.")
		return
	}
	a.Worker.SyncNow()
	a.repertoire(w, r)
}

func (a *api) chooseStudy(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Choice string `json:"choice"`
	}
	if !decode(w, r, &b) {
		return
	}
	switch b.Choice {
	case "", "white", "black", "off":
	default:
		writeError(w, http.StatusBadRequest, "choose white, black or off")
		return
	}
	if err := a.Lines.Choose(r.Context(), chi.URLParam(r, "id"), b.Choice); err != nil {
		fail(w, err)
		return
	}
	a.Worker.SyncNow()
	a.repertoire(w, r)
}

func (a *api) drill(w http.ResponseWriter, r *http.Request) {
	side := r.URL.Query().Get("side")
	if side != "" && side != "white" && side != "black" {
		writeError(w, http.StatusBadRequest, "side is white or black")
		return
	}
	lines, err := a.Lines.Drills(r.Context(), side)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
}

func (a *api) lineAttempt(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Side     string `json:"side"`
		Position string `json:"position"`
		Solved   bool   `json:"solved"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := a.Lines.Try(r.Context(), b.Side, b.Position, b.Solved); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct{}{})
}

// static serves a file of the app. Vite names the files of assets/ by their
// content, so a browser keeps them for good. Any other path is a route of
// the app and gets index.html.
func static(files fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		info, err := fs.Stat(files, name)
		if err == nil && !info.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, files, name)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, files, "index.html")
	})
}
