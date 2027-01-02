package coach

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Window is how many of his newest games the coach looks at.
const Window = 60

// Theme says what a theme is in plain words.
type Theme struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Tip  string `json:"tip"`
}

// themes holds every theme that a mistake can get. Each key is a theme of
// the Lichess puzzles too.
var themes = []Theme{
	{"hangingPiece", "Loose pieces", "Before each move, look for pieces that nobody guards, yours and theirs."},
	{"fork", "Forks", "Look for one move that hits two targets at once, above all with knights and queens."},
	{"pin", "Pins", "A piece in front of its king or queen often cannot move. Attack it again."},
	{"skewer", "Skewers", "Attack a big piece with a smaller one behind it, along a line."},
	{"discoveredAttack", "Discovered attacks", "Moving one piece can open a line for another. Check what stands behind."},
	{"trappedPiece", "Trapped pieces", "Count the safe squares of a piece before it goes deep into enemy land."},
	{"capturingDefender", "Taking the defender", "When a piece guards something, taking the guard wins what it guarded."},
	{"backRankMate", "Back-rank mates", "Give your king a way out, and watch for theirs without one."},
	{"mateIn1", "Mate in 1", "Look at every check first, each move."},
	{"mateIn2", "Mate in 2", "Checks first, then captures, then threats: follow each check one move further."},
	{"mateIn3", "Mate in 3", "Follow forcing moves to the end before you pick a quiet one."},
	{"mateIn4", "Mating attacks", "When their king is open, bring one more piece before you strike."},
	{"promotion", "Promotion", "A pawn close to the last rank is worth a piece. Count the race."},
	{"opening", "Opening play", "Develop, take the centre, castle, and move each piece once."},
	{"middlegame", "Middlegame choices", "No tactic there? Improve your worst piece."},
	{"endgame", "Endgames", "Bring the king to the centre and push passed pawns."},
	{"pawnEndgame", "Pawn endgames", "Learn the opposition and the square of the pawn."},
	{"rookEndgame", "Rook endgames", "Put rooks behind passed pawns, and keep them active."},
	{"queenEndgame", "Queen endgames", "Keep checking, and hide your king from checks."},
	{"bishopEndgame", "Bishop endgames", "Put your pawns on the other color than your bishop."},
	{"knightEndgame", "Knight endgames", "Outside passed pawns pull the knight away."},
}

// ThemeOf returns the words for a theme.
func ThemeOf(key string) Theme {
	for _, t := range themes {
		if t.Key == key {
			return t
		}
	}
	return Theme{Key: key, Name: key}
}

// Focus is a weakness with its words.
type Focus struct {
	store.Weakness
	Name  string `json:"name"`
	Tip   string `json:"tip"`
	Level string `json:"level"`
}

// Overview is the page of the coach.
type Overview struct {
	Focus    []Focus             `json:"focus"`
	Trend    []store.GamePoint   `json:"trend"`
	Habits   []store.Habit       `json:"habits"`
	Practice store.PracticeStats `json:"practice"`
}

// Coach picks what to practise.
type Coach struct {
	Store   *store.Store
	Lichess *lichess.Client
	Now     func() time.Time
	Zone    *time.Location
}

func (c *Coach) today() time.Time { return c.Now().In(c.Zone) }

// Overview reads everything that the coach knows.
func (c *Coach) Overview(ctx context.Context) (o Overview, err error) {
	weak, err := c.Store.Weaknesses(ctx, Window)
	if err != nil {
		return o, err
	}
	rating, err := c.Store.PuzzleRating(ctx)
	if err != nil {
		return o, err
	}
	o.Focus = []Focus{}
	for _, w := range weak {
		t := ThemeOf(w.Theme)
		level, err := c.level(ctx, w.Theme, rating)
		if err != nil {
			return o, err
		}
		o.Focus = append(o.Focus, Focus{Weakness: w, Name: t.Name, Tip: t.Tip, Level: level})
	}
	if o.Trend, err = c.Store.Trend(ctx, Window); err != nil {
		return o, err
	}
	if o.Habits, err = c.Store.Habits(ctx); err != nil {
		return o, err
	}
	o.Practice, err = c.Store.Practice(ctx, c.today())
	return o, err
}

// Item is one thing to solve: an own position or a puzzle. The person to
// move in FEN is him; Moves alternates between him and the reply.
type Item struct {
	Kind    string   `json:"kind"` // own, puzzle
	Puzzle  string   `json:"puzzle,omitempty"`
	GameID  int64    `json:"gameId,omitempty"`
	Ply     int      `json:"ply,omitempty"`
	FEN     string   `json:"fen"`
	Last    string   `json:"last,omitempty"` // the move that led to FEN
	Moves   []string `json:"moves"`
	Theme   string   `json:"theme"`
	Name    string   `json:"name"`
	Tip     string   `json:"tip"`
	Rating  int      `json:"rating,omitempty"`
	Played  string   `json:"played,omitempty"`
	Line    []string `json:"line,omitempty"`
	Comment string   `json:"comment,omitempty"`
	Title   string   `json:"title"`
}

const (
	sessionSize = 10
	ownShare    = 4
	batch       = 30
)

// Levels of the puzzles, by the names of Lichess. Without an account their
// ratings are around 900, 1200, 1500, 1800 and 2100.
var levels = []string{"easiest", "easier", "normal", "harder", "hardest"}

