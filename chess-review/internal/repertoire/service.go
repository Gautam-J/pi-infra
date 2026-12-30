package repertoire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/popular"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Service keeps his studies up to date and answers the pages about them.
type Service struct {
	Store   *store.Store
	Lichess *lichess.Client
	User    string
	Now     func() time.Time
	Zone    *time.Location
	// Pause is the wait between two requests to Lichess; 0 is a second.
	Pause time.Duration

	fetching sync.Mutex
	mu       sync.Mutex
	books    *books
	met      *games
}

// books is what the studies hold; nil until it is read, and after a change.
type books struct {
	studies  []store.Study
	chapters map[string][]*Chapter
	bySide   map[string]*Book
}

type games struct {
	version string
	bySide  map[string]Met
	count   map[string]int
}

var sides = []string{"white", "black"}

func (s *Service) today() time.Time { return s.Now().In(s.Zone) }

func (s *Service) forget() {
	s.mu.Lock()
	s.books = nil
	s.mu.Unlock()
}

func (s *Service) load(ctx context.Context) (*books, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.books != nil {
		return s.books, nil
	}
	list, err := s.Store.Studies(ctx)
	if err != nil {
		return nil, err
	}
	b := &books{studies: list, chapters: map[string][]*Chapter{}, bySide: map[string]*Book{}}
	var all []*Chapter
	for _, x := range list {
		choice := ""
		if x.Choice != nil {
			choice = *x.Choice
		}
		c := Read(Study{ID: x.ID, Name: x.Name, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt, PGN: x.PGN, Choice: choice})
		b.chapters[x.ID] = c
		all = append(all, c...)
	}
	for _, side := range sides {
		b.bySide[side] = NewBook(side, all)
	}
	s.books = b
	return b, nil
}

// own reads his games once for each new one.
func (s *Service) own(ctx context.Context) (*games, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.Store.OwnGamesVersion(ctx)
	if err != nil {
		return nil, err
	}
	if s.met != nil && s.met.version == v {
		return s.met, nil
	}
	list, err := s.Store.OwnGames(ctx)
	if err != nil {
		return nil, err
	}
	g := &games{version: v, bySide: map[string]Met{"white": {}, "black": {}}, count: map[string]int{}}
	for _, x := range list {
		p, err := chess.ParsePGN(x.PGN)
		if err != nil {
			continue // a game without moves
		}
		g.bySide[x.Color].Add(x.ID, x.Outcome, Moves(p))
		g.count[x.Color]++
	}
	s.met = g
	return g, nil
}

// Moves lists the half-moves of a game with the positions before them.
func Moves(g *chess.Game) []GameMove {
	out := make([]GameMove, len(g.Moves))
	p := g.Start
	for i, m := range g.Moves {
		out[i] = GameMove{UCI: m.Move.UCI(), SAN: m.SAN, Before: p}
		p = m.After
	}
	return out
}

