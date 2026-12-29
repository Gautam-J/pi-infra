package insights

import (
	"fmt"
	"math"
	"sort"
)

// Finding is one thing that the figures say, in words. Rests names the games
// or moves behind it.
type Finding struct {
	Key   string `json:"key"`
	Good  bool   `json:"good"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Rests string `json:"rests"`
	// Theme leads to practice, View to the part of the screen with the figures.
	Theme  string `json:"theme,omitempty"`
	View   string `json:"view"`
	weight float64
}

// clear reports whether the share a of n differs from the share b of m by
// more than chance explains (about 19 in 20, a test of two proportions).
func clear(a, n, b, m int) bool {
	if n < 8 || m < 8 {
		return false
	}
	pa, pb := float64(a)/float64(n), float64(b)/float64(m)
	p := float64(a+b) / float64(n+m)
	se := math.Sqrt(p * (1 - p) * (1/float64(n) + 1/float64(m)))
	return se > 0 && math.Abs(pa-pb)/se >= 1.96
}

func pct(v float64) string { return fmt.Sprintf("%.0f%%", 100*v) }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

var phaseWords = map[string]string{"opening": "the opening", "middlegame": "the middlegame", "endgame": "the endgame"}

// find writes the findings, the ones that cost him most first. At most five,
// with one good one among them where the figures have one.
func find(r *Report) []Finding {
	var out []Finding
	add := func(f Finding) { out = append(out, f) }
	reviewed := plural(r.Reviewed, "reviewed game", "reviewed games")

	if a := r.Advantage; a.Won >= 8 {
		lost := a.Won - a.Converted
		share := float64(a.Converted) / float64(a.Won)
		stale, late := 0, 0
		for _, s := range a.Slips {
			switch s.EndedBy {
			case "stalemate":
				stale++
			case "time":
				late++
			}
		}
		f := Finding{Key: "convert", View: "moves", Rests: reviewed}
		if share < 0.8 {
			f.Title = "Winning positions slip away"
			f.Text = fmt.Sprintf("You were clearly winning in %d games and won %d of them.", a.Won, a.Converted)
			switch {
			case stale >= 2 && stale >= late:
				f.Text += fmt.Sprintf(" %d of the others ended in stalemate. Before a quiet move, check that their king can still move.", stale)
			case late >= 2:
				f.Text += fmt.Sprintf(" You lost %d of the others on the clock. When you are ahead, play simple moves faster.", late)
			default:
				f.Text += " When you are ahead, trade pieces and look at every check they have."
			}
			f.weight = 3 * float64(lost)
		} else {
			f.Good, f.Title = true, "You finish what you start"
			f.Text = fmt.Sprintf("You were clearly winning in %d games and won %d of them.", a.Won, a.Converted)
			f.weight = 10 * share
		}
		add(f)
	}
	if a := r.Advantage; a.Lost >= 8 && float64(a.Saved)/float64(a.Lost) >= 0.25 {
		add(Finding{Key: "save", Good: true, View: "moves", Rests: reviewed, Title: "You are hard to finish off",
			Text:   fmt.Sprintf("You were clearly losing in %d games and still got something from %d. Playing on pays.", a.Lost, a.Saved),
			weight: 12 * float64(a.Saved) / float64(a.Lost)})
	}

	for _, e := range r.Endings {
		if e.Key == "time" && e.Losses >= 3 && float64(e.Losses) >= 0.1*float64(r.Total.Losses) {
			add(Finding{Key: "flag", View: "time", Rests: plural(r.Total.Losses, "loss", "losses"), Title: "The clock beats you",
				Text:   fmt.Sprintf("%d of your %d losses came on time.", e.Losses, r.Total.Losses),
				weight: 2 * float64(e.Losses)})
		}
		if e.Key == "stalemate" && e.Draws >= 3 {
			won := 0
			for _, s := range r.Advantage.Slips {
				if s.EndedBy == "stalemate" {
					won++
				}
			}
			text := fmt.Sprintf("%d of your games ended in stalemate.", e.Draws)
			if won > 0 {
				text += fmt.Sprintf(" In at least %d of them you were winning. Learn the mates with king and queen, and king and rook.", won)
			}
			add(Finding{Key: "stalemate", View: "results", Rests: plural(r.Games, "game", "games"), Title: "Stalemate costs you points",
				Text: text, Theme: "queenEndgame", weight: 2 * float64(won)})
		}
	}

	// Of several groups, the one that stands out against the rest.
	worst := func(list []Rate) (best *Rate, rest Rate) {
		for i := range list {
			var o Rate
			for j := range list {
				if j != i {
					o.Moves += list[j].Moves
					o.Big += list[j].Big
				}
			}
			if list[i].Moves >= 40 && list[i].per100() > o.per100() && clear(list[i].Big, list[i].Moves, o.Big, o.Moves) &&
				(best == nil || list[i].per100() > best.per100()) {
				best, rest = &list[i], o
			}
		}
		return best, rest
	}
	extra := func(w *Rate, rest Rate) float64 { // big mistakes that the difference makes
		return float64(w.Moves) * (w.per100() - rest.per100()) / 100 / math.Max(1, float64(r.Reviewed)) * 30
	}
	var phases []Rate
	for _, p := range r.Phases {
		phases = append(phases, p.Rate)
	}
	if w, rest := worst(phases); w != nil {
		add(Finding{Key: "phase", View: "moves", Theme: w.Key, Rests: plural(w.Moves, "move", "moves"), Title: "Most goes wrong in " + phaseWords[w.Key],
			Text:   fmt.Sprintf("There you make %.0f big mistakes in 100 moves, against %.0f in the rest of the game.", w.per100(), rest.per100()),
			weight: extra(w, rest)})
	}
	if w, rest := worst(r.Pieces); w != nil {
		add(Finding{Key: "piece", View: "moves", Rests: plural(w.Moves, "move", "moves"), Title: "Watch your " + w.Key + " moves",
			Text:   fmt.Sprintf("%.0f in 100 of them are big mistakes, against %.0f for your other pieces.", w.per100(), rest.per100()),
			weight: extra(w, rest)})
	}
	if r.Gifts.Tries >= 20 {
		s := r.Gifts.share()
		f := Finding{Key: "gifts", View: "moves", Rests: plural(r.Gifts.Tries, "chance", "chances")}
		if s < 0.65 {
			f.Title = "Take what they give you"
			f.Text = fmt.Sprintf("Your opponent made a big mistake %d times, and you punished %s of them. After each move of theirs, ask what it left behind.", r.Gifts.Tries, pct(s))
			f.Theme = "hangingPiece"
			f.weight = 20 * (1 - s)
		} else {
			f.Good, f.Title = true, "You punish mistakes"
			f.Text = fmt.Sprintf("Your opponent made a big mistake %d times, and you punished %s of them.", r.Gifts.Tries, pct(s))
			f.weight = 9 * s
		}
		add(f)
	}
	if a, o := r.After, r.Others; a.Moves >= 30 && a.per100() > o.per100() && clear(a.Big, a.Moves, o.Big, o.Moves) {
		add(Finding{Key: "tilt", View: "moves", Rests: plural(a.Moves, "move", "moves"), Title: "One mistake brings the next",
			Text:   fmt.Sprintf("Right after a big mistake, the next move is one too in %s of cases. On other moves it is %s. Take ten seconds to look at the new position.", pct(a.per100()/100), pct(o.per100()/100)),
			weight: extra(&a, o)})
	}
	if t, c := r.Trouble, r.Calm; t.per100() > c.per100() && clear(t.Big, t.Moves, c.Big, c.Moves) {
		add(Finding{Key: "trouble", View: "time", Rests: plural(t.Moves, "move", "moves"), Title: "The last minute hurts",
			Text:   fmt.Sprintf("With less than a minute left you make %.0f big mistakes in 100 moves, against %.0f before.", t.per100(), c.per100()),
			weight: extra(&t, c) + 2})
	}
	if len(r.Spent) == 5 {
		fast := r.Spent[0]
		slow := Rate{Moves: r.Spent[1].Moves + r.Spent[2].Moves, Big: r.Spent[1].Big + r.Spent[2].Big}
		if fast.per100() > slow.per100() && clear(fast.Big, fast.Moves, slow.Big, slow.Moves) {
			add(Finding{Key: "fast", View: "time", Rests: plural(fast.Moves, "quick move", "quick moves"), Title: "Your quick moves cost you",
				Text:   fmt.Sprintf("Moves under 5 seconds go badly wrong %s of the time, against %s when you take 5 to 30.", pct(fast.per100()/100), pct(slow.per100()/100)),
				weight: extra(&fast, slow)})
		}
	}
	if w, b := r.Colors[0], r.Colors[1]; clear(w.Wins, w.Games, b.Wins, b.Games) {
		better, worse := w, b
		if b.points() > w.points() {
			better, worse = b, w
		}
		add(Finding{Key: "color", View: "results", Rests: plural(r.Games, "game", "games"), Title: "You score better with " + better.Key,
			Text:   fmt.Sprintf("You take %s of the points with %s and %s with %s. The openings with %s are the place to look.", pct(better.points()), better.Key, pct(worse.points()), worse.Key, worse.Key),
			weight: 25 * (better.points() - worse.points())})
	}
	if len(r.Session) == 4 {
		first := r.Session[0]
		late := Score{}
		for _, s := range r.Session[2:] {
			late.Games, late.Wins, late.Draws = late.Games+s.Games, late.Wins+s.Wins, late.Draws+s.Draws
		}
		if late.points() < first.points() && clear(late.Wins, late.Games, first.Wins, first.Games) {
			add(Finding{Key: "session", View: "time", Rests: plural(first.Games+late.Games, "game", "games"), Title: "Stop after two games",
				Text:   fmt.Sprintf("You take %s of the points in the first game of a sitting, and %s from the third on.", pct(first.points()), pct(late.points())),
				weight: 25 * (first.points() - late.points())})
		}
	}
	if n := len(r.Trend); n >= 20 {
		half := n / 2
		if half > 20 {
			half = 20
		}
		m := func(p []Point) (sum float64) {
			for _, x := range p {
				sum += x.Value
			}
			return sum / float64(len(p))
		}
		now, before := m(r.Trend[n-half:]), m(r.Trend[n-2*half:n-half])
		if now-before >= 3 {
			add(Finding{Key: "better", Good: true, View: "results", Rests: plural(2*half, "reviewed game", "reviewed games"), Title: "Your play is getting cleaner",
				Text:   fmt.Sprintf("Your accuracy went from %.0f to %.0f over your last %d reviewed games.", before, now, 2*half),
				weight: now - before + 5})
		} else if before-now >= 3 {
			add(Finding{Key: "worse", View: "results", Rests: plural(2*half, "reviewed game", "reviewed games"), Title: "Your accuracy dipped",
				Text:   fmt.Sprintf("It went from %.0f to %.0f over your last %d reviewed games.", before, now, 2*half),
				weight: before - now})
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].weight > out[j].weight })
	keep := []Finding{}
	for _, f := range out {
		if !f.Good && len(keep) < 4 {
			keep = append(keep, f)
		}
	}
	for _, f := range out {
		if f.Good {
			keep = append(keep, f)
			break
		}
	}
	return keep
}
