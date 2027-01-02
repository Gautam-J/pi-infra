package analysis

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestReadStudy(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/studies/x21uSXb8.pgn")
	if err != nil {
		t.Fatal(err)
	}
	found, err := Read(string(raw))
	if err != nil || len(found) != 2 {
		t.Fatalf("%d games, %v", len(found), err)
	}
	x := found[1]
	if x.Name != "The Italian Game: Giuoco Piano" || x.Doc.Note != `Giuoco Piano ~ "Slow Game"` || x.Doc.Next[0].UCI != "e2e4" {
		t.Errorf("got %q, %+v", x.Name, x.Doc)
	}
	// What the app sends back is stored as it is.
	before, _ := json.Marshal(x.Doc)
	var back Doc
	if err := json.Unmarshal(before, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Check(); err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(&back); string(after) != string(before) {
		t.Errorf("the check changed it:\n%s\n%s", before, after)
	}
}

func TestReadPosition(t *testing.T) {
	for text, want := range map[string]string{
		"6k1/5ppp/8/8/8/8/5PPP/3R2K1 w - - 0 1": "6k1/5ppp/8/8/8/8/5PPP/3R2K1 w - - 0 1",
		"6k1/5ppp/8/8/8/8/5PPP/3R2K1":           "6k1/5ppp/8/8/8/8/5PPP/3R2K1 w - - 0 1",
		"\n\"6k1/5ppp/8/8/8/8/5PPP/3R2K1 b\" ":  "6k1/5ppp/8/8/8/8/5PPP/3R2K1 b - - 0 1",
	} {
		found, err := Read(text)
		if err != nil || len(found) != 1 || found[0].Doc.FEN != want || found[0].Doc.Flipped != strings.Contains(want, " b ") {
			t.Errorf("%q: %+v, %v", text, found, err)
		}
	}
	for text, want := range map[string]string{
		"": "nothing", "hello there": "move 1", "{ only words }": "no game",
		"8/8/8/8/8/8/8/8 w - - 0 1":             "king",
		"6k1/5ppp/8/8/8/8/5PPP/3R2K1 x - - 0 1": "side to move",
		"3Rk3/8/8/8/8/8/8/4K3 w - - 0 1":        "not to move",
		"4k3/pppppppp/p7/8/8/8/8/4K3 w - - 0 1": "too many",
		"1. e4 e5 2. Ke3":                       "move 2",
	} {
		if _, err := Read(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}

func TestNames(t *testing.T) {
	for text, want := range map[string]string{
		"[White \"Carlsen, M\"]\n[Black \"Nepo\"]\n[Date \"2021.12.03\"]\n\n1. d4 *":         "Carlsen, M vs Nepo, 2021",
		"[White \"?\"]\n[Black \"?\"]\n[Event \"Puzzle 7\"]\n\n1. d4 *":                      "Puzzle 7",
		"[FEN \"6k1/5ppp/8/8/8/8/5PPP/3R2K1 b - - 0 1\"]\n[SetUp \"1\"]\n[Event \"?\"]\n\n*": "Position, Black to move",
		"1. e4 e5": "",
	} {
		if found, err := Read(text); err != nil || found[0].Name != want {
			t.Errorf("%q: %+v, %v", text, found, err)
		}
	}
}

func TestCheck(t *testing.T) {
	read := func(text string) *Doc {
		var d Doc
		if err := json.Unmarshal([]byte(text), &d); err != nil {
			t.Fatal(err)
		}
		return &d
	}
	const start = `"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"`
	d := read(`{` + start + `,"at":[0,0,4],"next":[{"san":"e4","fen":"wrong","glyph":"?!?","note":" two\nlines ","marks":[{"color":"green","from":"e4"},{"color":"pink","from":"e4"},{"color":"red","from":"e9"}],"next":[{"san":"c5"}]},{"san":"d4"}]}`)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	n := d.Next[0]
	if n.Glyph != "" || n.Note != "two\nlines" || len(n.Marks) != 1 || !strings.HasPrefix(n.FEN, "rnbqkbnr/pppppppp/8/8/4P3/") || n.Next[0].UCI != "c7c5" || n.Next[0].Next == nil {
		t.Errorf("got %+v", n)
	}
	if !reflect.DeepEqual(d.At, []int{0, 0}) || d.Here() != n.Next[0].FEN {
		t.Errorf("at %v, %s", d.At, d.Here())
	}
	d = read(`{` + start + `,"tags":{"Event":" Town\n cup\u0000 ","Site":"","Round":"?","Result":"½-½","Link":"https://x.y/z","bad name":"x","Annotator":"A \"quoted\" one"},"next":[]}`)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"Event": "Town cup", "Round": "?", "Result": "1/2-1/2", "Link": "https://x.y/z", "Annotator": `A "quoted" one`}; !reflect.DeepEqual(d.Tags, want) {
		t.Errorf("tags %v", d.Tags)
	}
	if d = read(`{` + start + `,"tags":{"Result":"won"}}`); d.Check() != nil || len(d.Tags) != 0 {
		t.Errorf("tags %v", d.Tags)
	}
	for _, bad := range []string{`{}`, `{` + start + `,"next":[{"san":"e5"}]}`, `{` + start + `,"next":[null]}`} {
		if err := read(bad).Check(); err == nil {
			t.Errorf("%s is fine", bad)
		}
	}
}