func (s *Service) pause(ctx context.Context) error {
	d := s.Pause
	if d == 0 {
		d = time.Second
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// refetch is how long a study is taken as it is while its date stays.
const refetch = 6 * time.Hour

// Fetch gets his public studies. With all it gets each one again, else only
// the ones that changed.
func (s *Service) Fetch(ctx context.Context, all bool) error {
	if s.User == "" {
		return nil
	}
	s.fetching.Lock()
	defer s.fetching.Unlock()
	err := s.fetch(ctx, all)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.forget()
	return errors.Join(err, s.Store.StudySyncDone(ctx, err))
}

func (s *Service) fetch(ctx context.Context, all bool) error {
	list, err := s.Lichess.Studies(ctx, s.User)
	if err != nil {
		return err
	}
	have, err := s.Store.Studies(ctx)
	if err != nil {
		return err
	}
	old := map[string]store.Study{}
	for _, x := range have {
		old[x.ID] = x
	}
	ids := []string{}
	for _, x := range list {
		ids = append(ids, x.ID)
		if o, ok := old[x.ID]; ok && !all && o.UpdatedAt.Equal(x.UpdatedAt) && o.Name == x.Name && s.Now().Sub(o.FetchedAt) < refetch {
			continue
		}
		if err := s.pause(ctx); err != nil {
			return err
		}
		pgn, err := s.Lichess.StudyPGN(ctx, x.ID)
		if err != nil {
			return fmt.Errorf("the study %q: %w", x.Name, err)
		}
		if err := s.Store.SaveStudy(ctx, store.Study{ID: x.ID, Name: x.Name, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt, PGN: pgn}); err != nil {
			return err
		}
		if pgn != old[x.ID].PGN {
			slog.Info("study fetched", "study", x.ID)
		}
	}
	return s.Store.KeepStudies(ctx, ids)
}

// Sync is the background work: the studies, and then ideas for the gaps.
func (s *Service) Sync(ctx context.Context) error {
	if err := s.Fetch(ctx, false); err != nil {
		return err
	}
	return s.fetchIdeas(ctx)
}

const (
	ideasAtOnce = 40
	askAgain    = 14 * 24 * time.Hour
)

// fetchIdeas asks Lichess what its engine found for each gap. Lichess has
// looked at nearly every common opening position already, much deeper than a
// Raspberry Pi can.
func (s *Service) fetchIdeas(ctx context.Context) error {
	b, err := s.load(ctx)
	if err != nil {
		return err
	}
	met, err := s.own(ctx)
	if err != nil {
		return err
	}
	var gaps []Gap
	var keys []string
	for _, side := range sides {
		g, _ := b.bySide[side].Gaps(met.bySide[side])
		gaps = append(gaps, g...)
	}
	for _, g := range gaps {
		keys = append(keys, g.key)
	}
	have, err := s.Store.Ideas(ctx, keys)
	if err != nil {
		return err
	}
	asked := 0
	for _, g := range gaps {
		if h, ok := have[g.key]; ok && (len(h.Ideas) > 2 || s.Now().Sub(h.FetchedAt) < askAgain) {
			continue
		}
		if asked++; asked > ideasAtOnce {
			return nil // the next run goes on
		}
		if err := s.pause(ctx); err != nil {
			return err
		}
		depth, lines, err := s.Lichess.CloudEval(ctx, g.FEN, 3)
		if err != nil && !errors.Is(err, lichess.ErrUnknown) {
			return err
		}
		raw, err := json.Marshal(ideas(g.FEN, lines))
		if err != nil {
			return err
		}
		if err := s.Store.SaveIdeas(ctx, g.key, raw, depth); err != nil {
			return err
		}
	}
	return nil
}

// ideas writes the lines of the engine in SAN. The first one always stays, the
// others only when they are nearly as good.
func ideas(fen string, lines []lichess.CloudLine) []Idea {
	out := []Idea{}
	start, err := chess.ParseFEN(fen)
	if err != nil {
		return out
	}
	for i, l := range lines {
		if i > 0 && (l.CP == nil || lines[0].CP == nil || abs(*l.CP-*lines[0].CP) > 30) {
			break
		}
		p, x := start, Idea{CP: l.CP, Mate: l.Mate, Line: []string{}}
		for j, uci := range l.Moves {
			m, err := p.ParseUCI(uci)
			if err != nil || j == 8 {
				break
			}
			if j == 0 {
				x.SAN, x.UCI = p.SAN(m), m.UCI()
			}
			x.Line = append(x.Line, p.SAN(m))
			p, _ = p.Play(m)
		}
		if x.SAN != "" {
			out = append(out, x)
		}
	}
	return out
}

func abs(n int) int { return max(n, -n) }

// SideView is one color on the page.
type SideView struct {
	Side     string    `json:"side"`
	Games    int       `json:"games"` // his games with this color
	Cards    int       `json:"cards"` // positions with an answer to know
	Due      int       `json:"due"`   // to repeat now
	New      int       `json:"new"`   // never asked
	Coverage []float64 `json:"coverage"`
	Gaps     []Gap     `json:"gaps"`
}

// StudyView is one study on the page.
type StudyView struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	URL       string     `json:"url"`
	UpdatedAt time.Time  `json:"updatedAt"`
	Choice    string     `json:"choice"`
	Chapters  []*Chapter `json:"chapters"`
}

// Overview is the page of the repertoire.
type Overview struct {
	Studies []StudyView         `json:"studies"`
	Sync    store.StudySync     `json:"sync"`
	Sides   map[string]SideView `json:"sides"`
	Sample  popular.Sample      `json:"sample"`
	Tried   int                 `json:"triedToday"`
	Solved  int                 `json:"solvedToday"`
}

// Overview reads everything for the page.
func (s *Service) Overview(ctx context.Context) (o Overview, err error) {
	b, err := s.load(ctx)
	if err != nil {
		return o, err
	}
	met, err := s.own(ctx)
	if err != nil {
		return o, err
	}
	if o.Sample, err = popular.About(); err != nil {
		return o, err
	}
	if o.Sync, err = s.Store.StudySync(ctx); err != nil {
		return o, err
	}
	o.Studies, o.Sides = []StudyView{}, map[string]SideView{}
	for _, x := range b.studies {
		v := StudyView{ID: x.ID, Name: x.Name, URL: "https://lichess.org/study/" + x.ID, UpdatedAt: x.UpdatedAt, Chapters: b.chapters[x.ID]}
		if x.Choice != nil {
			v.Choice = *x.Choice
		}
		o.Studies = append(o.Studies, v)
	}
	for _, side := range sides {
		book := b.bySide[side]
		v := SideView{Side: side, Games: met.count[side]}
		v.Gaps, v.Coverage = book.Gaps(met.bySide[side])
		var keys []string
		for _, g := range v.Gaps {
			keys = append(keys, g.key)
		}
		found, err := s.Store.Ideas(ctx, keys)
		if err != nil {
			return o, err
		}
		for i, g := range v.Gaps {
			if x, ok := found[g.key]; ok {
				if err := json.Unmarshal(x.Ideas, &v.Gaps[i].Ideas); err != nil {
					return o, err
				}
			}
		}
		states, err := s.states(ctx, book)
		if err != nil {
			return o, err
		}
		for _, st := range states {
			v.Cards++
			switch {
			case st.fresh:
				v.New++
			case st.due:
				v.Due++
			}
		}
		o.Sides[side] = v
	}
	now := s.today()
	o.Tried, o.Solved, err = s.Store.LineTries(ctx, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.Zone))
	return o, err
}

