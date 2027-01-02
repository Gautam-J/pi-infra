// Package insights turns his games and their stored reviews into figures and
// plain sentences. It only counts: it needs no engine, so nothing has to be
// reviewed again.
//
// The measure of most tables is the number of big mistakes (mistake, miss or
// blunder: 10 points of the win chance or more) in 100 moves. Only moves with
// something to lose count: no book moves, no forced ones, and none in a
// position with less than 10 points left, where no big mistake is possible.
package insights

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Phase is a part of a game with his accuracy in it.
type Phase struct {
	Name     string
	From, To int
	Accuracy *float64
}

// Move is one half-move. Win is his chance to win after it, in percent.
type Move struct {
	Ply     int
	Mine    bool
	SAN     string
	Label   string
	Loss    float64
	Win     float64
	SpentMS *int64
	ClockMS *int64
}

// Game is one finished game of his. Moves is empty without a review.
type Game struct {
	ID        int64
	Source    string
	PlayedAt  time.Time
	Color     string
	Outcome   string // win, draw, loss
	EndedBy   string
	Opponent  string
	Speed     string
	Rated     bool
	MyRating  *int // as the site gives it with the game: on Lichess from before it
	After     *int // after the game
	OppRating *int
	BaseMS    int64
	Opening   string
	Plies     int
	Reviewed  bool
	Accuracy  *float64
	Phases    []Phase
	Moves     []Move
}

// startWin is the chance of White before the first move (+0.15).
const startWin = 51.38

func (g *Game) winBefore(i int) float64 {
	if i > 0 {
		return g.Moves[i-1].Win
	}
	if g.Color == "white" {
		return startWin
	}
	return 100 - startWin
}

func big(label string) bool { return label == "mistake" || label == "miss" || label == "blunder" }

// Filter picks the games that count. An empty field picks all.
type Filter struct {
	Color  string
	Source string
	Last   int // the newest n games
}

// Score counts results.
type Score struct {
	Key    string `json:"key"`
	Games  int    `json:"games"`
	Wins   int    `json:"wins"`
	Draws  int    `json:"draws"`
	Losses int    `json:"losses"`
}

func (s *Score) add(outcome string) {
	s.Games++
	switch outcome {
	case "win":
		s.Wins++
	case "draw":
		s.Draws++
	default:
		s.Losses++
	}
}

// points is the share of the points, 0 to 1.
func (s Score) points() float64 {
	if s.Games == 0 {
		return 0
	}
	return (float64(s.Wins) + float64(s.Draws)/2) / float64(s.Games)
}

// Rate counts big mistakes among moves with something to lose.
type Rate struct {
	Key   string `json:"key"`
	Moves int    `json:"moves"`
	Big   int    `json:"big"`
}

func (r Rate) per100() float64 {
	if r.Moves == 0 {
		return 0
	}
	return 100 * float64(r.Big) / float64(r.Moves)
}

// Slip is a game where a won position was not won, or a lost one not lost.
type Slip struct {
	GameID   int64     `json:"gameId"`
	Opponent string    `json:"opponent"`
	PlayedAt time.Time `json:"playedAt"`
	Outcome  string    `json:"outcome"`
	EndedBy  string    `json:"endedBy"`
	Peak     float64   `json:"peak"` // his best, or worst, chance
	Ply      int       `json:"ply"`  // the move that let it slip, or 0
	SAN      string    `json:"san"`
}

// Advantage says what became of won and lost positions.
type Advantage struct {
	Won       int    `json:"won"`       // games where he stood at 80 or more after a move of his
	Converted int    `json:"converted"` // of these, games he won
	Slips     []Slip `json:"slips"`
	Lost      int    `json:"lost"`  // games where he stood at 20 or less
	Saved     int    `json:"saved"` // of these, games he did not lose
	Saves     []Slip `json:"saves"`
}

// Pair is hits out of tries.
type Pair struct {
	Hits  int `json:"hits"`
	Tries int `json:"tries"`
}

