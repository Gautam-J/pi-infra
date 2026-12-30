package repertoire

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/popular"
)

var written = time.Date(2026, 2, 18, 0, 0, 0, 0, time.UTC)

func study(t *testing.T, id, name string) Study {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/studies/" + id + ".pgn")
	if err != nil {
		t.Fatal(err)
	}
	return Study{ID: id, Name: name, CreatedAt: written, PGN: string(raw)}
}

// real reads his three studies.
func real(t *testing.T) (white, black *Book) {
	var all []*Chapter
	for _, s := range []Study{study(t, "x21uSXb8", "White Repertoire 1.e4"), study(t, "ZNuMMYGT", "Black Repertoire 1.e4"), study(t, "ckSwcMJP", "Black Repertoire 1.d4")} {
		all = append(all, Read(s)...)
	}
	return NewBook("white", all), NewBook("black", all)
}

func moves(t *testing.T, pgn string) []GameMove {
	t.Helper()
	g, err := chess.ParsePGN(pgn)
	if err != nil {
		t.Fatal(err)
	}
	return Moves(g)
}

func sans(l []Step) string {
	var out []string
	for _, s := range l {
		out = append(out, s.SAN)
	}
	return strings.Join(out, " ")
}

func TestSides(t *testing.T) {
	// Two of his Black chapters show the board from White's side.
	for _, s := range []Study{study(t, "ZNuMMYGT", "Black Repertoire 1.e4"), study(t, "ckSwcMJP", "Black Repertoire 1.d4")} {
		for _, c := range Read(s) {
			if c.Side != "black" {
				t.Errorf("%s is for %q", c.Name, c.Side)
			}
		}
	}
	const chapter = "[ChapterName \"NAME\"]\n[Orientation \"black\"]\nTAG\n1. e4 c5 *"
	for _, c := range []struct{ study, chapter, tag, choice, side string }{
		{"My openings", "Sicilian", "", "", "black"},
		{"My openings", "White: open Sicilian", "", "", "white"},
		{"White and Black", "Sicilian", "", "", "black"},
		{"Black repertoire", "Sicilian", "", "white", "white"},
		{"Black repertoire", "Sicilian", "", "off", ""},
		{"Blackburne games", "One", "[White \"Somebody\"]", "", ""},
		{"Black endings", "Rook", "[FEN \"4k3/8/8/8/8/8/4r3/4K2R w K - 0 1\"]\n[SetUp \"1\"]", "", ""},
	} {
		pgn := strings.NewReplacer("NAME", c.chapter, "TAG", c.tag).Replace(chapter)
		if strings.Contains(c.tag, "FEN") {
			pgn = strings.Replace(pgn, "1. e4 c5", "1. Kxe2", 1)
		}
		got := Read(Study{ID: "x", Name: c.study, PGN: pgn, Choice: c.choice})
		if len(got) != 1 || got[0].Side != c.side || (c.side == "") != (got[0].Why != "") {
			t.Errorf("%s, %s: %+v", c.study, c.chapter, got[0])
		}
	}
	if got := Read(Study{ID: "x", Name: "Black", PGN: "[ChapterName \"odd\"]\n\n1. e4 Ke4"}); got[0].Side != "" || !strings.Contains(got[0].Why, "cannot be read") {
		t.Errorf("a broken chapter: %+v", got[0])
	}
}

func TestLines(t *testing.T) {
	white, black := real(t)
	var got []string
	for _, l := range white.Lines() {
		got = append(got, sans(l))
	}
	want := []string{
		"e4 e5 Nf3 Nc6 Bc4 Bc5 c3 Nf6 d4 exd4 e5 d5 Bb5",
		"e4 e5 Nf3 Nc6 Bc4 Bc5 c3 Nf6 d4 Nxe4 dxc5 Nxc5 Ng5",
		"e4 e5 Nf3 Nc6 Bc4 Bc5 c3 Nf6 d4 Nxe4 dxc5 Nxf2 Kxf2",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("white lines:\n%s", strings.Join(got, "\n"))
	}
	// Black's mistakes in the trap are moves to answer: no answer is a mistake.
	for _, n := range white.Cards() {
		for _, a := range n.Answers() {
			if a.Weak() {
				t.Errorf("%s is an answer", a.SAN)
			}
		}
	}
	if w, b := len(white.Cards()), len(black.Cards()); w != 10 || b != 5 {
		t.Errorf("%d and %d cards", w, b)
	}
}