// state is how well he knows one card.
type state struct {
	card  store.LineCard
	fresh bool // never asked, or his move changed since
	due   bool // to repeat today
}

func (s *Service) states(ctx context.Context, b *Book) (map[string]state, error) {
	cards, err := s.Store.LineCards(ctx, b.Side)
	if err != nil {
		return nil, err
	}
	today := s.today().Format(time.DateOnly)
	out := map[string]state{}
	for _, n := range b.Cards() {
		c, ok := cards[n.Key]
		known := false
		for _, a := range n.Answers() {
			known = known || a.UCI == c.Move
		}
		if !ok || !known {
			out[n.Key] = state{fresh: true}
			continue
		}
		out[n.Key] = state{card: c, due: c.DueOn.Format(time.DateOnly) <= today}
	}
	return out, nil
}

// DrillStep is a half-move of a drill.
type DrillStep struct {
	Step
	// Ask is set where he has to find the move; the others play by themselves.
	Ask      bool         `json:"ask"`
	Position string       `json:"position,omitempty"`
	Note     string       `json:"note,omitempty"`
	Marks    []chess.Mark `json:"marks,omitempty"`
	// Also are other moves of his studies here: right as well.
	Also []string `json:"also,omitempty"`
}

// Drill is a line to play from memory.
type Drill struct {
	Side    string      `json:"side"`
	Name    string      `json:"name"`
	Opening string      `json:"opening,omitempty"`
	URL     string      `json:"url"`
	Moves   []DrillStep `json:"moves"`
}

const (
	drillLines = 8
	drillCards = 24
)