// start is the level closest to his rating, and the easiest without one.
func start(rating int) int {
	return max(0, min((rating-750)/300, len(levels)-1))
}

// Level picks the level of the next puzzles. It starts close to his rating,
// and then goes by his tries: one up when 8 of the last 10 at a level are
// solved, one down when 7 are not.
func Level(results []store.PuzzleResult, rating int) string {
	at := start(rating)
	var last []bool
	for _, r := range results {
		if r.Level != levels[at] {
			continue
		}
		last = append(last, r.Solved)
		if len(last) > 10 {
			last = last[1:]
		}
		hits := 0
		for _, ok := range last {
			if ok {
				hits++
			}
		}
		switch {
		case hits >= 8 && at < len(levels)-1:
			at, last = at+1, nil
		case len(last)-hits >= 7 && at > 0:
			at, last = at-1, nil
		}
	}
	return levels[at]
}

func (c *Coach) level(ctx context.Context, theme string, rating int) (string, error) {
	r, err := c.Store.PuzzleResults(ctx, theme)
	return Level(r, rating), err
}

// Session puts together ten things to solve. An empty theme mixes his three
// most costly ones.
func (c *Coach) Session(ctx context.Context, theme string) ([]Item, error) {
	own, err := c.Store.Drills(ctx, theme, c.today(), ownShare)
	if err != nil {
		return nil, err
	}
	var mine []Item
	for _, d := range own {
		t := ThemeOf(d.Theme)
		last := ""
		if d.Last != nil {
			last = *d.Last
		}
		mine = append(mine, Item{Last: last, Kind: "own", GameID: d.GameID, Ply: d.Ply, FEN: d.FEN, Moves: []string{d.BestUCI}, Theme: d.Theme,
			Name: t.Name, Tip: t.Tip, Played: d.SAN, Line: d.Line, Comment: d.Comment,
			Title: fmt.Sprintf("Your game against %s, %s", d.Opponent, d.PlayedAt.In(c.Zone).Format("2 Jan 2006"))})
	}
	want := []string{theme}
	if theme == "" {
		weak, err := c.Store.Weaknesses(ctx, Window)
		if err != nil {
			return nil, err
		}
		want = nil
		for _, w := range weak {
			if len(want) < 3 {
				want = append(want, w.Theme)
			}
		}
		if len(want) == 0 {
			want = []string{"hangingPiece", "fork", "mateIn1"}
		}
	}
	rating, err := c.Store.PuzzleRating(ctx)
	if err != nil {
		return nil, err
	}
	need := sessionSize - len(mine)
	var lists [][]Item
	for _, t := range want {
		p, err := c.puzzles(ctx, t, rating, need)
		if err != nil {
			return nil, err
		}
		lists = append(lists, p)
	}
	seen := map[string]bool{}
	var puzzles []Item
	for i := 0; i < need && len(puzzles) < need; i++ {
		for _, l := range lists {
			if i < len(l) && len(puzzles) < need && !seen[l[i].Puzzle] {
				seen[l[i].Puzzle] = true
				puzzles = append(puzzles, l[i])
			}
		}
	}
	// Own positions first in each pair, so that a short session has both.
	out := []Item{}
	for i := 0; i < max(len(mine), len(puzzles)); i++ {
		if i < len(mine) {
			out = append(out, mine[i])
		}
		if i < len(puzzles) {
			out = append(out, puzzles[i])
		}
	}
	return out, nil
}

func (c *Coach) puzzles(ctx context.Context, theme string, rating, n int) ([]Item, error) {
	level, err := c.level(ctx, theme, rating)
	if err != nil {
		return nil, err
	}
	have, err := c.Store.FreshPuzzles(ctx, theme, level, rating, n)
	if err != nil {
		return nil, err
	}
	if len(have) < n {
		fetch, cancel := context.WithTimeout(ctx, 15*time.Second)
		got, err := c.Lichess.Puzzles(fetch, theme, level, batch)
		cancel()
		if err != nil {
			// Practice goes on with what is here.
			slog.Warn("puzzles did not come", "theme", theme, "err", err)
		}
		rows := make([]store.Puzzle, len(got))
		for i, p := range got {
			rows[i] = store.Puzzle{ID: p.ID, FEN: p.FEN, Last: p.Last, Moves: p.Moves, Rating: p.Rating, Themes: p.Themes, Theme: theme, Level: level}
		}
		if _, err := c.Store.AddPuzzles(ctx, rows); err != nil {
			return nil, err
		}
		if have, err = c.Store.FreshPuzzles(ctx, theme, level, rating, n); err != nil {
			return nil, err
		}
	}
	t := ThemeOf(theme)
	var out []Item
	for _, p := range have {
		if _, err := chess.ParseFEN(p.FEN); err != nil {
			continue
		}
		out = append(out, Item{Kind: "puzzle", Puzzle: p.ID, FEN: p.FEN, Last: p.Last, Moves: p.Moves, Theme: theme, Name: t.Name, Tip: t.Tip,
			Rating: p.Rating, Title: "Puzzle from Lichess"})
	}
	return out, nil
}

// Attempt stores a try. theme is the one that the puzzle came for.
func (c *Coach) Attempt(ctx context.Context, puzzle, theme string, game int64, ply int, solved bool, spentMS int64) error {
	return c.Store.Attempt(ctx, puzzle, theme, game, ply, solved, spentMS, c.today())
}
