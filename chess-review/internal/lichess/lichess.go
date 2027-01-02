// Package lichess gets games and puzzles from the public API of Lichess. It
// needs no account: every game there is public.
package lichess

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/insights"
	"github.com/Gautam-J/chess-review/internal/store"
)

// UserAgent names the app and no person. Lichess answers 404 to the default
// one of some clients.
const UserAgent = "chess-game-review/0.1 (personal hobby project, low volume)"

// Client talks to Lichess, one request at a time, as its API asks.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// New returns a client of lichess.org.
func New() *Client {
	return &Client{BaseURL: "https://lichess.org", HTTP: &http.Client{Timeout: 10 * time.Minute}}
}

// ErrBusy says that the site asks to come back later.
var ErrBusy = errors.New("the site asks to wait before the next request")

// ErrUnknown says that Lichess does not have it.
var ErrUnknown = errors.New("not found")

func (c *Client) get(ctx context.Context, path string, query url.Values, accept string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", accept)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lichess: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, fmt.Errorf("lichess: %w", ErrBusy)
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("lichess: %w", ErrUnknown)
		}
		return nil, fmt.Errorf("lichess: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

type player struct {
	User *struct {
		Name string `json:"name"`
	} `json:"user"`
	AILevel  int  `json:"aiLevel"`
	Rating   *int `json:"rating"`
	Analysis *struct {
		Accuracy *float64 `json:"accuracy"`
	} `json:"analysis"`
}

func (p player) name() string {
	switch {
	case p.User != nil:
		return p.User.Name
	case p.AILevel > 0:
		return fmt.Sprintf("Stockfish level %d", p.AILevel)
	}
	return "Anonymous"
}

type game struct {
	ID        string `json:"id"`
	Rated     bool   `json:"rated"`
	Variant   string `json:"variant"`
	Speed     string `json:"speed"`
	CreatedAt int64  `json:"createdAt"`
	Status    string `json:"status"`
	Players   struct{ White, Black player }
	Clock     *struct{ Initial, Increment int } `json:"clock"`
	PGN       string                            `json:"pgn"`
}

func endedBy(status string) string {
	switch status {
	case "mate", "resign", "stalemate", "draw":
		return status
	case "outoftime":
		return "time"
	case "timeout", "noStart", "aborted":
		return "abandoned"
	}
	return "other"
}

// overlap is how far before the newest known game an import starts: a slow
// game can end long after a newer one.
const overlap = 14 * 24 * time.Hour

// Games calls add with each game of a user since the cursor, oldest first,
// and returns the next cursor (the start of the newest game, in ms).
func (c *Client) Games(ctx context.Context, user, cursor string, add func(store.NewGameInput) error) (next string, err error) {
	q := url.Values{"pgnInJson": {"true"}, "clocks": {"true"}, "evals": {"false"}, "accuracy": {"true"},
		"opening": {"false"}, "sort": {"dateAsc"}}
	newest, _ := strconv.ParseInt(cursor, 10, 64)
	if newest > 0 {
		q.Set("since", strconv.FormatInt(max(0, newest-overlap.Milliseconds()), 10))
	}
	body, err := c.get(ctx, "/api/games/user/"+url.PathEscape(user), q, "application/x-ndjson")
	if err != nil {
		return "", err
	}
	defer body.Close()
	lines := bufio.NewScanner(body)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		if len(strings.TrimSpace(lines.Text())) == 0 {
			continue
		}
		var g game
		if err := json.Unmarshal(lines.Bytes(), &g); err != nil {
			return "", fmt.Errorf("lichess: game: %w", err)
		}
		newest = max(newest, g.CreatedAt)
		if g.Variant != "standard" && g.Variant != "fromPosition" {
			continue
		}
		in := store.NewGameInput{
			Source: "lichess", SourceID: g.ID, URL: "https://lichess.org/" + g.ID, PGN: g.PGN, Variant: g.Variant, Speed: g.Speed,
			Rated: &g.Rated, PlayedAt: time.UnixMilli(g.CreatedAt), White: g.Players.White.name(), Black: g.Players.Black.name(),
			WhiteRating: g.Players.White.Rating, BlackRating: g.Players.Black.Rating, EndedBy: endedBy(g.Status),
		}
		if g.Clock != nil {
			in.TimeControl = fmt.Sprintf("%d+%d", g.Clock.Initial, g.Clock.Increment)
		}
		for i, p := range []player{g.Players.White, g.Players.Black} {
			if p.Analysis != nil {
				in.SiteAccuracy[i] = p.Analysis.Accuracy
			}
		}
		if err := add(in); err != nil {
			return "", err
		}
	}
	if err := lines.Err(); err != nil {
		return "", fmt.Errorf("lichess: %w", err)
	}
	return strconv.FormatInt(newest, 10), nil
}

// Puzzle is a puzzle, ready to solve: the solver is to move in FEN.
type Puzzle struct {
	ID     string
	FEN    string
	Last   string // the move that led to FEN
	Moves  []string
	Rating int
	Themes []string
}

