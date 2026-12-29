package insights

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// SideNotes are the figures of one side in one game.
type SideNotes struct {
	// ACPL is the mean loss of a move in centipawns, as Lichess counts it.
	ACPL *float64 `json:"acpl"`
	// Ahead is the share of the game with a chance of 60 or more, in percent.
	Ahead    float64 `json:"ahead"`
	Peak     float64 `json:"peak"`
	PeakPly  int     `json:"peakPly"`
	Gifts    Pair    `json:"gifts"`    // big mistakes of the other side that this one punished
	Accurate float64 `json:"accurate"` // share of moves that lose less than 2 points
	AvgMS    *int64  `json:"avgMs"`
	Longest  *int64  `json:"longestMs"`
	LongPly  int     `json:"longestPly"`
}

// Notes is the deeper look at one game.
type Notes struct {
	Story   []string  `json:"story"`
	White   SideNotes `json:"white"`
	Black   SideNotes `json:"black"`
	Moments []int     `json:"moments"` // the plies of the biggest swings, in order
}

// GameMove is a half-move of one game, from White's side.
type GameMove struct {
	Ply     int
	White   bool
	SAN     string
	Label   string
	Loss    float64
	Win     float64 // White's chance after the move
	CP      *int
	Mate    *int
	SpentMS *int64
}

// GameInfo is what the story needs besides the moves.
type GameInfo struct {
	WhiteName, BlackName string // "You" for him
	Result, EndedBy      string
	Phases               []Phase
	Turning              int
	BlackFirst           bool
}

func (m GameMove) cp() int {
	switch {
	case m.Mate != nil && *m.Mate == 0:
		if m.Win > 50 {
			return 1000
		}
		return -1000
	case m.Mate != nil && *m.Mate > 0:
		return 1000
	case m.Mate != nil:
		return -1000
	case m.CP != nil:
		return max(-1000, min(1000, *m.CP))
	}
	return 0
}

// Look counts one game and tells its story. moves must all be reviewed.
func Look(moves []GameMove, info GameInfo) *Notes {
	n := &Notes{Story: []string{}, Moments: []int{}}
	if len(moves) == 0 {
		return n
	}
	for _, white := range []bool{true, false} {
		s := &n.White
		if !white {
			s = &n.Black
		}
		own := func(w float64) float64 {
			if white {
				return w
			}
			return 100 - w
		}
		var loss, count, accurate, ahead float64
		var spent, timed int64
		before := 15
		for i, m := range moves {
			if w := own(m.Win); w >= 60 {
				ahead++
			}
			if w := own(m.Win); w > s.Peak {
				s.Peak, s.PeakPly = round1(w), m.Ply
			}
			if m.White == white {
				d := before - m.cp()
				if !white {
					d = -d
				}
				if m.Mate == nil || *m.Mate != 0 { // no evaluation after the mating move
					loss += float64(max(0, d))
					count++
				}
				if m.Loss < 2 {
					accurate++
				}
				if i > 0 && moves[i-1].Loss >= 10 && m.Label != "forced" {
					s.Gifts.Tries++
					if m.Loss < 5 && m.Label != "miss" {
						s.Gifts.Hits++
					}
				}
				if m.SpentMS != nil {
					spent += *m.SpentMS
					timed++
					if s.Longest == nil || *m.SpentMS > *s.Longest {
						s.Longest, s.LongPly = moves[i].SpentMS, m.Ply
					}
				}
			}
			before = m.cp()
		}
		own100 := 0.0
		for _, m := range moves {
			if m.White == white {
				own100++
			}
		}
		if count > 0 {
			v := math.Round(loss / count)
			s.ACPL = &v
		}
		if own100 > 0 {
			s.Accurate = math.Round(100 * accurate / own100)
		}
		s.Ahead = math.Round(100 * ahead / float64(len(moves)))
		if timed > 0 {
			v := spent / timed
			s.AvgMS = &v
		}
	}

	swings := append([]GameMove{}, moves...)
	sort.SliceStable(swings, func(i, j int) bool { return swings[i].Loss > swings[j].Loss })
	for _, m := range swings {
		if len(n.Moments) == 5 || m.Loss < 10 {
			break
		}
		n.Moments = append(n.Moments, m.Ply)
	}
	sort.Ints(n.Moments)
	n.Story = story(moves, info)
	return n
}

