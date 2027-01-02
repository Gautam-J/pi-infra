package coach

import (
	"testing"

	"github.com/Gautam-J/chess-review/internal/store"
)

func TestLevel(t *testing.T) {
	tries := func(level string, pattern string) (out []store.PuzzleResult) {
		for _, c := range pattern {
			out = append(out, store.PuzzleResult{Level: level, Solved: c == '+'})
		}
		return out
	}
	up := tries("easiest", "++++++++")
	for _, c := range []struct {
		name   string
		in     []store.PuzzleResult
		rating int
		want   string
	}{
		{"none", nil, 0, "easiest"},
		{"seven hits", tries("easiest", "+++++++"), 0, "easiest"},
		{"eight hits", up, 0, "easier"},
		{"eight of ten", tries("easiest", "-+++-+++++"), 0, "easier"},
		{"up and down again", append(append([]store.PuzzleResult{}, up...), tries("easier", "--+--+--+-")...), 0, "easiest"},
		{"no lower than the lowest", tries("easiest", "----------"), 0, "easiest"},
		// His rating is where he starts, and his tries decide from there.
		{"his rating", nil, 1124, "easier"},
		{"a low one", nil, 600, "easiest"},
		{"a high one", nil, 2900, "hardest"},
		{"tries below his start", tries("easiest", "-++++++"), 1124, "easier"},
		{"six misses", tries("easier", "---+---"), 1124, "easier"},
		{"seven misses", tries("easier", "---+----"), 1124, "easiest"},
		{"eight hits from his start", tries("easier", "++++++++"), 1124, "normal"},
	} {
		if got := Level(c.in, c.rating); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestEveryThemeHasWords(t *testing.T) {
	for _, th := range themes {
		if th.Name == "" || th.Tip == "" || ThemeOf(th.Key) != th {
			t.Errorf("%+v", th)
		}
	}
}
