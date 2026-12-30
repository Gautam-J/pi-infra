package repertoire

import (
	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/openings"
	"github.com/Gautam-J/chess-review/internal/popular"
)

// Gap is a reply that his studies have no answer to.
type Gap struct {
	Line  []string `json:"line"` // from the first move to the reply
	Reply string   `json:"reply"`
	Last  string   `json:"last"` // the reply in UCI
	FEN   string   `json:"fen"`  // after the reply
	// Share is the part of his games with this color that will come here, in
	// percent, when he plays his studies.
	Share float64 `json:"share"`
	// Common is how many players near his rating choose this reply, in percent
	// of the games in the position; 0 is too rare to count, nil a small sample.
	Common *float64 `json:"common"`
	// Met counts his own games with it.
	Met    int   `json:"met"`
	Points *int  `json:"points"` // his share of the points in them, in percent
	GameID int64 `json:"gameId,omitempty"`
	// Written says that the study has the reply, but no answer to it.
	Written bool `json:"written"`
	// Stops says that the study has no reply at all in this position.
	Stops   bool   `json:"stops"`
	Opening string `json:"opening,omitempty"`
	Chapter string `json:"chapter"`
	URL     string `json:"url"`
	Ideas   []Idea `json:"ideas"`
	key     string
}

// Idea is a move that the engine likes in a gap.
type Idea struct {
	SAN  string   `json:"san"`
	UCI  string   `json:"uci"`
	CP   *int     `json:"cp,omitempty"` // from White's side
	Mate *int     `json:"mate,omitempty"`
	Line []string `json:"line"`
}

const (
	// weight is how many games the sample of other players counts for: his
	// own games speak up as they come.
	weight = 30.0
	// rare is the share, in percent, under which a gap is not worth a line.
	rare = 0.7
	most = 30
	// Turns is how many of his moves the coverage looks at.
	turns = 8
)

// reply is one move of an opponent, and the chance of it in percent/100.
type reply struct {
	uci    string
	chance float64
	common *float64
	seen   *Seen
}

// replies joins the sample and his own games in a position.
func replies(p *chess.Position, met Met) []reply {
	key := p.Key()
	total, sample := popular.Replies(p)
	mine := float64(met.total(key))
	w := weight
	if total == 0 {
		w = 0
	}
	if w+mine == 0 {
		return nil
	}
	var out []reply
	done := map[string]bool{}
	for _, r := range sample {
		part := float64(r.Games) / float64(total)
		percent := 100 * part
		seen := met[key][r.UCI]
		n := 0.0
		if seen != nil {
			n = float64(seen.Games)
		}
		done[r.UCI] = true
		out = append(out, reply{uci: r.UCI, chance: (w*part + n) / (w + mine), common: &percent, seen: seen})
	}
	for uci, seen := range met[key] {
		if !done[uci] {
			r := reply{uci: uci, chance: float64(seen.Games) / (w + mine), seen: seen}
			if total > 0 { // the sample leaves out what is too rare
				r.common = new(float64)
			}
			out = append(out, r)
		}
	}
	return out
}

// Gaps returns what the book has no answer to, the most common first, and
// for each of his first moves the share of games where the book still has
// his move, in percent.
func (b *Book) Gaps(met Met) (gaps []Gap, coverage []float64) {
	coverage = make([]float64, turns)
	gaps = []Gap{}
	first := b.start()
	if first == nil {
		return gaps, coverage
	}
	found := map[string]int{}
	var walk func(n *Node, reach float64, line []string, turn int, on map[string]bool)
	walk = func(n *Node, reach float64, line []string, turn int, on map[string]bool) {
		if on[n.Key] || reach*100 < rare/4 {
			return
		}
		on[n.Key] = true
		defer delete(on, n.Key)
		if n.Mine {
			answers := n.Answers()
			if len(answers) == 0 {
				return
			}
			if turn < turns {
				coverage[turn] += 100 * reach
			}
			for _, m := range answers {
				if next := b.nodes[m.to]; next != nil {
					walk(next, reach/float64(len(answers)), extend(line, m.SAN), turn+1, on)
				}
			}
			return
		}
		for _, r := range replies(&n.Pos, met) {
			m, err := n.Pos.ParseUCI(r.uci)
			if err != nil {
				continue
			}
			after, _ := n.Pos.Play(m)
			share := reach * r.chance
			san := n.Pos.SAN(m)
			next := b.nodes[after.Key()]
			if next != nil && len(next.Answers()) > 0 {
				walk(next, share, extend(line, san), turn, on)
				continue
			}
			if len(after.LegalMoves()) == 0 {
				continue
			}
			key := after.Key()
			if i, ok := found[key]; ok { // the same position by a different order
				gaps[i].Share += 100 * share
				continue
			}
			g := Gap{Line: extend(line, san), Reply: san, Last: r.uci, FEN: after.FEN(), Share: 100 * share, Common: r.common,
				Written: n.find(r.uci) != nil, Stops: len(n.Moves) == 0, Chapter: n.Chapter.Name, URL: n.Chapter.URL, Ideas: []Idea{}, key: key}
			if r.seen != nil {
				g.Met, g.GameID = r.seen.Games, r.seen.Last
				points := int((100*float64(r.seen.Wins)+50*float64(r.seen.Draws))/float64(r.seen.Games) + 0.5)
				g.Points = &points
			}
			g.Opening = nameOf(g.Line)
			found[key] = len(gaps)
			gaps = append(gaps, g)
		}
	}
	walk(first, 1, nil, 0, map[string]bool{})
	sortGaps(gaps)
	for i, g := range gaps {
		if i == most || g.Share < rare {
			gaps = gaps[:i]
			break
		}
	}
	return gaps, coverage
}

func extend(line []string, san string) []string { return append(line[:len(line):len(line)], san) }

// nameOf returns the last opening name on a line.
func nameOf(line []string) string {
	p := chess.Start()
	name := ""
	for _, san := range line {
		m, err := p.ParseSAN(san)
		if err != nil {
			return name
		}
		p, _ = p.Play(m)
		if o, ok := openings.Find(&p); ok {
			name = o.Name
		}
	}
	return name
}