func (p Pair) share() float64 {
	if p.Tries == 0 {
		return 0
	}
	return float64(p.Hits) / float64(p.Tries)
}

// PhaseStat is one phase over all reviewed games.
type PhaseStat struct {
	Rate
	Accuracy *float64 `json:"accuracy"`
	Games    int      `json:"games"`
}

// Point is a game on a line over time.
type Point struct {
	GameID   int64     `json:"gameId"`
	PlayedAt time.Time `json:"playedAt"`
	Value    float64   `json:"value"`
	Outcome  string    `json:"outcome"`
}

// Line is a named line over time.
type Line struct {
	Key    string  `json:"key"` // the site
	Speed  string  `json:"speed"`
	Points []Point `json:"points"`
}

// Opening is an opening family with one color.
type Opening struct {
	Score
	Color    string   `json:"color"`
	Accuracy *float64 `json:"accuracy"` // of the opening phase
	Reviewed int      `json:"reviewed"`
}

// Ending is one way that games end.
type Ending struct {
	Key    string `json:"key"`
	Wins   int    `json:"wins"`
	Draws  int    `json:"draws"`
	Losses int    `json:"losses"`
}

// Report is everything that the screen shows.
type Report struct {
	Games    int       `json:"games"`
	Reviewed int       `json:"reviewed"`
	Total    Score     `json:"total"`
	Accuracy *float64  `json:"accuracy"`
	BigPer   *float64  `json:"bigPerGame"`
	Findings []Finding `json:"findings"`

	Now      []Rating  `json:"now"` // whatever the filter says
	Ratings  []Line    `json:"ratings"`
	Trend    []Point   `json:"trend"`
	Colors   []Score   `json:"colors"`
	Rivals   []Score   `json:"rivals"`
	Endings  []Ending  `json:"endings"`
	Openings []Opening `json:"openings"`

	Phases    []PhaseStat    `json:"phases"`
	Numbers   []Rate         `json:"numbers"`
	Pieces    []Rate         `json:"pieces"`
	Labels    map[string]int `json:"labels"`
	Advantage Advantage      `json:"advantage"`
	Gifts     Pair           `json:"gifts"`  // big mistakes of the opponent that he punished
	After     Rate           `json:"after"`  // his move right after a big mistake of his own
	Others    Rate           `json:"others"` // all his other moves
	Castled   []Score        `json:"castled"`

	Timed   int     `json:"timed"` // reviewed games with a clock
	Spent   []Rate  `json:"spent"`
	Trouble Rate    `json:"trouble"` // with less than a minute left
	Calm    Rate    `json:"calm"`
	Clock   []Mean  `json:"clock"` // seconds a move, by phase
	Session []Score `json:"session"`
	Hours   []Score `json:"hours"`
	Rebound Score   `json:"rebound"` // right after a loss in the same sitting
}

// Mean is a mean value with its count.
type Mean struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
	N     int     `json:"n"`
}

const (
	wonAt  = 80
	lostAt = 20
	// sitting is the longest break between the starts of two games that
	// still belong together.
	sitting = 90 * time.Minute
	trouble = 60 * 1000
)

type scores struct {
	keys []string
	m    map[string]*Score
}

func newScores(keys ...string) *scores {
	s := &scores{keys: keys, m: map[string]*Score{}}
	for _, k := range keys {
		s.m[k] = &Score{Key: k}
	}
	return s
}

func (s *scores) add(key, outcome string) { s.m[key].add(outcome) }

func (s *scores) list() []Score {
	out := []Score{}
	for _, k := range s.keys {
		out = append(out, *s.m[k])
	}
	return out
}

type rates struct {
	keys []string
	m    map[string]*Rate
}

func newRates(keys ...string) *rates {
	r := &rates{keys: keys, m: map[string]*Rate{}}
	for _, k := range keys {
		r.m[k] = &Rate{Key: k}
	}
	return r
}

func (r *rates) add(key string, isBig bool) { r.m[key].add(isBig) }

