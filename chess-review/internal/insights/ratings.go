package insights

import (
	"slices"
	"time"
)

// Rating is his rating at one speed on one site.
type Rating struct {
	Source string `json:"source"`
	Speed  string `json:"speed"`
	Value  int    `json:"value"`
	// Games is the number of rated games behind it, 0 if the site does not say.
	Games int `json:"games"`
	// Provisional: the site does not know his strength well yet.
	Provisional bool `json:"provisional"`
	// Last is the end of the rated game that it comes from, if the site says so.
	Last *time.Time `json:"last,omitempty"`
	// AsOf is when it was so.
	AsOf time.Time `json:"asOf"`
}

// speeds is the order of the speeds on the page.
var speeds = []string{"ultraBullet", "bullet", "blitz", "rapid", "classical", "correspondence", "daily"}

// Now returns his ratings of today. A site can be silent for a while, or hand
// out an old copy, so a rated game that is newer than its answer wins.
func Now(all []*Game, known []Rating) []Rating {
	out := slices.Clone(known)
	if out == nil {
		out = []Rating{}
	}
	newest := map[string]*Game{}
	for _, g := range all {
		if r, _ := ratedLine(g); r != "" && g.Source != "pgn" && g.After != nil {
			newest[r] = g
		}
	}
	for _, g := range newest {
		i := slices.IndexFunc(out, func(r Rating) bool { return r.Source == g.Source && r.Speed == g.Speed })
		if i < 0 {
			out = append(out, Rating{Source: g.Source, Speed: g.Speed, Value: *g.After, AsOf: g.PlayedAt})
			continue
		}
		r := &out[i]
		since := r.AsOf
		if r.Last != nil {
			since = *r.Last
		}
		if g.PlayedAt.After(since) {
			r.Value, r.AsOf = *g.After, g.PlayedAt
		}
	}
	slices.SortFunc(out, func(a, b Rating) int {
		if a.Source != b.Source {
			if a.Source < b.Source {
				return -1
			}
			return 1
		}
		return slices.Index(speeds, a.Speed) - slices.Index(speeds, b.Speed)
	})
	return out
}

// ratedLine names the rating line of a game: one for each site and speed, and
// none for a game that changes no rating. A pasted game does not say what it
// was, so these have a line of their own.
func ratedLine(g *Game) (key, speed string) {
	if g.Source == "pgn" {
		return "pgn", ""
	}
	if !g.Rated || g.Speed == "" {
		return "", ""
	}
	return g.Source + " " + g.Speed, g.Speed
}
