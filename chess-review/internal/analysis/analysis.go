// Package analysis reads and checks the trees of moves of the analysis board.
package analysis

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Gautam-J/chess-review/internal/chess"
)

// Node is a move with what he wrote on it and every move after it. The first
// of Next goes on with the line, the others are variations.
type Node struct {
	SAN   string       `json:"san"`
	UCI   string       `json:"uci"`
	FEN   string       `json:"fen"`
	Glyph string       `json:"glyph,omitempty"`
	Note  string       `json:"note,omitempty"`
	Marks []chess.Mark `json:"marks,omitempty"`
	Next  []*Node      `json:"next"`
}

// Doc is one analysis.
type Doc struct {
	FEN string `json:"fen"`
	// Tags holds the headers of the PGN: Event, Site, Date, Round, White, Black,
	// Result, and any other one that it came with.
	Tags  map[string]string `json:"tags,omitempty"`
	Note  string            `json:"note,omitempty"`
	Marks []chess.Mark      `json:"marks,omitempty"`
	Next  []*Node           `json:"next"`
	// Flipped shows the board from Black's side.
	Flipped bool `json:"flipped,omitempty"`
	// At is where he was: the index in Next at each step.
	At []int `json:"at,omitempty"`
}

// Named is a doc with a name for it.
type Named struct {
	Name string `json:"name"`
	Doc  *Doc   `json:"doc"`
}

const (
	maxNodes = 20000
	maxNote  = 20000
	maxTag   = 500
)

// position reads a FEN and refuses what no engine can search.
func position(fen string) (chess.Position, error) {
	p, err := chess.ParseFEN(fen)
	if err != nil {
		return p, errors.New(strings.Replace(err.Error(), "fen: ", "the FEN is not right: ", 1))
	}
	for _, c := range []chess.Color{chess.White, chess.Black} {
		all := 0
		for k := chess.Pawn; k <= chess.King; k++ {
			all += p.Count(c, k)
		}
		if all > 16 || p.Count(c, chess.Pawn) > 8 {
			return p, fmt.Errorf("the position has too many pieces for %s", c)
		}
	}
	return p, nil
}