// Drills picks the lines to play now: the ones with moves that are due, then
// the ones with new moves, and the common ones first. When nothing is due it
// takes the ones that are due next, so that he can always practise.
func (s *Service) Drills(ctx context.Context, only string) (drills []Drill, err error) {
	b, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	met, err := s.own(ctx)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		side   string
		line   []Step
		states map[string]state
		chance float64
	}
	var all []candidate
	for _, side := range sides {
		if only != "" && only != side {
			continue
		}
		book := b.bySide[side]
		states, err := s.states(ctx, book)
		if err != nil {
			return nil, err
		}
		for _, l := range book.Lines() {
			all = append(all, candidate{side, l, states, chance(l, met.bySide[side])})
		}
	}
	wanted := func(st state, any bool) bool { return st.fresh || st.due || any }
	taken := map[string]bool{}
	drills = []Drill{}
	asked := 0
	pick := func(any bool) {
		for len(drills) < drillLines && asked < drillCards {
			best, score := -1, 0.0
			for i, c := range all {
				x := 0.0
				for _, st := range c.line {
					if !st.Mine || taken[c.side+st.node.Key] {
						continue
					}
					switch v := c.states[st.node.Key]; {
					case v.due && v.card.Stage == 0:
						x += 1000 // missed the last time
					case v.due:
						x += 100
					case v.fresh:
						x++
					case any:
						x += 1 / (1 + max(0, v.card.DueOn.Sub(s.Now()).Hours()/24))
					}
				}
				if x > 0 {
					x += c.chance / 2
				}
				if x > score {
					best, score = i, x
				}
			}
			if best < 0 {
				return
			}
			c := all[best]
			d := Drill{Side: c.side, Opening: openingOf(c.line)}
			on := false
			for _, st := range c.line {
				x := DrillStep{Step: st, Note: st.move.Note, Marks: st.move.Marks}
				if st.Mine {
					id := c.side + st.node.Key
					// From the first move that he should repeat, he plays all of them.
					on = on || !taken[id] && wanted(c.states[st.node.Key], any)
					x.Ask, x.Position = on, st.node.Key
					if on && !taken[id] {
						taken[id] = true
						asked++
					}
					for _, a := range st.node.Answers() {
						if a.UCI != st.UCI {
							x.Also = append(x.Also, a.UCI)
						}
					}
				}
				d.Name, d.URL = st.move.Chapter.Name, st.move.Chapter.URL
				d.Moves = append(d.Moves, x)
			}
			drills = append(drills, d)
		}
	}
	pick(false)
	if len(drills) == 0 {
		pick(true)
	}
	return drills, nil
}

// chance is how likely the opponents choose the moves of a line.
func chance(l []Step, met Met) float64 {
	c := 1.0
	for _, st := range l {
		if st.Mine {
			continue
		}
		part := 0.001
		for _, r := range replies(&st.node.Pos, met) {
			if r.uci == st.UCI {
				part = max(part, r.chance)
			}
		}
		c *= part
	}
	return c
}

func openingOf(l []Step) string {
	var line []string
	for _, st := range l {
		line = append(line, st.SAN)
	}
	return nameOf(line)
}

// days until a line comes back after 1, 2, 3... right answers in a row. A
// miss comes back tomorrow, and once more in the same practice.
var days = []int{3, 7, 21, 60, 180}

// Try stores one answer. Only a due or a new move goes on in its repetition:
// a move that he plays on the way to a different one changes nothing, unless
// he misses it.
func (s *Service) Try(ctx context.Context, side, position string, solved bool) error {
	b, err := s.load(ctx)
	if err != nil {
		return err
	}
	book := b.bySide[side]
	if book == nil {
		return store.ErrNotFound
	}
	states, err := s.states(ctx, book)
	if err != nil {
		return err
	}
	st, ok := states[position]
	if !ok {
		return store.ErrNotFound
	}
	c := st.card
	if st.fresh {
		c = store.LineCard{Position: position}
	}
	c.Move = book.nodes[position].Answers()[0].UCI
	switch {
	case !solved:
		c.Stage, c.DueOn = 0, s.today().AddDate(0, 0, 1)
	case st.fresh || st.due:
		c.DueOn = s.today().AddDate(0, 0, days[min(c.Stage, len(days)-1)])
		c.Stage++
	}
	return s.Store.SaveLineTry(ctx, side, c, solved)
}

// Follow finds where a game of his left the studies; nil without a study for
// its color.
func (s *Service) Follow(ctx context.Context, side, pgn string, played time.Time) (*Trace, error) {
	b, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	book := b.bySide[side]
	if book == nil || book.Empty() {
		return nil, nil
	}
	g, err := chess.ParsePGN(pgn)
	if err != nil {
		return nil, nil // nothing to follow
	}
	return book.Follow(Moves(g), played), nil
}

// Choose sets the color of a study: white, black, off, or empty for the names.
func (s *Service) Choose(ctx context.Context, id, choice string) error {
	var c *string
	if choice != "" {
		c = &choice
	}
	if err := s.Store.ChooseStudy(ctx, id, c); err != nil {
		return err
	}
	s.forget()
	return nil
}