func TestOwnMistakesAreNoLines(t *testing.T) {
	c := Read(Study{ID: "x", Name: "White", PGN: "1. e4 e5 2. Nf3 (2. Qh5? Nc6 3. Bc4) (2. f4 exf4) *"})
	b := NewBook("white", c)
	var got []string
	for _, l := range b.Lines() {
		got = append(got, sans(l))
	}
	if strings.Join(got, ", ") != "e4 e5 Nf3, e4 e5 f4" {
		t.Errorf("got %q", got)
	}
	if x := b.Follow(moves(t, "1. e4 e5 2. Qh5 Nc6"), written); x.By != "you" || !x.Weak || x.Ply != 3 || x.Study[0].SAN != "Nf3" || len(x.Study) != 2 {
		t.Errorf("the marked mistake: %+v", x)
	}
	if x := b.Follow(moves(t, "1. e4 e5 2. f4 d5"), written); x.By != "opponent" || x.Ply != 4 {
		t.Errorf("his second choice: %+v", x)
	}
}

func TestFollow(t *testing.T) {
	white, black := real(t)
	later, before := written.AddDate(0, 0, 5), written.AddDate(0, 0, -30)
	for _, c := range []struct {
		book  *Book
		pgn   string
		by    string
		ply   int
		study string
		older bool
		at    time.Time
	}{
		{white, "1. e4 e5 2. Nf3 Nc6 3. Bc4 Nf6 4. d3 d6", "opponent", 6, "", false, later},
		{white, "1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 4. O-O Nf6", "you", 7, "c3 Nf6 d4 exd4 e5 d5 Bb5", false, later},
		{white, "1. d4 d5 2. Bf4", "you", 1, "e4 e5 Nf3 Nc6 Bc4 Bc5 c3 Nf6 d4 exd4 e5 d5 Bb5", true, before},
		{white, "1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 4. c3 Nf6 5. d4 exd4 6. e5 d5 7. Bb5 Ne4", "end", 14, "", false, later},
		{white, "1. e4 e5 2. Nf3", "none", 0, "", false, later},
		// The bishop first: the same position in the end.
		{white, "1. e4 e5 2. Bc4 Nc6 3. Nf3 h6", "opponent", 6, "", false, later},
		{black, "1. e4 c5 2. Nf3", "you", 2, "e5", false, later},
		{black, "1. e4 e5 2. Nf3 Nc6", "end", 3, "", false, later},
		{black, "1. c4 e5", "opponent", 1, "", false, later},
		{black, "1. d4 Nf6", "you", 2, "d5 c4 e6 Nc3 Nf6 Bg5 Be7", false, later},
	} {
		x := c.book.Follow(moves(t, c.pgn), c.at)
		if x == nil {
			t.Errorf("%s: nothing", c.pgn)
			continue
		}
		line := ""
		if len(x.Study) > 0 {
			line = strings.Join(x.Study[0].Line, " ")
		}
		if x.By != c.by || x.Ply != c.ply || line != c.study || x.Older != c.older || x.URL == "" {
			t.Errorf("%s: %+v", c.pgn, x)
		}
	}
	if NewBook("white", nil).Follow(moves(t, "1. e4"), later) != nil {
		t.Error("no study, but a trace")
	}
	g, _ := chess.ParsePGN("[FEN \"4k3/8/8/8/8/8/4P3/4K3 w - - 0 1\"]\n\n1. e4 Kd7")
	if white.Follow(Moves(g), later) != nil {
		t.Error("a set position is in the studies")
	}
}