// Read reads what he pasted: a FEN, or the games of a PGN with their
// variations and comments.
func Read(text string) ([]Named, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if text == "" {
		return nil, errors.New("there is nothing in it")
	}
	if fen, ok := asFEN(text); ok {
		p, err := position(fen)
		if err != nil {
			return nil, err
		}
		return []Named{{Name: positionName(&p), Doc: &Doc{FEN: p.FEN(), Next: []*Node{}, Flipped: p.Turn() == chess.Black}}}, nil
	}
	var out []Named
	texts := chess.SplitPGN(text)
	for i, t := range texts {
		n, err := readPGN(t)
		if err != nil {
			if len(texts) > 1 {
				err = fmt.Errorf("game %d: %w", i+1, err)
			}
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// asFEN completes a FEN without its last fields, as puzzles often have it.
func asFEN(text string) (string, bool) {
	f := strings.Fields(strings.Trim(text, `"'`))
	if len(f) == 0 || len(f) > 6 || strings.Count(f[0], "/") != 7 {
		return "", false
	}
	for i, rest := range []string{"w", "-", "-", "0", "1"} {
		if len(f) == i+1 {
			f = append(f, rest)
		}
	}
	return strings.Join(f, " "), true
}

func positionName(p *chess.Position) string {
	if p.Turn() == chess.Black {
		return "Position, Black to move"
	}
	return "Position, White to move"
}

func readPGN(text string) (Named, error) {
	t, err := chess.ParseTree(text)
	if err != nil {
		return Named{}, err
	}
	if len(t.Next) == 0 && len(t.Tags) == 0 {
		return Named{}, errors.New("there is no game and no position in it")
	}
	start, err := position(t.Start.FEN())
	if err != nil {
		return Named{}, err
	}
	d := &Doc{FEN: start.FEN(), Tags: t.Tags, Note: t.Note, Marks: t.Marks, Next: nodes(t.Next)}
	if t.Tags["FEN"] != "" {
		d.Flipped = start.Turn() == chess.Black
	}
	return Named{Name: name(t, &start), Doc: d}, nil
}

func nodes(list []*chess.Branch) []*Node {
	out := make([]*Node, len(list))
	for i, b := range list {
		out[i] = &Node{SAN: b.SAN, UCI: b.Move.UCI(), FEN: b.After.FEN(), Glyph: b.Glyph, Note: b.Note, Marks: b.Marks, Next: nodes(b.Next)}
	}
	return out
}

func name(t *chess.Tree, start *chess.Position) string {
	tag := func(k string) string {
		if v := strings.TrimSpace(t.Tags[k]); strings.Trim(v, "?.-*") != "" {
			return v
		}
		return ""
	}
	if v := tag("ChapterName"); v != "" {
		return v
	}
	white, black, event := tag("White"), tag("Black"), tag("Event")
	if white != "" || black != "" {
		if white == "" {
			white = "White"
		}
		if black == "" {
			black = "Black"
		}
		out := white + " vs " + black
		if d := tag("Date"); len(d) >= 4 && strings.Trim(d[:4], "0123456789") == "" {
			out += ", " + d[:4]
		}
		return out
	}
	if event != "" {
		return event
	}
	if tag("FEN") != "" {
		return positionName(start)
	}
	return ""
}

var (
	tagName = regexp.MustCompile(`^[A-Za-z0-9_]{1,60}$`)
	results = map[string]string{"1-0": "1-0", "0-1": "0-1", "1/2-1/2": "1/2-1/2", "1/2": "1/2-1/2", "½-½": "1/2-1/2", "*": "*"}
)

// tags keeps what a PGN can hold: one line for each name, and a result that is
// one. An empty header goes away.
func tags(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		v = strings.Join(strings.FieldsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
		if r := []rune(v); len(r) > maxTag {
			v = string(r[:maxTag])
		}
		if k == "Result" {
			v = results[v]
		}
		if v != "" && tagName.MatchString(k) {
			out[k] = v
		}
	}
	return out
}

var colors = []string{"green", "red", "yellow", "blue"}

// Check plays every move of a doc, so that what gets stored is legal. It sets
// the moves and positions as this package writes them, and takes out marks and
// glyphs that the app does not know.
func (d *Doc) Check() error {
	start, err := position(d.FEN)
	if err != nil {
		return err
	}
	d.FEN = start.FEN()
	d.Note, d.Marks = trim(d.Note), marks(d.Marks)
	d.Tags = tags(d.Tags)
	count := 0
	var walk func(p chess.Position, list []*Node) ([]*Node, error)
	walk = func(p chess.Position, list []*Node) ([]*Node, error) {
		if list == nil {
			return []*Node{}, nil
		}
		for _, n := range list {
			if n == nil {
				return nil, errors.New("a move is empty")
			}
			if count++; count > maxNodes {
				return nil, fmt.Errorf("more than %d moves are too many", maxNodes)
			}
			m, err := p.ParseSAN(n.SAN)
			if err != nil {
				return nil, err
			}
			next, err := p.Play(m)
			if err != nil {
				return nil, err
			}
			n.SAN, n.UCI, n.FEN = p.SAN(m), m.UCI(), next.FEN()
			if len(n.Glyph) > 2 || strings.Trim(n.Glyph, "!?") != "" {
				n.Glyph = ""
			}
			n.Note, n.Marks = trim(n.Note), marks(n.Marks)
			if n.Next, err = walk(next, n.Next); err != nil {
				return nil, err
			}
		}
		return list, nil
	}
	if d.Next, err = walk(start, d.Next); err != nil {
		return err
	}
	list := d.Next
	for i, k := range d.At {
		if k < 0 || k >= len(list) {
			d.At = d.At[:i]
			break
		}
		list = list[k].Next
	}
	return nil
}

func trim(note string) string {
	note = strings.TrimSpace(strings.ReplaceAll(note, "\x00", ""))
	if r := []rune(note); len(r) > maxNote {
		note = string(r[:maxNote])
	}
	return note
}

func marks(list []chess.Mark) []chess.Mark {
	square := func(s string) bool { return len(s) == 2 && s[0] >= 'a' && s[0] <= 'h' && s[1] >= '1' && s[1] <= '8' }
	return slices.DeleteFunc(list, func(m chess.Mark) bool {
		return !slices.Contains(colors, m.Color) || !square(m.From) || m.To != "" && !square(m.To)
	})
}

// Here is the position where he left the doc.
func (d *Doc) Here() string {
	fen, list := d.FEN, d.Next
	for _, k := range d.At {
		if k < 0 || k >= len(list) {
			break
		}
		fen, list = list[k].FEN, list[k].Next
	}
	return fen
}
