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
		name string
		in   []store.PuzzleResult
		want string
	}{
		{"none", nil, "easiest"},
		{"seven hits", tries("easiest", "+++++++"), "easiest"},
		{"eight hits", up, "easier"},
		{"eight of ten", tries("easiest", "-+++-+++++"), "easier"},
		{"up and down again", append(append([]store.PuzzleResult{}, up...), tries("easier", "--+--+--+-")...), "easiest"},
		{"no lower than the lowest", tries("easiest", "----------"), "easiest"},
	} {
		if got := Level(c.in); got != c.want {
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