// story tells the game in a few sentences: the opening, the times the lead
// changed hands, the move that decided it, and the end.
func story(moves []GameMove, info GameInfo) []string {
	name := func(white bool) string {
		if white {
			return info.WhiteName
		}
		return info.BlackName
	}
	number := func(m GameMove) string {
		i := m.Ply - 1
		if info.BlackFirst {
			i++
		}
		if i%2 == 0 {
			return fmt.Sprintf("%d. %s", i/2+1, m.SAN)
		}
		return fmt.Sprintf("%d... %s", i/2+1, m.SAN)
	}
	var out []string

	// Out of the opening.
	end := min(len(moves), 20)
	for _, p := range info.Phases {
		if p.Name == "opening" {
			end = min(len(moves), p.To)
		}
	}
	w := moves[end-1].Win
	moveNo := (end + 1) / 2
	switch {
	case w >= 45 && w <= 55:
		out = append(out, fmt.Sprintf("The opening was level at move %d.", moveNo))
	default:
		white := w > 50
		how := "a little better"
		if d := math.Abs(w - 50); d >= 30 {
			how = "already winning"
		} else if d >= 12 {
			how = "clearly better"
		}
		out = append(out, fmt.Sprintf("%s came out of the opening %s, at move %d.", name(white), how, moveNo))
	}

	// How often the lead changed hands: a side leads from 65 on.
	leader, changes := 0, 0
	for _, m := range moves {
		now := leader
		if m.Win >= 65 {
			now = 1
		} else if m.Win <= 35 {
			now = -1
		}
		if now != leader {
			if leader != 0 {
				changes++
			}
			leader = now
		}
	}
	switch {
	case changes == 1:
		out = append(out, "The lead changed hands once.")
	case changes > 1:
		out = append(out, fmt.Sprintf("The lead changed hands %d times.", changes))
	}

	if info.Turning > 0 && info.Turning <= len(moves) {
		m := moves[info.Turning-1]
		by := name(m.White)
		if by == "You" {
			by = "your"
		} else {
			by += "'s"
		}
		was, is := 50.0, m.Win
		if info.Turning > 1 {
			was = moves[info.Turning-2].Win
		}
		if !m.White {
			was, is = 100-was, 100-is
		}
		out = append(out, fmt.Sprintf("The move that decided it was %s %s: the chance to win went from %.0f%% to %.0f%%.", by, number(m), was, is))
	}

	last := moves[len(moves)-1].Win
	switch info.Result {
	case "1-0", "0-1":
		white := info.Result == "1-0"
		how := map[string]string{"mate": "by checkmate", "resign": "by resignation", "time": "on time", "abandoned": "because the other side left"}[info.EndedBy]
		s := strings.TrimSpace(fmt.Sprintf("%s won %s", name(white), how))
		if (white && last < 40) || (!white && last > 60) {
			other := name(!white)
			if other == "You" {
				other = "you"
			}
			s += ", although " + other + " stood better at the end"
		}
		out = append(out, s+".")
	case "1/2-1/2":
		how := map[string]string{"stalemate": "by stalemate"}[info.EndedBy]
		s := strings.TrimSpace("It ended in a draw "+how) + "."
		before := last
		if len(moves) > 1 {
			before = moves[len(moves)-2].Win
		}
		if before >= 75 || before <= 25 {
			white := before > 50
			who := name(white)
			if who == "You" {
				who = "you"
			}
			s = strings.TrimSuffix(s, ".") + ", with " + who + " winning until then."
		}
		out = append(out, s)
	}
	return out
}