func find(gaps []Gap, line string) *Gap {
	for i, g := range gaps {
		if strings.Join(g.Line, " ") == line {
			return &gaps[i]
		}
	}
	return nil
}

func TestGaps(t *testing.T) {
	white, black := real(t)
	gaps, cover := white.Gaps(Met{})
	for i, g := range gaps {
		if i > 0 && g.Share > gaps[i-1].Share {
			t.Errorf("%v comes after a rarer one", g.Line)
		}
		if g.Common == nil || g.Met != 0 || g.Points != nil || g.FEN == "" || g.URL == "" {
			t.Errorf("got %+v", g)
		}
	}
	// The most common replies are there, and nothing that the studies answer.
	for _, l := range []string{"e4 c5", "e4 d5", "e4 e5 Nf3 d6", "e4 e5 Nf3 Nc6 Bc4 Nf6"} {
		if find(gaps, l) == nil {
			t.Errorf("%s is missing", l)
		}
	}
	for _, l := range []string{"e4 e5", "e4 e5 Nf3 Nc6", "e4 e5 Nf3 Nc6 Bc4 Bc5"} {
		if find(gaps, l) != nil {
			t.Errorf("%s has an answer", l)
		}
	}
	if cover[0] != 100 || cover[1] < 30 || cover[1] > 90 || cover[2] >= cover[1] || cover[7] != 0 {
		t.Errorf("coverage %v", cover)
	}
	bg, _ := black.Gaps(Met{})
	if g := find(bg, "e4 e5 Nf3"); g == nil || !g.Stops || g != &bg[0] || g.Opening != "King's Knight Opening" {
		t.Errorf("the first gap of Black: %+v", g)
	}
	if g := find(bg, "d4 d5 Bf4"); g == nil || g.Stops {
		t.Errorf("the London: %+v", g)
	}

	// His own games move a reply up, and count with their results.
	met := Met{}
	for i := range 10 {
		met.Add(int64(i+1), []string{"win", "loss"}[i%2], moves(t, "1. e4 b6 2. Nf3"))
	}
	more, _ := white.Gaps(met)
	was, is := find(gaps, "e4 b6"), find(more, "e4 b6")
	if is == nil || is.Share < 25 || was != nil && was.Share >= is.Share || is.Met != 10 || *is.Points != 50 || is.GameID != 10 || more[0].Reply != "b6" {
		t.Errorf("after ten games: %+v", is)
	}
}

func TestGapWithoutAnswer(t *testing.T) {
	// The study has the reply, but stops there; and an order of moves does not matter.
	b := NewBook("white", Read(Study{ID: "x", Name: "White", PGN: "1. e4 c5 (1... e5 2. Nf3 Nc6 3. Bc4) (1... Nc6 2. Nf3) *"}))
	gaps, _ := b.Gaps(Met{})
	if g := find(gaps, "e4 c5"); g == nil || !g.Written {
		t.Errorf("got %+v", g)
	}
	if g := find(gaps, "e4 Nc6 Nf3 e5"); g != nil {
		t.Errorf("the other order has an answer: %+v", g)
	}
}

func TestSample(t *testing.T) {
	s, err := popular.About()
	if err != nil || s.Games < 10000 || s.Low == 0 || s.High <= s.Low {
		t.Fatalf("got %+v, %v", s, err)
	}
	p := chess.Start()
	total, r := popular.Replies(&p)
	if total < s.Games*9/10 || r[0].UCI != "e2e4" {
		t.Errorf("the first move: %d, %v", total, r)
	}
	seen := 0
	for _, m := range r {
		if _, err := p.ParseUCI(m.UCI); err != nil {
			t.Errorf("%s: %v", m.UCI, err)
		}
		seen += m.Games
	}
	if seen > total {
		t.Errorf("%d replies in %d games", seen, total)
	}
}