func (r *Rate) add(isBig bool) {
	r.Moves++
	if isBig {
		r.Big++
	}
}

func (r *rates) list() []Rate {
	out := []Rate{}
	for _, k := range r.keys {
		out = append(out, *r.m[k])
	}
	return out
}

func bucket(v float64, limits []float64, keys []string) string {
	for i, l := range limits {
		if v < l {
			return keys[i]
		}
	}
	return keys[len(limits)]
}

var pieces = map[byte]string{'K': "king", 'Q': "queen", 'R': "rook", 'B': "bishop", 'N': "knight", 'O': "king"}

func pieceOf(san string) string {
	if p, ok := pieces[san[0]]; ok {
		return p
	}
	return "pawn"
}

// Compute counts everything. games must be in the order they were played.
func Compute(all []*Game, f Filter, zone *time.Location) *Report {
	// The place in a sitting depends on all games, whatever the filter says.
	place, afterLoss := sittings(all)
	var games []*Game
	for _, g := range all {
		if (f.Color == "" || g.Color == f.Color) && (f.Source == "" || g.Source == f.Source) {
			games = append(games, g)
		}
	}
	if f.Last > 0 && len(games) > f.Last {
		games = games[len(games)-f.Last:]
	}

	r := &Report{Games: len(games), Labels: map[string]int{}, Trend: []Point{}, Rebound: Score{Key: "rebound"},
		Total: Score{Key: "total"}, Trouble: Rate{Key: "trouble"}, Calm: Rate{Key: "calm"}, After: Rate{Key: "after"}, Others: Rate{Key: "others"}}
	r.Advantage.Slips, r.Advantage.Saves = []Slip{}, []Slip{}
	colors := newScores("white", "black")
	rivals := newScores("stronger", "even", "weaker")
	session := newScores("1", "2", "3", "4+")
	hours := newScores("night", "morning", "afternoon", "evening")
	castled := newScores("early", "late", "never")
	phases := newRates("opening", "middlegame", "endgame")
	numbers := newRates("1-10", "11-20", "21-30", "31-40", "41+")
	pieceRates := newRates("pawn", "knight", "bishop", "rook", "queen", "king")
	spent := newRates("under 5s", "5-15s", "15-30s", "30-60s", "over 1m")
	ratings := map[string]*Line{}
	endings := map[string]*Ending{}
	openings := map[string]*Opening{}
	openingAcc := map[string][]float64{}
	phaseAcc := map[string][]float64{}
	clock := map[string][]float64{}
	var accuracy []float64
	bigAll := 0

	for _, g := range games {
		r.Total.add(g.Outcome)
		colors.add(g.Color, g.Outcome)
		if g.MyRating != nil {
			if key, speed := ratedLine(g); key != "" && g.After != nil {
				l := ratings[key]
				if l == nil {
					l = &Line{Key: g.Source, Speed: speed}
					ratings[key] = l
				}
				l.Points = append(l.Points, Point{g.ID, g.PlayedAt, float64(*g.After), g.Outcome})
			}
			if g.OppRating != nil {
				rivals.add(bucket(float64(*g.MyRating-*g.OppRating), []float64{-49, 50}, []string{"stronger", "even", "weaker"}), g.Outcome)
			}
		}
		session.add([]string{"1", "2", "3", "4+"}[min(place[g.ID], 4)-1], g.Outcome)
		if afterLoss[g.ID] {
			r.Rebound.add(g.Outcome)
		}
		hours.add(bucket(float64(g.PlayedAt.In(zone).Hour()), []float64{5, 12, 17}, []string{"night", "morning", "afternoon", "evening"}), g.Outcome)
		e := endings[g.EndedBy]
		if e == nil {
			e = &Ending{Key: g.EndedBy}
			endings[g.EndedBy] = e
		}
		switch g.Outcome {
		case "win":
			e.Wins++
		case "draw":
			e.Draws++
		default:
			e.Losses++
		}
		key := g.Color + "/" + g.Opening
		if g.Opening != "" {
			if openings[key] == nil {
				openings[key] = &Opening{Score: Score{Key: g.Opening}, Color: g.Color}
			}
			openings[key].add(g.Outcome)
		}

		if !g.Reviewed || len(g.Moves) == 0 {
			continue
		}
		r.Reviewed++
		if g.Accuracy != nil {
			accuracy = append(accuracy, *g.Accuracy)
			r.Trend = append(r.Trend, Point{g.ID, g.PlayedAt, *g.Accuracy, g.Outcome})
		}
		for _, p := range g.Phases {
			if p.Accuracy != nil {
				phaseAcc[p.Name] = append(phaseAcc[p.Name], *p.Accuracy)
				if p.Name == "opening" && g.Opening != "" {
					openingAcc[key] = append(openingAcc[key], *p.Accuracy)
				}
			}
		}
		advantage(&r.Advantage, g)
		castled.add(castling(g), g.Outcome)
		timed, slipped := false, false
		for i, m := range g.Moves {
			if !m.Mine {
				continue
			}
			r.Labels[m.Label]++
			isBig := big(m.Label)
			if isBig {
				bigAll++
			}
			if i > 0 && g.Moves[i-1].Loss >= 10 && m.Label != "forced" {
				r.Gifts.Tries++
				if m.Loss < 5 && m.Label != "miss" {
					r.Gifts.Hits++
				}
			}
			phase := phaseOf(g, m.Ply)
			if m.SpentMS != nil {
				timed = true
				clock[phase] = append(clock[phase], float64(*m.SpentMS)/1000)
			}
			was := slipped
			slipped = isBig
			if m.Label == "book" || m.Label == "forced" || g.winBefore(i) < 10 {
				continue
			}
			phases.add(phase, isBig)
			numbers.add(bucket(float64((m.Ply+1)/2), []float64{11, 21, 31, 41}, []string{"1-10", "11-20", "21-30", "31-40", "41+"}), isBig)
			pieceRates.add(pieceOf(m.SAN), isBig)
			if was {
				r.After.add(isBig)
			} else {
				r.Others.add(isBig)
			}
			if m.SpentMS != nil {
				spent.add(bucket(float64(*m.SpentMS)/1000, []float64{5, 15, 30, 60}, []string{"under 5s", "5-15s", "15-30s", "30-60s", "over 1m"}), isBig)
			}
			// What was left when he started to think.
			if m.ClockMS != nil && m.SpentMS != nil && g.BaseMS >= 3*trouble {
				if *m.ClockMS+*m.SpentMS < trouble {
					r.Trouble.add(isBig)
				} else {
					r.Calm.add(isBig)
				}
			}
		}
		if timed {
			r.Timed++
		}
	}

	r.Accuracy = mean(accuracy)
	if r.Reviewed > 0 {
		v := round1(float64(bigAll) / float64(r.Reviewed))
		r.BigPer = &v
	}
	r.Ratings = []Line{}
	for _, l := range ratings {
		r.Ratings = append(r.Ratings, *l)
	}
	sort.Slice(r.Ratings, func(i, j int) bool {
		a, b := r.Ratings[i], r.Ratings[j]
		if a.Key != b.Key {
			return a.Key < b.Key
		}
		return slices.Index(speeds, a.Speed) < slices.Index(speeds, b.Speed)
	})
	r.Colors, r.Rivals, r.Session, r.Hours, r.Castled = colors.list(), rivals.list(), session.list(), hours.list(), castled.list()
	r.Endings = []Ending{}
	for _, e := range endings {
		r.Endings = append(r.Endings, *e)
	}
	sort.Slice(r.Endings, func(i, j int) bool {
		a, b := r.Endings[i], r.Endings[j]
		if x, y := a.Wins+a.Draws+a.Losses, b.Wins+b.Draws+b.Losses; x != y {
			return x > y
		}
		return a.Key < b.Key
	})
	r.Openings = []Opening{}
	for k, o := range openings {
		o.Accuracy, o.Reviewed = mean(openingAcc[k]), len(openingAcc[k])
		r.Openings = append(r.Openings, *o)
	}
	sort.Slice(r.Openings, func(i, j int) bool {
		a, b := r.Openings[i], r.Openings[j]
		if a.Games != b.Games {
			return a.Games > b.Games
		}
		return a.Color+a.Key < b.Color+b.Key
	})
	r.Phases, r.Clock = []PhaseStat{}, []Mean{}
	for _, p := range phases.list() {
		r.Phases = append(r.Phases, PhaseStat{Rate: p, Accuracy: mean(phaseAcc[p.Key]), Games: len(phaseAcc[p.Key])})
		if v := mean(clock[p.Key]); v != nil {
			r.Clock = append(r.Clock, Mean{p.Key, *v, len(clock[p.Key])})
		}
	}
	r.Numbers, r.Pieces, r.Spent = numbers.list(), pieceRates.list(), spent.list()
	newest := func(l []Slip) {
		sort.SliceStable(l, func(i, j int) bool { return l[i].PlayedAt.After(l[j].PlayedAt) })
	}
	newest(r.Advantage.Slips)
	newest(r.Advantage.Saves)
	r.Findings = find(r)
	return r
}