// Puzzles returns up to n puzzles of a theme. The level is easiest, easier,
// normal, harder or hardest; without an account they are around 1500.
func (c *Client) Puzzles(ctx context.Context, theme, level string, n int) ([]Puzzle, error) {
	body, err := c.get(ctx, "/api/puzzle/batch/"+url.PathEscape(theme),
		url.Values{"nb": {strconv.Itoa(n)}, "difficulty": {level}}, "application/json")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var batch struct {
		Puzzles []struct {
			Game   struct{ PGN string }
			Puzzle struct {
				ID       string
				Rating   int
				Solution []string
				Themes   []string
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&batch); err != nil {
		return nil, fmt.Errorf("lichess: puzzles: %w", err)
	}
	var out []Puzzle
	for _, p := range batch.Puzzles {
		// The game stops at the opponent's last move before the puzzle.
		g, err := chess.ParsePGN(p.Game.PGN)
		if err != nil || p.Puzzle.ID == "" || len(p.Puzzle.Solution) == 0 {
			continue
		}
		last := g.Moves[len(g.Moves)-1]
		pos := last.After
		if !legal(pos, p.Puzzle.Solution) {
			continue
		}
		out = append(out, Puzzle{ID: p.Puzzle.ID, FEN: pos.FEN(), Last: last.Move.UCI(), Moves: p.Puzzle.Solution, Rating: p.Puzzle.Rating, Themes: p.Puzzle.Themes})
	}
	return out, nil
}

func legal(pos chess.Position, moves []string) bool {
	for _, t := range moves {
		m, err := pos.ParseUCI(t)
		if err != nil {
			return false
		}
		pos, _ = pos.Play(m)
	}
	return true
}

// Study is a public study as the list of Lichess gives it.
type Study struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// maxStudy bounds a study: 64 chapters with long comments stay far below it.
const maxStudy = 8 << 20

// Studies lists the public studies of a user.
func (c *Client) Studies(ctx context.Context, user string) ([]Study, error) {
	body, err := c.get(ctx, "/api/study/by/"+url.PathEscape(user), nil, "application/x-ndjson")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var out []Study
	d := json.NewDecoder(io.LimitReader(body, maxStudy))
	for {
		var s struct {
			ID, Name             string
			CreatedAt, UpdatedAt int64
		}
		if err := d.Decode(&s); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("lichess: studies: %w", err)
		}
		if s.ID != "" {
			out = append(out, Study{ID: s.ID, Name: s.Name, CreatedAt: time.UnixMilli(s.CreatedAt), UpdatedAt: time.UnixMilli(s.UpdatedAt)})
		}
	}
}

// StudyPGN returns all chapters of a study, with comments, drawings and
// variations.
func (c *Client) StudyPGN(ctx context.Context, id string) (string, error) {
	body, err := c.get(ctx, "/api/study/"+url.PathEscape(id)+".pgn", url.Values{"orientation": {"true"}, "clocks": {"false"}}, "application/x-chess-pgn")
	if err != nil {
		return "", err
	}
	defer body.Close()
	text, err := io.ReadAll(io.LimitReader(body, maxStudy))
	if err != nil {
		return "", fmt.Errorf("lichess: study: %w", err)
	}
	return string(text), nil
}

// CloudLine is one line of a cloud evaluation, from White's side.
type CloudLine struct {
	Moves []string // UCI
	CP    *int
	Mate  *int
}

// CloudEval returns the best lines that Lichess has stored for a position.
// ErrUnknown says that nobody looked at it deeply yet.
func (c *Client) CloudEval(ctx context.Context, fen string, lines int) (depth int, out []CloudLine, err error) {
	body, err := c.get(ctx, "/api/cloud-eval", url.Values{"fen": {fen}, "multiPv": {strconv.Itoa(lines)}}, "application/json")
	if err != nil {
		return 0, nil, err
	}
	defer body.Close()
	var x struct {
		Depth int
		PVs   []struct {
			Moves string
			CP    *int
			Mate  *int
		}
	}
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&x); err != nil {
		return 0, nil, fmt.Errorf("lichess: evaluation: %w", err)
	}
	for _, v := range x.PVs {
		out = append(out, CloudLine{Moves: strings.Fields(v.Moves), CP: v.CP, Mate: v.Mate})
	}
	return x.Depth, out, nil
}

// Ratings returns his rating at each speed that he has rated games at. Before
// the first one, Lichess says 1500 for everybody.
func (c *Client) Ratings(ctx context.Context, user string) ([]insights.Rating, error) {
	body, err := c.get(ctx, "/api/user/"+url.PathEscape(user), nil, "application/json")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var u struct {
		Perfs map[string]struct {
			Games, Rating int
			Prov          bool
		}
	}
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&u); err != nil {
		return nil, fmt.Errorf("lichess: %w", err)
	}
	var out []insights.Rating
	for _, speed := range []string{"ultraBullet", "bullet", "blitz", "rapid", "classical", "correspondence"} {
		if p := u.Perfs[speed]; p.Games > 0 && p.Rating > 0 {
			out = append(out, insights.Rating{Speed: speed, Value: p.Rating, Games: p.Games, Provisional: p.Prov})
		}
	}
	return out, nil
}
