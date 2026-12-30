package chess

import (
	"os"
	"strings"
	"testing"
)

func TestTree(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/studies/x21uSXb8.pgn")
	if err != nil {
		t.Fatal(err)
	}
	games := SplitPGN(string(raw))
	if len(games) != 2 {
		t.Fatalf("%d chapters", len(games))
	}
	x, err := ParseTree(games[1])
	if err != nil {
		t.Fatal(err)
	}
	if x.Note != `Giuoco Piano ~ "Slow Game"` || x.Tags["ChapterName"] != "The Italian Game: Giuoco Piano" {
		t.Errorf("note %q, tags %v", x.Note, x.Tags)
	}
	// The main line, and the variation where Black goes wrong.
	var main []string
	list := x.Next
	for len(list) > 0 {
		b := list[0]
		main = append(main, b.SAN)
		if b.SAN == "d4" {
			if len(b.Next) != 2 || b.Next[1].SAN != "Nxe4" || b.Next[1].Glyph != "??" || len(b.Marks) != 3 || b.Marks[0] != (Mark{Color: "green", From: "c5"}) {
				t.Errorf("after 5. d4: %+v, marks %v", b.Next, b.Marks)
			}
			trap := b.Next[1].Next[0]
			if trap.SAN != "dxc5" || len(trap.Next) != 3 || trap.Next[1].SAN != "Nxc5" || trap.Next[1].Glyph != "?" || trap.Next[2].Next[0].SAN != "Kxf2" {
				t.Errorf("the trap: %+v", trap)
			}
		}
		if b.SAN == "Bb5" && len(main) == 13 && b.Note != "pin the knight" {
			t.Errorf("note %q", b.Note)
		}
		list = b.Next
	}
	if got := strings.Join(main, " "); got != "e4 e5 Nf3 Nc6 Bc4 Bc5 c3 Nf6 d4 exd4 e5 d5 Bb5" {
		t.Errorf("main line %s", got)
	}
}

func TestTreeForms(t *testing.T) {
	x, err := ParseTree("1. e4 $2 ({ or } 1. d4! d5 (1... Nf6)) 1... c5 { [%cal Rd8a5] } ; the rest\n2. Nf3 *")
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Next) != 2 || x.Next[0].Glyph != "?" || x.Next[1].Glyph != "!" || x.Next[1].Note != "or" || len(x.Next[1].Next) != 2 ||
		x.Next[0].Next[0].Marks[0].Color != "red" || x.Next[0].Next[0].Next[0].SAN != "Nf3" {
		t.Errorf("got %+v", x.Next)
	}
	if x, err := ParseTree("[Event \"empty\"]\n\n*"); err != nil || len(x.Next) != 0 {
		t.Errorf("an empty chapter: %v, %v", x, err)
	}
	for _, bad := range []string{"1. e4 (1. d4", "1. e4 ) e5", "1. e4 (1. Ke2) e5", "1. e4 { open"} {
		if _, err := ParseTree(bad); err == nil {
			t.Errorf("%q is read", bad)
		}
	}
}