// sittings returns the place of each game in its sitting, from 1, and which
// games came right after a loss in the same sitting.
func sittings(all []*Game) (place map[int64]int, afterLoss map[int64]bool) {
	place, afterLoss = map[int64]int{}, map[int64]bool{}
	for i, g := range all {
		place[g.ID] = 1
		if i > 0 && g.PlayedAt.Sub(all[i-1].PlayedAt) <= sitting {
			place[g.ID] = place[all[i-1].ID] + 1
			afterLoss[g.ID] = all[i-1].Outcome == "loss"
		}
	}
	return place, afterLoss
}

func phaseOf(g *Game, ply int) string {
	for _, p := range g.Phases {
		if ply >= p.From && ply <= p.To {
			return p.Name
		}
	}
	return "middlegame"
}

func castling(g *Game) string {
	for _, m := range g.Moves {
		if m.Mine && strings.HasPrefix(m.SAN, "O-O") {
			if (m.Ply+1)/2 <= 10 {
				return "early"
			}
			return "late"
		}
	}
	return "never"
}

func advantage(a *Advantage, g *Game) {
	peak, low := 0.0, 100.0
	peakAt, lowAt := -1, -1
	for i, m := range g.Moves {
		if !m.Mine {
			continue
		}
		// After his own move: a chance that he did not take is no won position.
		if m.Win > peak {
			peak = m.Win
		}
		if peakAt < 0 && m.Win >= wonAt && i < len(g.Moves)-1 {
			peakAt = i
		}
		if m.Win < low {
			low = m.Win
		}
		if lowAt < 0 && m.Win <= lostAt {
			lowAt = i
		}
	}
	slip := func(from int, mine bool, best float64) Slip {
		s := Slip{GameID: g.ID, Opponent: g.Opponent, PlayedAt: g.PlayedAt, Outcome: g.Outcome, EndedBy: g.EndedBy, Peak: round1(best)}
		loss := 5.0
		for _, m := range g.Moves[from:] {
			if m.Mine == mine && m.Loss > loss {
				loss, s.Ply, s.SAN = m.Loss, m.Ply, m.SAN
			}
		}
		return s
	}
	// A win counts as won even when the last move was the first at 80.
	if peakAt < 0 && g.Outcome == "win" && peak >= wonAt {
		peakAt = 0
	}
	if peakAt >= 0 {
		a.Won++
		if g.Outcome == "win" {
			a.Converted++
		} else {
			a.Slips = append(a.Slips, slip(peakAt, true, peak))
		}
	}
	if lowAt >= 0 {
		a.Lost++
		if g.Outcome != "loss" {
			a.Saved++
			a.Saves = append(a.Saves, slip(lowAt, false, low))
		}
	}
}

func mean(v []float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	m := round1(sum / float64(len(v)))
	return &m
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
